package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func mapAgreementError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domainerrors.ErrAgreementNotFound
	}
	return err
}

func agreementTerms(agreement *models.WorkAgreementRow) (entities.AgreementTerms, error) {
	var details entities.JobPostingDetails
	if err := json.Unmarshal(agreement.Terms, &details); err != nil {
		return entities.AgreementTerms{}, err
	}
	deliverables := append([]string{}, details.Deliverables...)
	terms := entities.AgreementTerms{
		AgreedHours: details.AgreedHours, AmountToman: &agreement.AmountToman, StartDate: agreement.StartsAt.In(agreementTimeZone).Format(time.DateOnly),
		Description: &agreement.Description, DeliveryDeadline: details.DeliveryDeadline, Deliverables: &deliverables,
	}
	if details.Internship != nil {
		terms.DurationMonths = details.Internship.DurationMonths
		terms.PaymentMode = agreement.PaymentMode
		if agreement.EndsAt != nil {
			terms.DeliveryDeadline = agreement.EndsAt.In(agreementTimeZone).Format(time.DateOnly)
		}
	}
	return terms, nil
}

func loadWorkflow(tx *gorm.DB, agreement *models.WorkAgreementRow) (*models.AgreementWorkflowRow, error) {
	row := &models.AgreementWorkflowRow{}
	err := tx.Take(row, "contract_id = ?", agreement.ID).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return row, err
	}
	terms, err := agreementTerms(agreement)
	if err != nil {
		return nil, err
	}
	version := entities.AgreementVersion{ID: 1, Terms: terms, CreatedAt: agreement.CreatedAt}
	if agreement.OpportunityType == entities.InternshipPosting {
		var details entities.JobPostingDetails
		if err := json.Unmarshal(agreement.Terms, &details); err != nil {
			return nil, err
		}
		if details.Internship != nil && details.Internship.UsesDeliveryPlan() {
			version.Internship = &details
			version.Title = agreement.Title
		}
	}
	return &models.AgreementWorkflowRow{ContractID: agreement.ID, State: entities.AgreementWorkflow{
		Versions: []entities.AgreementVersion{version},
		Changes:  []entities.AgreementChangeRequest{}, Deliveries: []entities.AgreementDelivery{},
		Reports: []entities.AgreementReport{}, Ratings: []entities.AgreementRating{},
	}}, nil
}

