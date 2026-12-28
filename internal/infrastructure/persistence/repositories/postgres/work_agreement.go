package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type WorkAgreementRepository struct {
	db *gorm.DB
}

func NewWorkAgreementRepository(db *gorm.DB) *WorkAgreementRepository {
	return &WorkAgreementRepository{db: db}
}

// Keep the SQL status calculation aligned with WorkAgreement.At and ActivationCutoff.
const agreementLocalStartSQL = `(work_agreements.starts_at AT TIME ZONE 'Asia/Tehran')`
const agreementActivationCutoffSQL = `CASE
	WHEN to_char(` + agreementLocalStartSQL + `, 'YYYY-MM-DD') = work_agreements.terms->>'apply_deadline'
		THEN (date_trunc('day', ` + agreementLocalStartSQL + `) + interval '1 day') AT TIME ZONE 'Asia/Tehran'
	ELSE work_agreements.starts_at END`

const internshipDecisionExpiredSQL = `work_agreements.opportunity_type = 'internship' AND (
	(work_agreements.status = 'awaiting_job_seeker_approval' AND work_agreements.seeker_decision_deadline <= clock_timestamp()) OR
	(work_agreements.status = 'awaiting_parent_approval' AND work_agreements.parent_decision_deadline <= clock_timestamp()))`

const agreementStatusSQL = `CASE
	WHEN work_agreements.starts_at <= clock_timestamp() AND work_agreements.status = 'scheduled' THEN 'in_progress'
	WHEN NOT work_agreements.versioned_work AND ((` + internshipDecisionExpiredSQL + `) OR
		((` + agreementActivationCutoffSQL + `) <= clock_timestamp() AND work_agreements.status IN
		('awaiting_job_seeker_approval', 'awaiting_parent_approval', 'awaiting_revisions', 'awaiting_signatures', 'awaiting_employer_payment'))) THEN 'expired'
	ELSE work_agreements.status END`

const agreementReadColumns = `work_agreements.*, CASE
	WHEN work_agreements.versioned_work AND work_agreements.status = 'completed' THEN 'released'
	WHEN work_agreements.versioned_work AND work_agreements.funded_at IS NOT NULL THEN 'held'
	WHEN work_agreements.versioned_work THEN CASE WHEN work_agreements.status = 'awaiting_work_funding' THEN 'pending' END
	ELSE (SELECT status FROM work_payments WHERE work_agreement_id = work_agreements.id
		ORDER BY created_at DESC, id DESC LIMIT 1) END AS payment_status`

