package postgres

import (
	"context"
	"database/sql"
	"errors"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func (r *FinanceRepository) ContractStatement(ctx context.Context, owner entities.FinanceOwner, id uint64) (*entities.FinanceContractStatement, error) {
	var statement *entities.FinanceContractStatement
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		column := "employer_id"
		if owner.Side == entities.FinanceSeeker {
			column = "job_seeker_id"
		}
		var row models.WorkAgreementRow
		if err := tx.Where(column+" = ?", owner.ID).Take(&row, id).Error; err != nil {
			return financeNotFound(err)
		}
		var err error
		statement, err = contractFinanceStatement(tx, &row)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return statement, err
}

func contractFinanceStatement(tx *gorm.DB, row *models.WorkAgreementRow) (*entities.FinanceContractStatement, error) {
	result := entities.FinanceContractStatement{
		ContractID: row.ID, Title: row.Title, OpportunityType: row.OpportunityType, ContractStatus: row.Entity().At(tx.NowFunc()).Status,
		AgreedTotalToman: row.AmountToman, HeldToman: row.HeldAmountToman, FundingStatus: "unfunded",
		SettlementStatus: "open", Versions: []entities.FinanceVersionShare{},
	}
	var transfers struct{ Released, Refunded int64 }
	if err := tx.Model(&models.AgreementTransferRow{}).Select(
		"COALESCE(SUM(seeker_amount_toman), 0) AS released, COALESCE(SUM(employer_amount_toman), 0) AS refunded").
		Where("contract_id = ?", row.ID).Scan(&transfers).Error; err != nil {
		return nil, err
	}
	result.ReleasedToman, result.RefundedToman = transfers.Released, transfers.Refunded

	if row.VersionedWork {
		var flow models.WorkCollaborationRow
		if err := tx.Take(&flow, "contract_id = ?", row.ID).Error; err != nil {
			return nil, err
		}
		result.PaymentMode = string(entities.WorkReleasePerVersion)
		if flow.State.Terms != nil {
			result.PaymentMode = string(flow.State.Terms.ReleaseMode.OrDefault())
		}
		result.Versions, result.ApprovedAmountToman = workFinanceShares(row.AmountToman, &flow.State)
		result.ReleasedToman = flow.State.ReleasedToman
		if row.FundedAt != nil {
			result.FundedToman = row.AmountToman
		}
	} else {
		result.PaymentMode = string(row.PaymentMode)
		if err := fillContractPaymentStatement(tx, row, &result); err != nil {
			return nil, err
		}
	}
	// Prior refunds may relate to a previous signed price, so use net funding for the current snapshot.
	result.RemainingToFundToman = max(0, row.AmountToman-(result.FundedToman-result.RefundedToman))
	switch {
	case row.AmountToman == 0:
		result.FundingStatus = "not_required"
	case result.RemainingToFundToman == 0 && result.FundingStatus != "requires_reconciliation":
		result.FundingStatus = "funded"
	case row.VersionedWork && row.FundedAt != nil:
		result.FundingStatus, result.RemainingToFundToman = "funded", 0
	}
	if !row.Active {
		result.RemainingToFundToman = 0
	}
	switch {
	case result.DisputedToman > 0:
		result.SettlementStatus = "disputed"
	case result.HeldToman == 0 && (result.ReleasedToman > 0 || result.RefundedToman > 0 || row.Status == entities.AgreementCompleted):
		result.SettlementStatus = "settled"
	case result.ApprovedAmountToman > result.ReleasedToman && result.HeldToman > 0:
		result.SettlementStatus = "pending"
	}
	return &result, nil
}

func fillContractPaymentStatement(tx *gorm.DB, row *models.WorkAgreementRow, result *entities.FinanceContractStatement) error {
	var funding struct {
		Amount                                     int64
		Pending, Failed, Simulated, Reconciliation bool
	}
	if err := tx.Model(&models.WorkPaymentRow{}).Select(`
		COALESCE(SUM(amount_toman) FILTER (WHERE status IN ('held', 'released')), 0) AS amount,
		COALESCE(BOOL_OR(status = 'pending'), false) AS pending,
		COALESCE(BOOL_OR(status = 'failed'), false) AS failed,
		COALESCE(BOOL_OR(status = 'simulated'), false) AS simulated,
		COALESCE(BOOL_OR(status = 'requires_reconciliation'), false) AS reconciliation`).
		Where("work_agreement_id = ?", row.ID).Scan(&funding).Error; err != nil {
		return err
	}
	result.FundedToman = funding.Amount
	switch {
	case funding.Reconciliation:
		result.FundingStatus = "requires_reconciliation"
	case funding.Pending:
		result.FundingStatus = "pending"
	case funding.Simulated:
		result.FundingStatus = "simulated"
	case funding.Failed:
		result.FundingStatus = "failed"
	}
	result.ApprovedAmountToman = result.ReleasedToman
	var workflow models.AgreementWorkflowRow
	err := tx.Take(&workflow, "contract_id = ?", row.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if openAgreementDispute(&workflow.State) {
		result.DisputedToman = row.HeldAmountToman
	}
	if settlement := workflow.State.Settlement; settlement != nil {
		result.ApprovedAmountToman = max(result.ApprovedAmountToman, settlement.SeekerAmountToman)
	}
	version := internshipAgreementVersion(&workflow.State)
	if version == nil {
		return nil
	}
	stages := version.Internship.Internship.Stages
	remaining := row.AmountToman
	cumulative := 0
	var approved int64
	for index, stage := range stages {
		share := installmentPercentage(row.AmountToman, int64(stage.PaymentPercent))
		if row.PaymentMode == entities.InternshipEnd {
			share = percentageOfToman(row.AmountToman, cumulative+stage.PaymentPercent) - percentageOfToman(row.AmountToman, cumulative)
			cumulative += stage.PaymentPercent
		}
		if index == len(stages)-1 {
			share = remaining
		}
		remaining -= share
		isApproved := internshipStageApproved(&workflow.State, stage.ID)
		result.Versions = append(result.Versions, entities.FinanceVersionShare{
			Version: index + 1, Title: stage.Title, SharePercent: stage.PaymentPercent, AmountToman: share, Approved: isApproved,
		})
		if isApproved {
			approved += share
		}
	}
	result.ApprovedAmountToman = max(result.ApprovedAmountToman, approved)
	return nil
}

func percentageOfToman(amount int64, percent int) int64 {
	// Multiply only the bounded remainder to avoid exceeding int64.
	return (amount/100)*int64(percent) + (amount%100)*int64(percent)/100
}

func workFinanceShares(amount int64, state *entities.WorkCollaboration) ([]entities.FinanceVersionShare, int64) {
	shares := []entities.FinanceVersionShare{}
	if len(state.DeliveryPlans) == 0 {
		return shares, 0
	}
	versions := state.DeliveryPlans[len(state.DeliveryPlans)-1].Versions
	cumulative := 0
	var previous, approved int64
	for i, version := range versions {
		cumulative += version.PaymentPercent
		target := percentageOfToman(amount, cumulative)
		share := entities.FinanceVersionShare{
			Version: i + 1, Title: version.Title, SharePercent: version.PaymentPercent, AmountToman: target - previous,
			Approved: i < len(state.Deliveries) && state.Deliveries[i].ApprovedAt != nil,
		}
		if share.Approved {
			approved += share.AmountToman
		}
		previous = target
		shares = append(shares, share)
	}
	return shares, approved
}

func (r *FinanceRepository) SettlePartialWork(ctx context.Context, id uint64, admin, reason string) (*entities.FinanceContractStatement, error) {
	var statement *entities.FinanceContractStatement
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockAgreement(tx, id)
		if err != nil {
			return financeNotFound(err)
		}
		if !row.VersionedWork || row.OpportunityType != entities.WorkPosting {
			return domainerrors.ErrFinanceNotFound
		}
		reference := contractFinanceID("work-partial", id)
		if row.Status == entities.AgreementEndedCancelled {
			var recorded models.AgreementTransferRow
			if err := tx.Take(&recorded, "reference = ? AND contract_id = ?", reference, id).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return domainerrors.ErrFinanceConflict
				}
				return err
			}
			if recorded.Reason != reason {
				return domainerrors.ErrFinanceConflict
			}
			statement, err = contractFinanceStatement(tx, row)
			return err
		}
		now := tx.NowFunc()
		if !row.Active || row.FundedAt == nil || row.EndsAt == nil || row.HeldAmountToman <= 0 ||
			now.Before(row.EndsAt.In(agreementTimeZone).AddDate(0, 0, 1)) {
			return domainerrors.ErrFinanceConflict
		}
		var flow models.WorkCollaborationRow
		if err := tx.Take(&flow, "contract_id = ?", id).Error; err != nil {
			return err
		}
		if delivery := currentWorkDelivery(&flow.State); delivery != nil && waitingWorkReview(delivery) {
			return domainerrors.ErrFinanceConflict
		}
		_, approved := workFinanceShares(row.AmountToman, &flow.State)
		pay := approved - flow.State.ReleasedToman
		if pay < 0 || pay > row.HeldAmountToman {
			return domainerrors.ErrFinanceConflict
		}
		input := entities.AgreementSettlementInput{
			Status: "completed", Destination: "wallet", SeekerAmountToman: pay, EmployerAmountToman: row.HeldAmountToman - pay,
		}
		if err := saveAgreementTransfer(tx, row, reference, admin, input, reason); err != nil {
			return err
		}
		flow.State.ReleasedToman += pay
		row.HeldAmountToman, row.Reason = 0, reason
		if err := tx.Save(&flow).Error; err != nil {
			return err
		}
		if err := closeAgreement(tx, row, entities.AgreementEndedCancelled, now); err != nil {
			return err
		}
		statement, err = contractFinanceStatement(tx, row)
		return err
	})
	return statement, err
}
