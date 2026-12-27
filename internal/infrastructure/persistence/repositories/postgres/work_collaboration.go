package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func newWorkCollaboration(id uint64) *models.WorkCollaborationRow {
	return &models.WorkCollaborationRow{
		ContractID: id,
		State: entities.WorkCollaboration{
			DeliveryPlans: []entities.WorkDeliveryPlan{},
			Deliveries:    []entities.WorkVersionDelivery{},
			Ratings:       []entities.AgreementRating{},
		},
	}
}

func workStage(status entities.WorkAgreementStatus) string {
	switch status {
	case entities.AwaitingWorkTerms, entities.AwaitingWorkTermsApproval:
		return "terms"
	case entities.AwaitingWorkPlan, entities.AwaitingWorkPlanReview:
		return "delivery_plan"
	case entities.AwaitingWorkFinalApproval, entities.AwaitingParentApproval:
		return "final_approval"
	case entities.AwaitingWorkFunding:
		return "funding"
	case entities.AgreementScheduled, entities.AgreementInProgress:
		return "delivery"
	case entities.AgreementCompleted:
		return "completed"
	default:
		return "closed"
	}
}

func currentWorkDelivery(flow *entities.WorkCollaboration) *entities.WorkVersionDelivery {
	for i := range flow.Deliveries {
		if flow.Deliveries[i].ApprovedAt == nil {
			return &flow.Deliveries[i]
		}
	}
	return nil
}

func waitingWorkReview(delivery *entities.WorkVersionDelivery) bool {
	return len(delivery.Submissions) > 0 && delivery.Submissions[len(delivery.Submissions)-1].ReviewedAt == nil
}

func workActionAllowed(row entities.WorkAgreement, actor entities.AgreementActor, flow *entities.WorkCollaboration, action entities.WorkAction) bool {
	employer, seeker := employerActor(actor), actor.Role == enums.RoleJobSeeker
	switch action {
	case entities.SubmitWorkTerms:
		return employer && row.Status == entities.AwaitingWorkTerms
	case entities.ApproveWorkTerms:
		return seeker && row.Status == entities.AwaitingWorkTermsApproval
	case entities.CancelWorkTerms:
		return employer && (row.Status == entities.AwaitingWorkTerms || row.Status == entities.AwaitingWorkTermsApproval ||
			editPostingWorkPlan(row.Status, flow))
	case entities.SubmitWorkPlan:
		return employer && !flow.PostingPlan && row.Status == entities.AwaitingWorkPlan
	case entities.EditWorkPosting:
		return employer && editPostingWorkPlan(row.Status, flow)
	case entities.ReviewWorkPlan:
		return seeker && row.Status == entities.AwaitingWorkPlanReview
	case entities.ApproveWorkFinal:
		return row.Status == entities.AwaitingWorkFinalApproval &&
			((employer && flow.EmployerApprovedAt == nil) || (seeker && flow.JobSeekerApprovedAt == nil))
	case entities.DecideWorkParent:
		return actor.Role == enums.RoleParent && row.Status == entities.AwaitingParentApproval
	case entities.TopUpWorkWallet:
		return employer && row.Status == entities.AwaitingWorkFunding
	case entities.SubmitWorkVersion, entities.ReviewWorkVersion:
		if row.Status != entities.AgreementInProgress {
			return false
		}
		delivery := currentWorkDelivery(flow)
		return delivery != nil && ((action == entities.SubmitWorkVersion && seeker && !waitingWorkReview(delivery)) ||
			(action == entities.ReviewWorkVersion && employer && waitingWorkReview(delivery)))
	case entities.RateWork:
		if row.Status != entities.AgreementCompleted || !agreementParty(actor) {
			return false
		}
		for _, rating := range flow.Ratings {
			if sameAgreementSide(rating.Role, actor.Role) {
				return false
			}
		}
		return true
	}
	return false
}

