package postgres

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func submitAgreementDelivery(row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, actor entities.AgreementActor, input entities.AgreementDeliveryInput, files []entities.JobPostingAttachment, now time.Time) (*entities.AgreementDelivery, error) {
	if !row.Active || !agreementInWork(row, now) || awaitingDeliveryDecision(flow) || openAgreementDispute(flow) || flow.Settlement != nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	description := strings.TrimSpace(input.Description)
	channel := input.Channel
	if employerActor(actor) {
		if channel != "onsite" && channel != "external" {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		received, err := agreementDate(input.ReceivedOn)
		if err != nil || received.Before(row.StartsAt.In(agreementTimeZone)) || received.After(now) || description == "" {
			return nil, domainerrors.ErrInvalidJobApplication
		}
	} else {
		if channel == "" {
			channel = "platform"
		}
		if input.ReceivedOn != "" || (description == "" && len(input.Links) == 0 && len(input.Files) == 0 && len(files) == 0) {
			return nil, domainerrors.ErrInvalidJobApplication
		}
	}
	if !validAgreementLinks(input.Links) || !validAgreementLinks(input.Files) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	var stageID string
	var attempt int
	if version := internshipAgreementVersion(flow); version != nil {
		stage := currentInternshipStage(flow, version.Internship.Internship)
		if stage == nil || stage.ID != input.StageID {
			return nil, domainerrors.ErrAgreementConflict
		}
		if description == "" || (stage.RequiresFile && channel == "platform" && len(files) == 0) {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		stageID, attempt = stage.ID, 1
		for _, previous := range flow.Deliveries {
			if previous.StageID == stageID {
				attempt++
			}
		}
	} else if input.StageID != "" {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	delivery := entities.AgreementDelivery{
		StageID: stageID, Attempt: attempt,
		ID: uint64(len(flow.Deliveries) + 1), SubmittedBy: actor.Role, Channel: channel, Description: description,
		Links: input.Links, Files: input.Files, ReceivedOn: input.ReceivedOn, CreatedAt: now,
	}
	for index, file := range files {
		delivery.Attachments = append(delivery.Attachments, entities.AgreementAttachment{
			ID: uint64(index + 1), Name: file.Name, ContentType: file.ContentType, Size: file.Size,
		})
	}
	flow.Deliveries = append(flow.Deliveries, delivery)
	return &delivery, nil
}

func decideAgreementDelivery(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, id uint64, input entities.AgreementDecisionInput) (*entities.AgreementDelivery, error) {
	now := tx.NowFunc()
	if id == 0 || id > uint64(len(flow.Deliveries)) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	delivery := &flow.Deliveries[id-1]
	if !row.Active || !agreementInWork(row, now) || id != uint64(len(flow.Deliveries)) ||
		delivery.Decision != "" || openAgreementDispute(flow) || flow.Settlement != nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	comment := strings.TrimSpace(input.Comment)
	switch input.Decision {
	case "approve":
		if input.RevisionDeadline != nil {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		if len(flow.Changes) > 0 {
			switch flow.Changes[len(flow.Changes)-1].Status {
			case "awaiting_funding", "awaiting_refund":
				return nil, domainerrors.ErrAgreementConflict
			}
		}
		if version := internshipAgreementVersion(flow); version != nil {
			if pending := pendingInternshipDeadline(flow); pending != nil && (pending.StageID == "" || pending.StageID == delivery.StageID) {
				return nil, domainerrors.ErrAgreementConflict
			}
			delivery.Decision, delivery.Comment, delivery.DecidedAt = input.Decision, comment, &now
			if err := approveInternshipStage(tx, row, flow, version.Internship.Internship, delivery.StageID, now); err != nil {
				return nil, err
			}
			return delivery, nil
		}
		if row.PaymentMode == entities.InternshipUnpaid {
			if err := finishAgreement(tx, row, entities.AgreementCompleted); err != nil {
				return nil, err
			}
		} else {
			flow.Settlement = &entities.AgreementSettlement{Status: "pending", SeekerAmountToman: row.HeldAmountToman}
			if err := finishPaidInternship(tx, row, flow, now); err != nil {
				return nil, err
			}
		}
	case "request_revision":
		if comment == "" || (input.RevisionDeadline == nil && internshipAgreementVersion(flow) == nil) ||
			(input.RevisionDeadline != nil && !input.RevisionDeadline.After(now)) {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		delivery.RevisionDeadline = input.RevisionDeadline
	case "reject":
		if comment == "" || input.RevisionDeadline != nil {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		if _, err := createAgreementDispute(tx, actor, row, flow, comment, id); err != nil {
			return nil, err
		}
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	delivery.Decision, delivery.Comment, delivery.DecidedAt = input.Decision, comment, &now
	return delivery, nil
}

func reportAgreement(actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementReportInput, now time.Time) (*entities.AgreementReport, error) {
	if !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if !row.Active || row.Entity().At(now).Status == entities.AgreementExpired {
		return nil, domainerrors.ErrAgreementConflict
	}
	subject, description := strings.TrimSpace(input.Subject), strings.TrimSpace(input.Description)
	if subject == "" || description == "" || !validAgreementLinks(input.Links) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	report := entities.AgreementReport{ID: uint64(len(flow.Reports) + 1), ReportedBy: actor.Role,
		Subject: subject, Description: description, Links: input.Links, Status: "open", CreatedAt: now}
	flow.Reports = append(flow.Reports, report)
	return &report, nil
}

func rateAgreement(actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementRatingInput, now time.Time) (*entities.AgreementRating, error) {
	if !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if row.Status != entities.AgreementCompleted && flow.InternshipPartialCompletion == nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	for _, rating := range flow.Ratings {
		if sameAgreementParty(rating.Role, actor.Role) {
			return nil, domainerrors.ErrAgreementConflict
		}
	}
	rating := entities.AgreementRating{Role: actor.Role, Score: input.Score, Comment: strings.TrimSpace(input.Comment), CreatedAt: now}
	flow.Ratings = append(flow.Ratings, rating)
	return &rating, nil
}
