package postgres

import (
	"context"
	"encoding/json"
	"errors"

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

const agreementStatusSQL = `CASE
	WHEN work_agreements.starts_at <= clock_timestamp() AND work_agreements.status = 'scheduled' THEN 'in_progress'
	WHEN work_agreements.starts_at <= clock_timestamp() AND work_agreements.status IN
		('awaiting_job_seeker_approval', 'awaiting_parent_approval', 'awaiting_employer_payment') THEN 'expired'
	ELSE work_agreements.status END`

const agreementReadColumns = `work_agreements.*, (SELECT status FROM work_payments
	WHERE work_agreement_id = work_agreements.id ORDER BY created_at DESC, id DESC LIMIT 1) AS payment_status`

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
	var reserved bool
	if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM job_applications
		WHERE job_posting_id = ? AND id <> ? AND status IN ('negotiating', 'selected'))`, posting.ID, application.ID).Scan(&reserved).Error; err != nil {
		return nil, err
	}
	if reserved {
		return nil, domainerrors.ErrAgreementConflict
	}
	if details.OpportunityType != entities.WorkPosting {
		return nil, nil
	}

	agreement = models.WorkAgreementRow{
		JobPostingID: posting.ID, JobApplicationID: application.ID, EmployerID: posting.EmployerID,
		JobSeekerID: application.JobSeekerID, Title: posting.Title, Description: posting.Description,
		AmountToman: details.BudgetToman, Terms: posting.Details,
		Status: entities.AwaitingSeekerApproval, Active: true,
	}
	if details.StartDate == "" {
		return nil, domainerrors.ErrAgreementStartDate
	}
	if err := tx.Raw("SELECT ?::date::timestamp AT TIME ZONE 'Asia/Tehran'", details.StartDate).Row().Scan(&agreement.StartsAt); err != nil {
		return nil, err
	}
	if !tx.NowFunc().Before(agreement.StartsAt) {
		return nil, domainerrors.ErrAgreementStartDate
	}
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
	var agreement models.WorkAgreementRow
	err := scopedAgreements(r.db.WithContext(ctx), actor).Select(agreementReadColumns).Take(&agreement, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	view := agreement.Entity().At(r.db.NowFunc())
	return &view, err
}

func (r *WorkAgreementRepository) Agreements(ctx context.Context, actor entities.AgreementActor, status entities.WorkAgreementStatus, limit, offset int) ([]entities.WorkAgreement, error) {
	var rows []models.WorkAgreementRow
	query := scopedAgreements(r.db.WithContext(ctx), actor)
	if status != "" {
		query = query.Where("("+agreementStatusSQL+") = ?", status)
	}
	err := query.Select("work_agreements.*, " + agreementStatusSQL + " AS status").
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

func (r *WorkAgreementRepository) TransitionAgreement(ctx context.Context, actor entities.AgreementActor, id uint64, decision entities.JobApplicationDecision, reason string) (*entities.WorkAgreement, error) {
	var result *entities.WorkAgreement
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := scopedAgreements(tx, actor).Select("id").Take(&models.WorkAgreementRow{}, id).Error; err != nil {
			return err
		}
		agreement, err := lockAgreement(tx, id)
		if err != nil {
			return err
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
		expected, next := agreementDecision(*agreement.Entity(), actor.Role, decision)
		if agreement.Status == next {
			result = agreement.Entity()
			return nil
		}
		if agreement.Status != expected || !tx.NowFunc().Before(agreement.StartsAt) {
			return domainerrors.ErrAgreementConflict
		}
		agreement.Status, agreement.Reason = next, reason
		if actor.Role == enums.RoleParent {
			agreement.ParentID = &actor.ID
		}
		agreement.Active = next == entities.AwaitingEmployerPayment || next == entities.AwaitingParentApproval
		if err := tx.Save(agreement).Error; err != nil {
			return err
		}
		if !agreement.Active {
			if err := tx.Table("job_applications").Where("id = ?", agreement.JobApplicationID).
				Updates(map[string]any{"status": entities.JobApplicationClosed, "closed_reason": next, "updated_at": tx.NowFunc()}).Error; err != nil {
				return err
			}
		}
		result = agreement.Entity()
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
	if errors.As(err, &constraint) && constraint.Code == "23503" && constraint.ConstraintName == "fk_work_agreements_application" {
		return domainerrors.ErrAgreementConflict
	}
	return err
}