func loadWorkDetails(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, view *entities.WorkAgreement) error {
	var flow models.WorkCollaborationRow
	if err := tx.Take(&flow, "contract_id = ?", row.ID).Error; err != nil {
		return err
	}
	work := &entities.WorkCollaborationView{WorkCollaboration: flow.State, Stage: workStage(view.Status)}
	if current := currentWorkDelivery(&flow.State); current != nil && work.Stage == "delivery" {
		work.CurrentVersion = current.Version
		if !waitingWorkReview(current) {
			work.NextAttempt = len(current.Submissions) + 1
		}
		version := flow.State.DeliveryPlans[len(flow.State.DeliveryPlans)-1].Versions[current.Version-1]
		date, err := agreementDate(version.DeliveryDate)
		if err != nil {
			return err
		}
		view.DeliveryOverdue = view.Status == entities.AgreementInProgress && !waitingWorkReview(current) && !tx.NowFunc().Before(date.AddDate(0, 0, 1))
	}
	if work.Terms != nil {
		view.DeliveryDeadline = work.Terms.DeliveryDeadline
	}
	switch {
	case employerActor(actor) && (view.Status == entities.AwaitingWorkFunding || row.FundedAt != nil):
		balance, err := NewJobPostingRepository(tx).WalletBalance(tx.Statement.Context, row.EmployerID, false)
		if err != nil {
			return err
		}
		work.WalletBalanceToman = &balance
		if view.Status == entities.AwaitingWorkFunding {
			shortfall := max(0, row.AmountToman-balance)
			work.FundingShortfallToman = &shortfall
		}
	case actor.Role == enums.RoleJobSeeker && row.FundedAt != nil:
		wallet := models.JobSeekerWalletModel{}
		err := tx.Select("balance_toman").Take(&wallet, "job_seeker_id = ?", actor.ID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		work.WalletBalanceToman = &wallet.BalanceToman
	case actor.Role == enums.RoleParent:
		work.Deliveries = nil
		work.Ratings = nil
		work.CurrentVersion, work.NextAttempt = 0, 0
	}
	for _, action := range []entities.WorkAction{
		entities.SubmitWorkTerms, entities.ApproveWorkTerms, entities.CancelWorkTerms,
		entities.SubmitWorkPlan, entities.EditWorkPosting, entities.ReviewWorkPlan, entities.ApproveWorkFinal, entities.DecideWorkParent,
		entities.TopUpWorkWallet, entities.SubmitWorkVersion, entities.ReviewWorkVersion, entities.RateWork,
	} {
		if workActionAllowed(*view, actor, &flow.State, action) {
			view.AllowedActions = append(view.AllowedActions, string(action))
		}
	}
	view.Work = work
	return nil
}

func scopedVersionedWork(tx *gorm.DB, actor entities.AgreementActor) *gorm.DB {
	return scopedAgreements(tx, actor).Where("opportunity_type = ? AND versioned_work", entities.WorkPosting)
}

func workRoleAllowed(actor entities.AgreementActor, action entities.WorkAction) bool {
	switch action {
	case entities.SubmitWorkTerms, entities.CancelWorkTerms, entities.SubmitWorkPlan, entities.TopUpWorkWallet, entities.ReviewWorkVersion:
		return employerActor(actor)
	case entities.ApproveWorkTerms, entities.ReviewWorkPlan, entities.SubmitWorkVersion:
		return actor.Role == enums.RoleJobSeeker
	case entities.DecideWorkParent:
		return actor.Role == enums.RoleParent
	case entities.ApproveWorkFinal, entities.RateWork:
		return agreementParty(actor)
	}
	return false
}

func (r *WorkAgreementRepository) ApplyWorkAction(ctx context.Context, actor entities.AgreementActor, id uint64, action entities.WorkAction, input entities.WorkActionInput) (*entities.WorkAgreement, error) {
	if !workRoleAllowed(actor, action) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	var view entities.WorkAgreement
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := scopedVersionedWork(tx, actor).Select("id").Take(&models.WorkAgreementRow{}, id).Error; err != nil {
			return err
		}
		row, err := lockAgreement(tx, id)
		if err != nil {
			return err
		}
		if actor.Role == enums.RoleParent {
			var seeker models.JobSeekerModel
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("parent_id").Take(&seeker, row.JobSeekerID).Error; err != nil {
				return err
			}
			if seeker.ParentID == nil || *seeker.ParentID != actor.ID {
				return domainerrors.ErrAgreementNotFound
			}
		}
		var flow models.WorkCollaborationRow
		if err := tx.Take(&flow, "contract_id = ?", id).Error; err != nil {
			return err
		}
		replay := false
		if action == entities.TopUpWorkWallet {
			if input.TopUp.AmountToman == nil || *input.TopUp.AmountToman < 0 {
				return domainerrors.ErrInvalidJobApplication
			}
			if amount, ok := flow.TopUps[input.IdempotencyKey]; ok {
				if amount != *input.TopUp.AmountToman {
					return domainerrors.ErrAgreementConflict
				}
				replay = true
			}
		}
		if !replay {
			if !workActionAllowed(row.Entity().At(tx.NowFunc()), actor, &flow.State, action) {
				return domainerrors.ErrAgreementConflict
			}
			if err := applyWorkAction(tx, actor, row, &flow, action, input); err != nil {
				return err
			}
			if err := tx.Save(&flow).Error; err != nil {
				return err
			}
			if err := tx.Save(row).Error; err != nil {
				return err
			}
		}
		view = row.Entity().At(tx.NowFunc())
		switch {
		case row.Status == entities.AgreementCompleted:
			view.PaymentStatus = entities.PaymentReleased
		case row.FundedAt != nil:
			view.PaymentStatus = entities.PaymentHeld
		case row.Status == entities.AwaitingWorkFunding:
			view.PaymentStatus = entities.PaymentPending
		}
		return loadWorkDetails(tx, actor, row, &view)
	})
	if err != nil {
		return nil, mapAgreementError(err)
	}
	return &view, nil
}