func agreementForApplication(tx *gorm.DB, posting models.JobPostingModel, application entities.JobApplication) (*entities.WorkAgreement, error) {
	var agreement models.WorkAgreementRow
	err := tx.Where("job_application_id = ?", application.ID).Take(&agreement).Error
	if err == nil {
		return agreement.Entity(), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if application.Status != entities.JobApplicationPending && application.Status != entities.JobApplicationNegotiating {
		return nil, domainerrors.ErrJobApplicationDecided
	}
	if posting.Status != "published" {
		return nil, domainerrors.ErrAgreementConflict
	}
	var details entities.JobPostingDetails
	if err := json.Unmarshal(posting.Details, &details); err != nil {
		return nil, err
	}
	if details.OpportunityType == entities.InternshipPosting {
		if details.Internship == nil {
			return nil, domainerrors.ErrAgreementConflict
		}
		occupied, err := countInternshipSeats(tx, posting.ID)
		if err != nil {
			return nil, err
		}
		if occupied >= details.Internship.SeatLimit() {
			return nil, domainerrors.ErrInternshipCapacity
		}
	} else {
		var reserved bool
		if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM job_applications
			WHERE job_posting_id = ? AND id <> ? AND status IN ('negotiating', 'selected'))`, posting.ID, application.ID).Scan(&reserved).Error; err != nil {
			return nil, err
		}
		if reserved {
			return nil, domainerrors.ErrAgreementConflict
		}
	}
	agreement = models.WorkAgreementRow{
		JobPostingID: posting.ID, JobApplicationID: application.ID, EmployerID: posting.EmployerID,
		JobSeekerID: application.JobSeekerID, Title: posting.Title, Description: posting.Description,
		AmountToman: details.BudgetToman, Terms: posting.Details, OpportunityType: details.OpportunityType,
		Status: entities.AwaitingSeekerApproval, Active: true, ActiveVersionID: 1,
	}
	if details.OpportunityType == entities.WorkPosting {
		agreement.VersionedWork = true
		agreement.Status, agreement.AmountToman = entities.AwaitingWorkTerms, 0
		flow := newWorkCollaboration(0)
		if details.HasPostingPlan() {
			if err := setPostingWorkPlan(tx, &agreement, &flow.State, details); err != nil {
				return nil, err
			}
		}
		if err := tx.Create(&agreement).Error; err != nil {
			return nil, err
		}
		flow.ContractID = agreement.ID
		return agreement.Entity(), tx.Create(flow).Error
	}
	startDate := details.StartDate
	if details.OpportunityType == entities.InternshipPosting {
		internship := details.Internship
		startDate = internship.StartDate
		agreement.PaymentMode = internship.PaymentMode
		if internship.UsesDeliveryPlan() {
			agreement.AmountToman = internship.TotalStipendToman
		} else if !internship.HasMonthlyStipend {
			agreement.PaymentMode = entities.InternshipUnpaid
		} else {
			if internship.DurationMonths < 1 || internship.DurationMonths > 24 ||
				internship.MonthlyStipendToman < 1 || internship.MonthlyStipendToman > math.MaxInt64/int64(internship.DurationMonths) {
				return nil, domainerrors.ErrAgreementConflict
			}
			if agreement.PaymentMode == "" {
				agreement.PaymentMode = entities.InternshipMonthly
			}
			agreement.AmountToman = internship.MonthlyStipendToman * int64(internship.DurationMonths)
		}
	}
	now := tx.NowFunc()
	start, dateErr := agreementDate(startDate)
	if dateErr != nil {
		return nil, domainerrors.ErrAgreementStartDate
	}
	agreement.StartsAt = start
	cutoff := agreement.Entity().ActivationCutoff()
	if !now.Before(cutoff) {
		return nil, domainerrors.ErrAgreementStartDate
	}
	if details.Internship != nil {
		end := agreementMonth(start, details.Internship.DurationMonths)
		if details.Internship.UsesDeliveryPlan() {
			var err error
			end, err = agreementDate(details.Internship.EndDate)
			if err != nil || end.Before(start) {
				return nil, domainerrors.ErrAgreementConflict
			}
		}
		agreement.EndsAt = &end
	}
	agreement.SeekerDecisionDeadline = agreementDeadline(now, cutoff)
	seeker, err := NewJobSeekerRepository(tx).FindByID(tx.Statement.Context, application.JobSeekerID)
	if err != nil {
		return nil, err
	}
	if seeker == nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	approval, err := seeker.ApprovalAt(tx.NowFunc())
	if err != nil {
		return nil, err
	}
	agreement.RequiresParentApproval = approval.ParentApprovalRequired
	if details.OpportunityType == entities.InternshipPosting {
		age, err := seeker.AgeAt(now)
		if err != nil {
			return nil, err
		}
		if age < details.MinimumAge || (details.MaximumAge > 0 && age > details.MaximumAge) ||
			(age < 18 && (!details.AcceptUnder18 || !details.RequiresParentApproval)) {
			return nil, domainerrors.ErrJobApplicationAgeIneligible
		}
	}

	err = tx.Create(&agreement).Error
	return agreement.Entity(), err
}

func scopedAgreements(db *gorm.DB, actor entities.AgreementActor) *gorm.DB {
	db = db.Model(&models.WorkAgreementRow{})
	switch actor.Role {
	case enums.RoleIndividualEmployer, enums.RoleLegalEmployer:
		return db.Where("employer_id = ?", actor.ID)
	case enums.RoleJobSeeker:
		return db.Where("job_seeker_id = ?", actor.ID)
	case enums.RoleParent:
		return db.Where(`requires_parent_approval AND (parent_id IS NULL OR parent_id = ?) AND EXISTS (
			SELECT 1 FROM job_seekers WHERE id = work_agreements.job_seeker_id AND parent_id = ?)`, actor.ID, actor.ID)
	case enums.RoleAdmin:
		return db
	default:
		return db.Where("FALSE")
	}
}

func (r *WorkAgreementRepository) Agreement(ctx context.Context, actor entities.AgreementActor, id uint64) (*entities.WorkAgreement, error) {
	var view entities.WorkAgreement
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var agreement models.WorkAgreementRow
		if err := scopedAgreements(tx, actor).Select(agreementReadColumns).Take(&agreement, id).Error; err != nil {
			return err
		}
		view = agreement.Entity().At(tx.NowFunc())
		if agreement.VersionedWork {
			return loadWorkDetails(tx, actor, &agreement, &view)
		}
		return r.loadAgreementDetails(tx, actor, &agreement, &view)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, mapAgreementError(err)
	}
	return &view, nil
}

func (r *WorkAgreementRepository) Agreements(ctx context.Context, actor entities.AgreementActor, status entities.WorkAgreementStatus, limit, offset int, scope entities.AgreementListScope) ([]entities.WorkAgreement, error) {
	var rows []models.WorkAgreementRow
	query := scopedAgreements(r.db.WithContext(ctx), actor)
	if scope != entities.AllAgreements {
		query = scopedVersionedWork(r.db.WithContext(ctx), actor)
		if scope == entities.WorkCollaborations {
			query = query.Where("status IN ?", entities.WorkCollaborationStatuses())
		} else {
			query = query.Where("status NOT IN ?", entities.WorkCollaborationStatuses())
		}
	}
	if status != "" {
		query = query.Where("("+agreementStatusSQL+") = ?", status)
	}
	err := query.Select(agreementReadColumns + ", " + agreementStatusSQL + " AS status").
		Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	agreements := make([]entities.WorkAgreement, 0, len(rows))
	for i := range rows {
		agreements = append(agreements, *rows[i].Entity())
	}
	return agreements, err
}

// All agreement mutations lock the posting first, in the same order as selection and funding.
func lockAgreement(tx *gorm.DB, id uint64) (*models.WorkAgreementRow, error) {
	var agreement models.WorkAgreementRow
	if err := tx.Take(&agreement, id).Error; err != nil {
		return nil, err
	}
	var posting models.JobPostingModel
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Take(&posting, agreement.JobPostingID).Error; err != nil {
		return nil, err
	}
	return &agreement, tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&agreement, id).Error
}

func (r *WorkAgreementRepository) TransitionAgreement(ctx context.Context, actor entities.AgreementActor, id uint64, decision entities.JobApplicationDecision, reason string, versionID uint64) (*entities.WorkAgreement, error) {
	var result *entities.WorkAgreement
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := scopedAgreements(tx, actor).Select("id").Take(&models.WorkAgreementRow{}, id).Error; err != nil {
			return err
		}
		agreement, err := lockAgreement(tx, id)
		if err != nil {
			return err
		}
		if agreement.OpportunityType != entities.InternshipPosting {
			return domainerrors.ErrAgreementNotFound
		}
		if actor.Role == enums.RoleParent {
			// A parent's decision and a change to the child's parent link must not race.
			var seeker models.JobSeekerModel
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id", "parent_id").Take(&seeker, agreement.JobSeekerID).Error; err != nil {
				return err
			}
			if seeker.ParentID == nil || *seeker.ParentID != actor.ID {
				return domainerrors.ErrAgreementNotFound
			}
		}
		if versionID != 0 && versionID != agreement.ActiveVersionID {
			return domainerrors.ErrAgreementConflict
		}
		if versionID == 0 && agreement.ActiveVersionID > 1 && !employerActor(actor) {
			return domainerrors.ErrAgreementConflict
		}
		now := tx.NowFunc()
		workflow, err := loadWorkflow(tx, agreement)
		if err != nil {
			return err
		}
		version := &workflow.State.Versions[len(workflow.State.Versions)-1]
		expected, next := agreementDecision(*agreement.Entity(), actor.Role, decision)
		if version.Internship != nil {
			if employerActor(actor) || versionID == 0 {
				return domainerrors.ErrAgreementConflict
			}
			if !employerActor(actor) {
				for _, approval := range version.Approvals {
					if approval.Role == actor.Role && approval.ActorID == actor.ID && approval.Decision == string(decision) && approval.Reason == reason {
						result = agreement.Entity()
						return nil
					}
				}
			}
			if next == entities.AwaitingEmployerPayment {
				next = entities.AwaitingInternshipSignatures
			}
			if decision == entities.RejectJobApplication {
				if reason == "" {
					return domainerrors.ErrInvalidJobApplication
				}
				if actor.Role == enums.RoleParent {
					next = entities.AwaitingInternshipRevisions
				}
			}
		}
		if agreement.Status == next {
			result = agreement.Entity()
			return nil
		}
		if agreement.Status != expected || (!employerActor(actor) &&
			(!now.Before(agreement.Entity().ActivationCutoff()) ||
				(actor.Role == enums.RoleJobSeeker && !now.Before(seekerCutoff(agreement))) ||
				(actor.Role == enums.RoleParent && agreement.ParentDecisionDeadline != nil && !now.Before(*agreement.ParentDecisionDeadline)))) {
			return domainerrors.ErrAgreementConflict
		}
		if next == entities.AwaitingInternshipRevisions {
			input := entities.InternshipCommentInput{VersionID: versionID, FieldKey: "agreement", Reason: reason}
			if _, err := appendInternshipComment(agreement, &workflow.State, actor, input, now); err != nil {
				return err
			}
		}
		version.Approvals = append(version.Approvals, entities.AgreementApproval{
			Role: actor.Role, ActorID: actor.ID, Decision: string(decision), Reason: reason, CreatedAt: now,
		})
		if err := tx.Save(workflow).Error; err != nil {
			return err
		}
		agreement.Status, agreement.Reason = next, reason
		if actor.Role == enums.RoleParent {
			agreement.ParentID = &actor.ID
		}
		agreement.Active = next == entities.AwaitingEmployerPayment || next == entities.AwaitingParentApproval || next == entities.AwaitingInternshipSignatures || next == entities.AwaitingInternshipRevisions
		if next == entities.AwaitingParentApproval {
			agreement.ParentDecisionDeadline = agreementDeadline(now, agreement.Entity().ActivationCutoff())
		}
		if next == entities.AwaitingEmployerPayment {
			if err := setupApprovedAgreement(tx, agreement, now); err != nil {
				return err
			}
		} else if err := tx.Save(agreement).Error; err != nil {
			return err
		}
		if !agreement.Active {
			if err := tx.Table("job_applications").Where("id = ?", agreement.JobApplicationID).
				Updates(map[string]any{"status": entities.JobApplicationClosed, "closed_reason": next, "updated_at": tx.NowFunc()}).Error; err != nil {
				return err
			}
		}
		view := agreement.Entity().At(now)
		result = &view
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = domainerrors.ErrAgreementNotFound
	}
	return result, err
}

func agreementDecision(agreement entities.WorkAgreement, role enums.AccountRole, decision entities.JobApplicationDecision) (expected, next entities.WorkAgreementStatus) {
	switch role {
	case enums.RoleJobSeeker:
		expected, next = entities.AwaitingSeekerApproval, entities.AwaitingEmployerPayment
		if decision == entities.RejectJobApplication {
			next = entities.AgreementSeekerRejected
		} else if agreement.RequiresParentApproval {
			next = entities.AwaitingParentApproval
		}
	case enums.RoleParent:
		expected, next = entities.AwaitingParentApproval, entities.AwaitingEmployerPayment
		if decision == entities.RejectJobApplication {
			next = entities.AgreementParentRejected
		}
	case enums.RoleIndividualEmployer, enums.RoleLegalEmployer:
		expected, next = entities.AwaitingSeekerApproval, entities.AgreementCancelled
	}
	return
}

func agreementDeletionError(err error) error {
	var constraint *pgconn.PgError
	if errors.As(err, &constraint) && constraint.Code == "23503" && (constraint.ConstraintName == "fk_work_agreements_application" || constraint.ConstraintName == "fk_job_seeker_wallets_job_seeker") {
		return domainerrors.ErrAgreementConflict
	}
	return err
}
