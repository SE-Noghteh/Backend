package postgres

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func (r *WorkAgreementRepository) InternshipEnrollments(ctx context.Context, actor entities.AgreementActor, postingID uint64, limit, offset int) (*entities.InternshipEnrollmentPage, error) {
	page := &entities.InternshipEnrollmentPage{Data: []entities.InternshipEnrollment{}, Limit: limit, Offset: offset}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := scopedAgreements(tx, actor).Where("work_agreements.opportunity_type = 'internship'")
		if employerActor(actor) {
			var posting models.JobPostingModel
			if err := tx.Where("employer_id = ? AND details->>'opportunity_type' = 'internship'", actor.ID).Select("id").Take(&posting, postingID).Error; err != nil {
				return err
			}
			query = query.Where("work_agreements.job_posting_id = ?", postingID)
		} else if actor.Role != enums.RoleJobSeeker {
			return domainerrors.ErrAgreementNotFound
		}
		query = query.Joins("JOIN job_seekers ON job_seekers.id = work_agreements.job_seeker_id").
			Joins("LEFT JOIN agreement_workflows ON agreement_workflows.contract_id = work_agreements.id").
			Where(`(work_agreements.status IN ('scheduled','in_progress','completed') OR
				(work_agreements.status IN ('awaiting_employer_payment','cancelled') AND
				agreement_workflows.state #>> '{versions,-1,signed_at}' IS NOT NULL))`)
		if err := query.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
			return err
		}
		var rows []struct {
			entities.InternshipEnrollment
			State entities.AgreementWorkflow `gorm:"serializer:json"`
		}
		if err := query.Select(`work_agreements.id AS contract_id, work_agreements.job_posting_id AS posting_id,
			work_agreements.title, work_agreements.job_seeker_id, work_agreements.starts_at, work_agreements.ends_at,
			job_seekers.first_name, job_seekers.last_name, agreement_workflows.state, ` + agreementStatusSQL + ` AS status`).
			Order("work_agreements.id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if row.Status == entities.AgreementCompleted {
				row.ProgressPercent = 100
			}
			if version := internshipAgreementVersion(&row.State); version != nil {
				row.ProgressPercent = internshipProgress(&row.State, version.Internship.Internship).Percent
			}
			page.Data = append(page.Data, row.InternshipEnrollment)
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, mapAgreementError(err)
	}
	return page, nil
}

func recordInternshipActivity(actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.InternshipActivityInput, now time.Time) (*entities.InternshipActivity, error) {
	if row.OpportunityType != entities.InternshipPosting || !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if !agreementInWork(row, now) || !internshipEnrolled(row, flow) || row.EndsAt == nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	start, err := agreementDate(input.PeriodStart)
	if err != nil {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	end, err := agreementDate(input.PeriodEnd)
	input.Activities = strings.TrimSpace(input.Activities)
	if err != nil || end.Before(start) || end.After(now) ||
		input.PeriodStart < row.StartsAt.In(agreementTimeZone).Format(time.DateOnly) ||
		input.PeriodEnd > row.EndsAt.In(agreementTimeZone).Format(time.DateOnly) ||
		input.Activities == "" || input.ProgressPercent == nil || *input.ProgressPercent < 0 || *input.ProgressPercent > 100 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	activity := entities.InternshipActivity{ID: uint64(len(flow.InternshipActivities) + 1), InternshipActivityInput: input,
		AuthorRole: actor.Role, AuthorID: actor.ID, CreatedAt: now}
	flow.InternshipActivities = append(flow.InternshipActivities, activity)
	return &activity, nil
}