func applyWorkAction(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *models.WorkCollaborationRow, action entities.WorkAction, input entities.WorkActionInput) error {
	now := tx.NowFunc()
	state := &flow.State
	switch action {
	case entities.SubmitWorkTerms:
		return submitWorkTerms(tx, row, state, input.Terms)
	case entities.ApproveWorkTerms:
		state.TermsApprovedAt, row.Status = &now, entities.AwaitingWorkPlan
	case entities.CancelWorkTerms:
		return closeAgreement(tx, row, entities.AgreementCancelled, now)
	case entities.SubmitWorkPlan:
		return submitWorkPlan(row, state, input.Plan, now)
	case entities.ReviewWorkPlan:
		return reviewWorkPlan(row, state, input.PlanReview, now)
	case entities.ApproveWorkFinal:
		return approveWorkFinal(tx, row, state, actor, input.FinalApproval)
	case entities.DecideWorkParent:
		if input.ParentDecision.Revision != len(state.DeliveryPlans) {
			return domainerrors.ErrAgreementConflict
		}
		switch input.ParentDecision.Decision {
		case "approve":
			state.ParentApprovedAt, row.ParentID = &now, &actor.ID
			return fundWork(tx, row, state)
		case "reject":
			row.ParentID = &actor.ID
			return closeAgreement(tx, row, entities.AgreementParentRejected, now)
		default:
			return domainerrors.ErrInvalidJobApplication
		}
	case entities.TopUpWorkWallet:
		return topUpWorkWallet(tx, row, flow, *input.TopUp.AmountToman, input.IdempotencyKey)
	case entities.SubmitWorkVersion:
		return submitWorkVersion(flow, input.Version, input.Attempt, input.Attachments, now)
	case entities.ReviewWorkVersion:
		return reviewWorkVersion(tx, row, state, input.Version, input.Attempt, input.SubmissionReview)
	case entities.RateWork:
		comment := strings.TrimSpace(input.Rating.Comment)
		if input.Rating.Score < 1 || input.Rating.Score > 5 || !validWorkText(comment, 0, 2000) {
			return domainerrors.ErrInvalidJobApplication
		}
		state.Ratings = append(state.Ratings, entities.AgreementRating{
			Role: actor.Role, Score: input.Rating.Score, Comment: comment, CreatedAt: now,
		})
	}
	return nil
}

func validWorkText(value string, minLength, maxLength int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minLength && length <= maxLength && !strings.ContainsRune(value, 0)
}

