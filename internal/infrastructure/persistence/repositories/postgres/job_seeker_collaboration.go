package postgres

import (
	"context"
	"database/sql"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
)

var activeCollaborationStatuses = []entities.WorkAgreementStatus{
	entities.AwaitingWorkTerms, entities.AwaitingWorkTermsApproval, entities.AwaitingWorkPlan,
	entities.AwaitingWorkPlanReview, entities.AwaitingWorkFinalApproval, entities.AwaitingWorkFunding,
	entities.AwaitingSeekerApproval, entities.AwaitingParentApproval, entities.AwaitingInternshipRevisions,
	entities.AwaitingInternshipSignatures, entities.AwaitingEmployerPayment,
	entities.AgreementScheduled, entities.AgreementInProgress,
}

var cancelledCollaborationStatuses = []entities.WorkAgreementStatus{
	entities.AgreementCancelled, entities.AgreementSeekerRejected, entities.AgreementParentRejected,
	entities.AgreementExpired, entities.AgreementEndedCancelled, entities.AgreementSeekerCancelled,
}

type jobSeekerCollaborationRow struct {
	ContractID       uint64
	VersionedWork    bool
	JobPostingID     uint64
	Title            string
	EmployerName     string
	OpportunityType  entities.JobPostingType
	DeliveryDeadline string
	Status           entities.WorkAgreementStatus
}

func (r *WorkAgreementRepository) JobSeekerCollaborations(ctx context.Context, seekerID uint64, filters entities.JobSeekerCollaborationFilters) (*entities.JobSeekerCollaborationPage, error) {
	page := &entities.JobSeekerCollaborationPage{
		Data: []entities.JobSeekerCollaboration{}, Limit: filters.Limit, Offset: filters.Offset,
	}
	var rows []jobSeekerCollaborationRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		agreements := scopedAgreements(tx, entities.AgreementActor{ID: seekerID, Role: enums.RoleJobSeeker}).
			Select(`work_agreements.*, ` + agreementStatusSQL + ` AS effective_status`)
		base := tx.Table("(?) AS cards", agreements)
		if err := base.Session(&gorm.Session{}).Where("effective_status IN ?", activeCollaborationStatuses).
			Count(&page.ActiveCount).Error; err != nil {
			return err
		}
		switch filters.Tab {
		case entities.CollaborationTabActive:
			base = base.Where("effective_status IN ?", activeCollaborationStatuses)
		case entities.CollaborationTabCompleted:
			base = base.Where("effective_status = ?", entities.AgreementCompleted)
		case entities.CollaborationTabCancelled:
			base = base.Where("effective_status IN ?", cancelledCollaborationStatuses)
		}
		if err := base.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
			return err
		}
		return base.
			Joins("LEFT JOIN individual_employers AS individual ON individual.employer_id = cards.employer_id").
			Joins("LEFT JOIN legal_employers AS legal ON legal.employer_id = cards.employer_id").
			Select(`cards.id AS contract_id, cards.job_posting_id, cards.title, effective_status AS status,
				COALESCE(NULLIF(legal.company_name, ''), NULLIF(individual.business_name, ''),
					CONCAT_WS(' ', individual.first_name, individual.last_name)) AS employer_name,
				cards.opportunity_type, cards.versioned_work,
				CASE WHEN cards.versioned_work THEN to_char(cards.ends_at AT TIME ZONE 'Asia/Tehran', 'YYYY-MM-DD')
					ELSE COALESCE(cards.terms->>'delivery_deadline', to_char(cards.ends_at AT TIME ZONE 'Asia/Tehran', 'YYYY-MM-DD')) END AS delivery_deadline`).
			Order("cards.created_at DESC, cards.id DESC").Limit(filters.Limit).Offset(filters.Offset).Scan(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		card := entities.JobSeekerCollaboration{
			ContractID: row.ContractID, JobPostingID: row.JobPostingID, Title: row.Title,
			EmployerName: row.EmployerName, OpportunityType: row.OpportunityType,
			DeliveryDeadline: row.DeliveryDeadline, Status: row.Status, VersionedWork: row.VersionedWork,
		}
		page.Data = append(page.Data, card.WithProgress())
	}
	return page, nil
}
