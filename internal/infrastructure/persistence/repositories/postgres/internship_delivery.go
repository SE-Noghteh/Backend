package postgres

import (
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func internshipStageApproved(flow *entities.AgreementWorkflow, stageID string) bool {
	for _, delivery := range flow.Deliveries {
		if delivery.StageID == stageID && delivery.Decision == "approve" {
			return true
		}
	}
	return false
}

func currentInternshipStage(flow *entities.AgreementWorkflow, terms *entities.InternshipTerms) *entities.InternshipStage {
	for index := range terms.Stages {
		if stage := &terms.Stages[index]; !internshipStageApproved(flow, stage.ID) {
			return stage
		}
	}
	return nil
}

func internshipProgress(flow *entities.AgreementWorkflow, terms *entities.InternshipTerms) *entities.InternshipProgress {
	progress := &entities.InternshipProgress{TotalStages: len(terms.Stages)}
	for _, stage := range terms.Stages {
		if internshipStageApproved(flow, stage.ID) {
			progress.ApprovedStages++
		} else if progress.CurrentStageID == "" {
			progress.CurrentStageID = stage.ID
		}
	}
	if progress.TotalStages > 0 {
		progress.Percent = 100 * progress.ApprovedStages / progress.TotalStages
	}
	return progress
}

func createInternshipFundingPlan(tx *gorm.DB, row *models.WorkAgreementRow, terms *entities.InternshipTerms) error {
	items := []models.AgreementInstallmentRow{{AgreementInstallment: entities.AgreementInstallment{
		ContractID: row.ID, Number: 1, AmountToman: row.AmountToman,
		DueAt: row.StartsAt, PayoutDueAt: *row.EndsAt, FundingStatus: "pending", PayoutStatus: "pending",
	}}}
	if row.PaymentMode == entities.InternshipPerStage {
		items = make([]models.AgreementInstallmentRow, 0, len(terms.Stages))
		remaining := row.AmountToman
		for index, stage := range terms.Stages {
			amount := installmentPercentage(row.AmountToman, int64(stage.PaymentPercent))
			if index == len(terms.Stages)-1 {
				amount = remaining
			}
			remaining -= amount
			deadline, err := agreementDate(stage.Deadline)
			if err != nil {
				return err
			}
			items = append(items, models.AgreementInstallmentRow{AgreementInstallment: entities.AgreementInstallment{
				ContractID: row.ID, Number: index + 1, StageID: stage.ID, AmountToman: amount,
				DueAt: row.StartsAt, PayoutDueAt: deadline, FundingStatus: "pending", PayoutStatus: "pending",
			}})
		}
	}
	return tx.Create(&items).Error
}

func approveInternshipStage(tx *gorm.DB, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, terms *entities.InternshipTerms, stageID string, now time.Time) error {
	if row.PaymentMode == entities.InternshipPerStage {
		if err := tx.Model(&models.AgreementInstallmentRow{}).Where("contract_id = ? AND stage_id = ?", row.ID, stageID).
			Update("payout_due_at", now).Error; err != nil {
			return err
		}
	}
	if currentInternshipStage(flow, terms) != nil {
		return nil
	}
	if row.PaymentMode == entities.InternshipUnpaid {
		if err := issueInternshipCertificate(tx, row, flow, now); err != nil {
			return err
		}
		return finishAgreement(tx, row, entities.AgreementCompleted)
	}
	if row.PaymentMode == entities.InternshipEnd {
		if err := tx.Model(&models.AgreementInstallmentRow{}).Where("contract_id = ?", row.ID).Update("payout_due_at", now).Error; err != nil {
			return err
		}
	}
	flow.Settlement = &entities.AgreementSettlement{Status: "pending", SeekerAmountToman: row.AmountToman}
	row.Status = entities.AgreementCompleted
	if err := tx.Save(row).Error; err != nil {
		return err
	}
	return finishPaidInternship(tx, row, flow, now)
}