func submitWorkTerms(tx *gorm.DB, row *models.WorkAgreementRow, state *entities.WorkCollaboration, terms entities.WorkTerms) error {
	start, startErr := agreementDate(terms.StartDate)
	end, endErr := agreementDate(terms.DeliveryDeadline)
	today := tx.NowFunc().In(agreementTimeZone).Format(time.DateOnly)
	if startErr != nil || endErr != nil || terms.StartDate < today || end.Before(start) || terms.AmountToman <= 0 ||
		(terms.ReleaseMode != "" && terms.ReleaseMode != entities.WorkReleasePerVersion) {
		return domainerrors.ErrInvalidJobApplication
	}
	seeker, err := NewJobSeekerRepository(tx).FindByID(tx.Statement.Context, row.JobSeekerID)
	if err != nil {
		return err
	}
	if seeker == nil {
		return domainerrors.ErrAgreementConflict
	}
	approval, err := seeker.ApprovalAt(tx.NowFunc())
	if err != nil {
		return err
	}
	terms.RequiresParentApproval = terms.RequiresParentApproval || approval.ParentApprovalRequired
	terms.ReleaseMode = entities.WorkReleasePerVersion
	state.Terms = &terms
	row.StartsAt, row.EndsAt = start, &end
	row.AmountToman, row.RequiresParentApproval = terms.AmountToman, terms.RequiresParentApproval
	var details map[string]json.RawMessage
	if err := json.Unmarshal(row.Terms, &details); err != nil {
		return err
	}
	if details == nil {
		return domainerrors.ErrAgreementConflict
	}
	details["budget_toman"] = json.RawMessage(strconv.FormatInt(terms.AmountToman, 10))
	details["start_date"] = json.RawMessage(strconv.Quote(terms.StartDate))
	details["delivery_deadline"] = json.RawMessage(strconv.Quote(terms.DeliveryDeadline))
	row.Terms, err = json.Marshal(details)
	row.Status = entities.AwaitingWorkTermsApproval
	return err
}

func submitWorkPlan(row *models.WorkAgreementRow, state *entities.WorkCollaboration, input entities.WorkPlanInput, now time.Time) error {
	if input.BaseRevision != len(state.DeliveryPlans) {
		return domainerrors.ErrAgreementConflict
	}
	if err := entities.ValidateWorkVersions(input.Versions, state.Terms.StartDate, state.Terms.DeliveryDeadline); err != nil {
		return domainerrors.ErrInvalidJobApplication
	}
	for i := range input.Versions {
		version := &input.Versions[i]
		version.Title = strings.TrimSpace(version.Title)
		version.Description = strings.TrimSpace(version.Description)
		version.AcceptanceCriteria = strings.TrimSpace(version.AcceptanceCriteria)
	}
	state.DeliveryPlans = append(state.DeliveryPlans, entities.WorkDeliveryPlan{
		Revision: input.BaseRevision + 1, Versions: input.Versions, SubmittedAt: now,
	})
	row.Status = entities.AwaitingWorkPlanReview
	return nil
}

func reviewWorkPlan(row *models.WorkAgreementRow, state *entities.WorkCollaboration, input entities.WorkPlanReview, now time.Time) error {
	if input.Revision < 1 || input.Revision != len(state.DeliveryPlans) {
		return domainerrors.ErrAgreementConflict
	}
	plan := &state.DeliveryPlans[input.Revision-1]
	if input.Version < 0 || input.Version > len(plan.Versions) ||
		(input.Version != 0 && (!state.PostingPlan || input.Decision != "approve")) {
		return domainerrors.ErrInvalidJobApplication
	}
	switch input.Decision {
	case "approve":
		if len(input.Comments) != 0 {
			return domainerrors.ErrInvalidJobApplication
		}
		if input.Version != 0 {
			if !slices.Contains(plan.ApprovedVersions, input.Version) {
				plan.ApprovedVersions = append(plan.ApprovedVersions, input.Version)
				slices.Sort(plan.ApprovedVersions)
			}
			if len(plan.ApprovedVersions) < len(plan.Versions) {
				return nil
			}
		}
		if state.PostingPlan {
			if input.Version == 0 {
				plan.ApprovedVersions = make([]int, len(plan.Versions))
				for i := range plan.ApprovedVersions {
					plan.ApprovedVersions[i] = i + 1
				}
			}
			state.TermsApprovedAt = &now
		}
		row.Status = entities.AwaitingWorkFinalApproval
	case "request_changes":
		if len(input.Comments) == 0 || len(input.Comments) > len(plan.Versions) {
			return domainerrors.ErrInvalidJobApplication
		}
		seen := make(map[int]bool, len(input.Comments))
		for i := range input.Comments {
			comment := &input.Comments[i]
			comment.Comment = strings.TrimSpace(comment.Comment)
			if comment.Version < 1 || comment.Version > len(plan.Versions) || seen[comment.Version] ||
				!validWorkText(comment.Comment, 1, 2000) {
				return domainerrors.ErrInvalidJobApplication
			}
			seen[comment.Version] = true
		}
		row.Status = entities.AwaitingWorkPlan
	default:
		return domainerrors.ErrInvalidJobApplication
	}
	plan.Decision, plan.ReviewedAt, plan.Comments = input.Decision, &now, input.Comments
	return nil
}