func (r *WorkAgreementRepository) Workflow(ctx context.Context, actor entities.AgreementActor, id uint64) (*entities.AgreementWorkflow, error) {
	view, err := r.Agreement(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if view.OpportunityType != entities.InternshipPosting {
		return nil, domainerrors.ErrAgreementNotFound
	}
	return view.Workflow, nil
}

func employerActor(actor entities.AgreementActor) bool {
	return employerRole(actor.Role)
}

func employerRole(role enums.AccountRole) bool {
	return role == enums.RoleIndividualEmployer || role == enums.RoleLegalEmployer
}

func sameAgreementSide(left, right enums.AccountRole) bool {
	return left == right || (employerRole(left) && employerRole(right))
}

func agreementParty(actor entities.AgreementActor) bool {
	return employerActor(actor) || actor.Role == enums.RoleJobSeeker
}

func openAgreementDispute(workflow *entities.AgreementWorkflow) bool {
	return workflow.Dispute != nil && workflow.Dispute.Status == "under_review"
}

func awaitingDeliveryDecision(workflow *entities.AgreementWorkflow) bool {
	return len(workflow.Deliveries) > 0 && workflow.Deliveries[len(workflow.Deliveries)-1].Decision == ""
}

func agreementInWork(agreement *models.WorkAgreementRow, now time.Time) bool {
	return agreement.Entity().At(now).Status == entities.AgreementInProgress
}

func seekerMayCancel(agreement *models.WorkAgreementRow, now time.Time) bool {
	return agreement.Status == entities.AwaitingEmployerPayment && !now.Before(paymentCutoff(agreement))
}

func (r *WorkAgreementRepository) loadAgreementDetails(db *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, view *entities.WorkAgreement) error {
	workflow, err := loadWorkflow(db, row)
	if err != nil {
		return err
	}
	view.Workflow = &workflow.State
	now := db.NowFunc()
	if view.SeekerDecisionDeadline == nil {
		cutoff := seekerCutoff(row)
		view.SeekerDecisionDeadline = &cutoff
	}
	if view.Status == entities.AwaitingEmployerPayment && view.PaymentDeadline == nil {
		cutoff := paymentCutoff(row)
		view.PaymentDeadline = &cutoff
	}
	if row.OpportunityType == entities.InternshipPosting {
		view.PaymentSchedule, err = readPaymentSchedule(db, row)
		if err != nil {
			return err
		}
	}
	terms := workflow.State.Versions[len(workflow.State.Versions)-1].Terms
	view.DeliveryDeadline = terms.DeliveryDeadline
	if version := internshipAgreementVersion(&workflow.State); version != nil {
		plan := version.Internship.Internship
		workflow.State.InternshipProgress = internshipExecution(row, &workflow.State, plan, now)
		if stage := currentInternshipStage(&workflow.State, plan); stage != nil {
			view.DeliveryDeadline = effectiveInternshipDeadline(&workflow.State, *stage)
		}
	}
	if len(workflow.State.Deliveries) > 0 {
		latest := workflow.State.Deliveries[len(workflow.State.Deliveries)-1]
		if progress := workflow.State.InternshipProgress; progress == nil || progress.CurrentStageID == "" || progress.CurrentStageID == latest.StageID {
			view.RevisionDeadline = latest.RevisionDeadline
		}
		switch latest.Decision {
		case "":
			view.DeliveryStatus = "awaiting_review"
		case "request_revision":
			view.DeliveryStatus = "revision_requested"
		default:
			view.DeliveryStatus = latest.Decision
		}
	}
	if workflow.State.Settlement != nil {
		view.SettlementStatus = workflow.State.Settlement.Status
	}
	if workflow.State.Dispute != nil {
		view.DisputeStatus = workflow.State.Dispute.Status
	}
	if deadline, dateErr := agreementDate(view.DeliveryDeadline); dateErr == nil {
		view.DeliveryOverdue = agreementInWork(row, now) && workflow.State.Settlement == nil &&
			!awaitingDeliveryDecision(&workflow.State) && !now.Before(deadline.AddDate(0, 0, 1))
	}
	if view.RevisionDeadline != nil && agreementInWork(row, now) && workflow.State.Settlement == nil {
		view.DeliveryOverdue = !now.Before(*view.RevisionDeadline)
	}
	if row.OpportunityType == entities.InternshipPosting {
		view.AllowedActions = allowedAgreementActions(actor, row, &workflow.State, now)
	}
	if actor.Role == enums.RoleParent {
		view.Workflow.InternshipProgress = nil
		view.Workflow.InternshipDeadlineRequests = nil
		view.Workflow.InternshipPartialCompletion = nil
		view.Workflow.InternshipLessonsRead = nil
		view.Workflow.InternshipActivities = nil
		view.Workflow.Reports = nil
		view.Workflow.Deliveries = nil
		view.Workflow.Dispute = nil
		view.Workflow.Disputes = nil
		view.Workflow.Ratings = nil
		view.Workflow.Settlement = nil
	}
	return nil
}

func allowedAgreementActions(actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, now time.Time) []string {
	actions := []string{}
	view := row.Entity().At(now)
	if actor.Role == enums.RoleParent && view.Status == entities.AwaitingParentApproval {
		actions = append(actions, "decide_agreement")
	}
	if actor.Role == enums.RoleJobSeeker {
		if view.Status == entities.AwaitingSeekerApproval &&
			now.Before(seekerCutoff(row)) {
			actions = append(actions, "decide_agreement")
		}
		if seekerMayCancel(row, now) {
			actions = append(actions, string(entities.CancelAgreementBySeeker))
		}
	}
	if employerActor(actor) {
		if row.Status == entities.AwaitingSeekerApproval && internshipAgreementVersion(flow) == nil {
			actions = append(actions, "cancel_agreement")
		}
		if view.Status == entities.AwaitingEmployerPayment && row.PaymentStatus != entities.PaymentReconciliation && now.Before(paymentCutoff(row)) {
			actions = append(actions, "pay")
		}
	}
	if internshipAgreementVersion(flow) != nil {
		if actor.Role == enums.RoleJobSeeker && (view.Status == entities.AwaitingInternshipRevisions ||
			(view.Status == entities.AwaitingSeekerApproval && now.Before(seekerCutoff(row)))) {
			actions = append(actions, string(entities.CommentInternshipAgreement))
		}
		if view.Status == entities.AwaitingInternshipRevisions && employerActor(actor) {
			actions = append(actions, string(entities.ReviseInternshipAgreement))
		}
		if canWithdrawInternship(view.Status) && agreementParty(actor) {
			actions = append(actions, string(entities.WithdrawInternshipAgreement))
		}
		if view.Status == entities.AwaitingInternshipSignatures && agreementParty(actor) && !internshipPartySigned(flow, actor.Role) {
			actions = append(actions, string(entities.SignInternshipAgreement))
		}
		if !internshipEnrolled(row, flow) {
			return actions
		}
	}
	if len(flow.Changes) > 0 {
		change := flow.Changes[len(flow.Changes)-1]
		if row.Active && !openAgreementDispute(flow) && flow.Settlement == nil && !awaitingDeliveryDecision(flow) && ((actor.Role == enums.RoleParent && change.Status == "awaiting_parent") ||
			(agreementParty(actor) && !sameAgreementSide(actor.Role, change.ProposedBy) && change.Status == "pending")) {
			actions = append(actions, string(entities.DecideAgreementChange))
		}
	}
	if !agreementParty(actor) {
		return actions
	}
	if view.Status == entities.AgreementCompleted || flow.InternshipPartialCompletion != nil {
		for _, rating := range flow.Ratings {
			if sameAgreementSide(rating.Role, actor.Role) {
				return actions
			}
		}
		return append(actions, string(entities.RateAgreement))
	}
	if !row.Active || view.Status == entities.AgreementExpired {
		return actions
	}
	actions = append(actions, string(entities.ReportAgreementProblem))
	if openAgreementDispute(flow) {
		return actions
	}
	if row.OpportunityType == entities.InternshipPosting && agreementInWork(row, now) {
		actions = append(actions, string(entities.RecordInternshipActivity))
	}
	if agreementInWork(row, now) || view.Status == entities.AgreementScheduled {
		actions = append(actions, string(entities.OpenAgreementDispute))
	}
	if flow.Settlement != nil {
		return actions
	}
	if internshipAgreementVersion(flow) == nil && !awaitingDeliveryDecision(flow) {
		actions = append(actions, string(entities.ProposeAgreementChange))
	}
	if internshipAgreementVersion(flow) != nil && canChangeInternshipDeadline(row, flow, now) {
		if pending := pendingInternshipDeadline(flow); pending == nil {
			actions = append(actions, string(entities.RequestInternshipDeadline))
			if employerActor(actor) && canCloseInternshipPartially(row, flow, now) {
				actions = append(actions, string(entities.CloseInternshipPartially))
			}
		} else if actor.Role != pending.RequestedBy {
			actions = append(actions, string(entities.DecideInternshipDeadline))
		}
	}
	if agreementInWork(row, now) {
		if version := internshipAgreementVersion(flow); version != nil && currentInternshipStage(flow, version.Internship.Internship) == nil {
			return actions
		}
		switch {
		case awaitingDeliveryDecision(flow) && employerActor(actor):
			actions = append(actions, string(entities.DecideAgreementDelivery))
		case !awaitingDeliveryDecision(flow) && employerActor(actor):
			actions = append(actions, string(entities.RecordAgreementReceipt))
		case !awaitingDeliveryDecision(flow):
			actions = append(actions, string(entities.SubmitAgreementDelivery))
		}
	}
	return actions
}

func (r *WorkAgreementRepository) ApplyWorkflow(ctx context.Context, actor entities.AgreementActor, id uint64, op entities.AgreementOperation, command entities.AgreementCommand) (any, error) {
	var result any
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if op == entities.DecideAgreementDispute {
			if actor.Role != enums.RoleAdmin {
				return domainerrors.ErrAgreementNotFound
			}
			var dispute models.AgreementDisputeIndex
			if err := tx.Take(&dispute, id).Error; err != nil {
				return err
			}
			command.TargetID, id = id, dispute.ContractID
		}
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
			var seeker models.JobSeekerModel
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("parent_id").Take(&seeker, agreement.JobSeekerID).Error; err != nil {
				return err
			}
			if seeker.ParentID == nil || *seeker.ParentID != actor.ID {
				return domainerrors.ErrAgreementNotFound
			}
		}
		row, err := loadWorkflow(tx, agreement)
		if err != nil {
			return err
		}
		result, err = applyAgreementOperation(tx, actor, agreement, &row.State, op, command)
		if err != nil {
			return err
		}
		if delivery, ok := result.(*entities.AgreementDelivery); ok && len(command.Attachments) > 0 {
			if row.Files == nil {
				row.Files = make(map[uint64][]entities.JobPostingAttachment)
			}
			row.Files[delivery.ID] = command.Attachments
		}
		return tx.Save(row).Error
	})
	return result, mapAgreementError(err)
}