func approveWorkFinal(tx *gorm.DB, row *models.WorkAgreementRow, state *entities.WorkCollaboration, actor entities.AgreementActor, input entities.WorkFinalApproval) error {
	if !input.Accepted {
		return domainerrors.ErrInvalidJobApplication
	}
	if input.Revision != len(state.DeliveryPlans) {
		return domainerrors.ErrAgreementConflict
	}
	now := tx.NowFunc()
	if employerActor(actor) {
		state.EmployerApprovedAt = &now
	} else {
		state.JobSeekerApprovedAt = &now
	}
	if state.EmployerApprovedAt == nil || state.JobSeekerApprovedAt == nil {
		return nil
	}
	if row.RequiresParentApproval {
		row.Status = entities.AwaitingParentApproval
		return nil
	}
	return fundWork(tx, row, state)
}

func workSubmissionKey(version, attempt int) string {
	return fmt.Sprintf("%d:%d", version, attempt)
}

func submitWorkVersion(flow *models.WorkCollaborationRow, version, attempt int, files []entities.JobPostingAttachment, now time.Time) error {
	delivery := currentWorkDelivery(&flow.State)
	if delivery.Version != version || attempt != len(delivery.Submissions)+1 {
		return domainerrors.ErrAgreementConflict
	}
	if len(files) == 0 {
		return domainerrors.ErrInvalidJobApplication
	}
	submission := entities.WorkSubmission{Attempt: attempt, SubmittedAt: now}
	for i, file := range files {
		submission.Attachments = append(submission.Attachments, entities.AgreementAttachment{
			ID: uint64(i + 1), Name: file.Name, ContentType: file.ContentType, Size: file.Size,
		})
	}
	delivery.Submissions = append(delivery.Submissions, submission)
	if flow.Files == nil {
		flow.Files = make(map[string][]entities.JobPostingAttachment)
	}
	flow.Files[workSubmissionKey(version, attempt)] = files
	return nil
}

func reviewWorkVersion(tx *gorm.DB, row *models.WorkAgreementRow, state *entities.WorkCollaboration, version, attempt int, review entities.WorkSubmissionReview) error {
	delivery := currentWorkDelivery(state)
	if delivery.Version != version || attempt != len(delivery.Submissions) {
		return domainerrors.ErrAgreementConflict
	}
	comment := strings.TrimSpace(review.Comment)
	if !validWorkText(comment, 0, 2000) {
		return domainerrors.ErrInvalidJobApplication
	}
	now := tx.NowFunc()
	submission := &delivery.Submissions[attempt-1]
	switch review.Decision {
	case "request_correction":
		if comment == "" {
			return domainerrors.ErrInvalidJobApplication
		}
	case "approve":
		if err := releaseWorkVersion(tx, row, state, delivery); err != nil {
			return err
		}
		delivery.ApprovedAt = &now
		if version == len(state.Deliveries) {
			state.CompletedAt = &now
			row.Status, row.Active = entities.AgreementCompleted, false
		}
	default:
		return domainerrors.ErrInvalidJobApplication
	}
	submission.Decision, submission.Comment, submission.ReviewedAt = review.Decision, comment, &now
	return nil
}

func (r *WorkAgreementRepository) WorkSubmissionAttachment(ctx context.Context, actor entities.AgreementActor, id uint64, version, attempt int, attachment uint64) (*entities.JobPostingAttachment, error) {
	if !agreementParty(actor) && actor.Role != enums.RoleAdmin {
		return nil, domainerrors.ErrAgreementNotFound
	}
	db := r.db.WithContext(ctx)
	var flow models.WorkCollaborationRow
	err := db.Where("contract_id IN (?)", scopedVersionedWork(db, actor).Select("id").Where("id = ?", id)).Take(&flow).Error
	if err != nil {
		return nil, mapAgreementError(err)
	}
	files := flow.Files[workSubmissionKey(version, attempt)]
	if attachment == 0 || attachment > uint64(len(files)) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	return &files[attachment-1], nil
}