func applyAgreementOperation(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, op entities.AgreementOperation, cmd entities.AgreementCommand) (any, error) {
	now := tx.NowFunc()
	switch op {
	case entities.RequestInternshipDeadline:
		return requestInternshipDeadline(tx, actor, row, flow, *cmd.InternshipDeadline)
	case entities.DecideInternshipDeadline:
		return decideInternshipDeadline(tx, actor, row, flow, cmd.TargetID, *cmd.InternshipDeadlineDecision)
	case entities.CloseInternshipPartially:
		return closeInternshipPartially(tx, actor, row, flow, *cmd.Reason)
	case entities.CommentInternshipAgreement:
		return commentInternshipAgreement(tx, actor, row, flow, *cmd.InternshipComment)
	case entities.ReviseInternshipAgreement:
		return reviseInternshipAgreement(tx, actor, row, flow, *cmd.InternshipRevision)
	case entities.WithdrawInternshipAgreement:
		return withdrawInternshipAgreement(tx, actor, row, flow, *cmd.Reason)
	case entities.RecordInternshipActivity:
		return recordInternshipActivity(actor, row, flow, *cmd.InternshipActivity, now)
	case entities.SignInternshipAgreement:
		return signInternshipAgreement(tx, actor, row, flow, *cmd.Signature)
	case entities.ProposeAgreementChange:
		if internshipAgreementVersion(flow) != nil {
			return nil, domainerrors.ErrAgreementConflict
		}
		return proposeAgreementChange(tx, actor, row, flow, *cmd.Change)
	case entities.DecideAgreementChange:
		return decideAgreementChange(tx, actor, row, flow, cmd.TargetID, *cmd.Decision)
	case entities.SubmitAgreementDelivery, entities.RecordAgreementReceipt:
		if (op == entities.SubmitAgreementDelivery && actor.Role != enums.RoleJobSeeker) ||
			(op == entities.RecordAgreementReceipt && !employerActor(actor)) {
			return nil, domainerrors.ErrAgreementNotFound
		}
		return submitAgreementDelivery(row, flow, actor, *cmd.Delivery, cmd.Attachments, now)
	case entities.DecideAgreementDelivery:
		if !employerActor(actor) {
			return nil, domainerrors.ErrAgreementNotFound
		}
		return decideAgreementDelivery(tx, actor, row, flow, cmd.TargetID, *cmd.Decision)
	case entities.CancelAgreementBySeeker:
		if actor.Role != enums.RoleJobSeeker {
			return nil, domainerrors.ErrAgreementNotFound
		}
		if !seekerMayCancel(row, now) {
			return nil, domainerrors.ErrAgreementConflict
		}
		row.Reason = strings.TrimSpace(cmd.Reason.Reason)
		if err := closeAgreement(tx, row, entities.AgreementSeekerCancelled, now); err != nil {
			return nil, err
		}
		return row.Entity(), nil
	case entities.ReportAgreementProblem:
		if internshipAgreementVersion(flow) != nil && !internshipEnrolled(row, flow) {
			return nil, domainerrors.ErrAgreementConflict
		}
		return reportAgreement(actor, row, flow, *cmd.Report, now)
	case entities.OpenAgreementDispute:
		if !agreementParty(actor) {
			return nil, domainerrors.ErrAgreementNotFound
		}
		if !agreementInWork(row, now) && row.Status != entities.AgreementScheduled {
			return nil, domainerrors.ErrAgreementConflict
		}
		reason := strings.TrimSpace(cmd.Reason.Reason)
		if reason == "" {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		return createAgreementDispute(tx, actor, row, flow, reason, 0)
	case entities.DecideAgreementDispute:
		return decideAgreementDispute(tx, actor, row, flow, cmd.TargetID, *cmd.Decision)
	case entities.RecordAgreementSettlement:
		if actor.Role != enums.RoleAdmin {
			return nil, domainerrors.ErrAgreementNotFound
		}
		return recordAgreementSettlement(tx, actor, row, flow, *cmd.Settlement)
	case entities.RateAgreement:
		return rateAgreement(actor, row, flow, *cmd.Rating, now)
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
}

func validAgreementLinks(links []string) bool {
	for _, raw := range links {
		link, err := url.Parse(raw)
		if err != nil || (link.Scheme != "https" && link.Scheme != "http") || link.Hostname() == "" || link.User != nil {
			return false
		}
	}
	return true
}

func (r *WorkAgreementRepository) AgreementAttachment(ctx context.Context, actor entities.AgreementActor, id, deliveryID, attachmentID uint64) (*entities.JobPostingAttachment, error) {
	if !agreementParty(actor) && actor.Role != enums.RoleAdmin {
		return nil, domainerrors.ErrAgreementNotFound
	}
	db := r.db.WithContext(ctx)
	var agreement models.WorkAgreementRow
	if err := scopedAgreements(db, actor).Take(&agreement, id).Error; err != nil {
		return nil, mapAgreementError(err)
	}
	if agreement.VersionedWork {
		return nil, domainerrors.ErrAgreementNotFound
	}
	row, err := loadWorkflow(db, &agreement)
	if err != nil {
		return nil, err
	}
	files := row.Files[deliveryID]
	if attachmentID == 0 || attachmentID > uint64(len(files)) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	return &files[attachmentID-1], nil
}
