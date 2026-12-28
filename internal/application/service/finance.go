package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
)

type FinanceService struct {
	ports.FinanceRepository
	postings   *EmployerJobPostingService
	agreements *WorkAgreementService
	gateway    ports.WorkPaymentGateway
}

func NewFinanceService(repo ports.FinanceRepository, postings *EmployerJobPostingService, agreements *WorkAgreementService, gateway ports.WorkPaymentGateway) *FinanceService {
	return &FinanceService{FinanceRepository: repo, postings: postings, agreements: agreements, gateway: gateway}
}

func (s *FinanceService) Owner(ctx context.Context, token, side string) (entities.FinanceOwner, error) {
	owner := entities.FinanceOwner{Side: side}
	if side == entities.FinanceEmployer {
		id, err := s.postings.verifiedEmployerID(ctx, token)
		owner.ID = id
		return owner, err
	}
	actor, err := s.agreements.actor(ctx, token, enums.RoleJobSeeker)
	owner.ID = actor.ID
	return owner, err
}

func (s *FinanceService) StartTopUp(ctx context.Context, id uint64, key string, input entities.FinanceTopUpInput) (*entities.FinanceTopUp, error) {
	if !workPaymentKey.MatchString(key) {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	switch input.Purpose {
	case "wallet":
		if input.AmountToman <= 0 || input.ContractID != 0 {
			return nil, domainerrors.ErrInvalidFinanceInput
		}
	case "publication":
		if input.AmountToman != 0 || input.ContractID != 0 {
			return nil, domainerrors.ErrInvalidFinanceInput
		}
	case "contract":
		if input.AmountToman != 0 || input.ContractID == 0 {
			return nil, domainerrors.ErrInvalidFinanceInput
		}
	default:
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	if s.gateway.SimulationEnabled() {
		return nil, domainerrors.ErrWorkPaymentUnavailable
	}
	attempt, err := s.ReserveTopUp(ctx, id, key, input)
	if err != nil {
		return nil, err
	}
	if attempt.Status != "pending" || !attempt.ExpiresAt.After(time.Now()) {
		attempt.PaymentURL = ""
		return attempt, nil
	}
	if attempt.PaymentURL != "" {
		return attempt, nil
	}
	url, err := s.gateway.Create(ctx, attempt.ID, attempt.AmountToman, attempt.ExpiresAt)
	if err != nil {
		return nil, domainerrors.ErrWorkPaymentUnavailable
	}
	return s.SaveTopUpURL(ctx, attempt.ID, url)
}

func (s *FinanceService) TopUpStatus(ctx context.Context, ownerID uint64, id string) (*entities.FinanceTopUp, error) {
	attempt, err := s.TopUp(ctx, ownerID, id)
	if err == nil && (attempt.Status != "pending" || !attempt.ExpiresAt.After(time.Now())) {
		attempt.PaymentURL = ""
	}
	return attempt, err
}

func (s *FinanceService) RefreshTopUp(ctx context.Context, ownerID uint64, id string) (*entities.FinanceTopUp, error) {
	attempt, err := s.TopUpStatus(ctx, ownerID, id)
	if err != nil || attempt.Status == "paid" || attempt.Status == "requires_reconciliation" || attempt.Status == "refunded" {
		return attempt, err
	}
	if _, err := s.ReconcileCheckout(ctx, id); err != nil {
		return nil, err
	}
	return s.TopUpStatus(ctx, ownerID, id)
}

func (s *FinanceService) ReconcileCheckout(ctx context.Context, id string) (string, error) {
	suffix, finance := strings.CutPrefix(id, "F-")
	if !finance {
		payment, err := s.agreements.Confirm(ctx, id)
		if err != nil {
			return "", err
		}
		return string(payment.Status), nil
	}
	if !workPaymentID.MatchString(suffix) {
		return "", domainerrors.ErrInvalidFinanceInput
	}
	status, err := s.CheckoutStatus(ctx, id)
	if err != nil || status == "paid" || status == "requires_reconciliation" || status == "refunded" {
		return status, err
	}
	attempt, err := s.verifyFinanceTopUp(ctx, id, "", "")
	if err != nil {
		return "", err
	}
	return attempt.Status, nil
}

func (s *FinanceService) ResolveTopUp(ctx context.Context, id, admin string, input entities.FinanceTopUpDecision) (*entities.FinanceTopUp, error) {
	suffix, ok := strings.CutPrefix(id, "F-")
	input.Reason, input.Reference = strings.TrimSpace(input.Reason), strings.TrimSpace(input.Reference)
	if !ok || !workPaymentID.MatchString(suffix) || !validFinanceText(input.Reason, 500) {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	if input.Action == "refunded" {
		if !validFinanceText(input.Reference, 255) {
			return nil, domainerrors.ErrInvalidFinanceInput
		}
		return s.RecordTopUpRefund(ctx, id, admin, input)
	}
	status, err := s.CheckoutStatus(ctx, id)
	if err != nil {
		return nil, err
	}
	if input.Action != "verify" || input.Reference != "" || (status != "requires_reconciliation" && status != "paid") {
		return nil, domainerrors.ErrFinanceConflict
	}
	return s.verifyFinanceTopUp(ctx, id, admin, input.Reason)
}

func (s *FinanceService) verifyFinanceTopUp(ctx context.Context, id, admin, reason string) (*entities.FinanceTopUp, error) {
	verified, err := s.gateway.Verify(ctx, id)
	if err != nil {
		return nil, domainerrors.ErrWorkPaymentUnavailable
	}
	switch verified.Status {
	case "paid":
		if !validFinanceText(verified.Reference, 255) || strings.TrimSpace(verified.Reference) != verified.Reference ||
			verified.AmountToman <= 0 || verified.PaidAt.IsZero() || verified.PaidAt.After(time.Now()) {
			return nil, domainerrors.ErrWorkPaymentUnavailable
		}
	case "pending", "failed":
	default:
		return nil, domainerrors.ErrWorkPaymentUnavailable
	}
	return s.ConfirmTopUp(ctx, id, verified, admin, reason)
}

func (s *FinanceService) SaveDestination(ctx context.Context, owner entities.FinanceOwner, input entities.FinanceDestinationInput) (*entities.FinanceDestination, error) {
	number := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) || r == '-':
			return -1
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		}
		return unicode.ToUpper(r)
	}, input.Number)
	holder, bank := strings.TrimSpace(input.HolderName), strings.TrimSpace(input.BankName)
	if !validFinanceText(holder, 120) || (bank != "" && !validFinanceText(bank, 100)) {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	kind, digits := "card", number
	if rest, ok := strings.CutPrefix(number, "IR"); ok {
		kind, digits = "iban", rest
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return nil, domainerrors.ErrInvalidFinanceInput
		}
	}
	var prefix string
	switch {
	case kind == "card" && len(digits) == 16:
		prefix = "•••• •••• •••• "
	case kind == "iban" && len(digits) == 24 && validIranianIBAN(digits):
		prefix = "IR •••• •••• "
	default:
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	last := digits[len(digits)-4:]
	return s.AddDestination(ctx, owner, entities.FinanceDestination{
		Kind: kind, HolderName: holder, BankName: bank, LastFour: last, MaskedNumber: prefix + last, VerificationStatus: "pending",
	}, input.Default)
}

func validIranianIBAN(digits string) bool {
	remainder := 0
	// IBAN check order moves IR and the two check digits to the end. I = 18, R = 27.
	for _, digit := range digits[2:] + "1827" + digits[:2] {
		remainder = (remainder*10 + int(digit-'0')) % 97
	}
	return remainder == 1
}

func validFinanceText(value string, maxLength int) bool {
	return strings.TrimSpace(value) != "" && len([]rune(value)) <= maxLength &&
		strings.IndexFunc(value, unicode.IsControl) == -1
}

func (s *FinanceService) RequestWithdrawal(ctx context.Context, owner entities.FinanceOwner, key string, input entities.FinanceWithdrawalInput) (*entities.FinanceWithdrawal, error) {
	if !workPaymentKey.MatchString(key) || input.AmountToman <= 0 || input.DestinationID == 0 {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	return s.Withdraw(ctx, owner, key, input)
}

func (s *FinanceService) ResolveWithdrawal(ctx context.Context, id uint64, admin string, input entities.FinanceWithdrawalDecision) (*entities.FinanceAdminWithdrawal, error) {
	input.Reason, input.Reference = strings.TrimSpace(input.Reason), strings.TrimSpace(input.Reference)
	if (input.Status == "paid" || input.Status == "reversed") && !validFinanceText(input.Reference, 255) {
		return nil, fmt.Errorf("%w: a bank reference is required", domainerrors.ErrInvalidFinanceInput)
	}
	if (input.Status == "rejected" || input.Status == "failed" || input.Status == "reversed") &&
		!validFinanceText(input.Reason, 500) {
		return nil, fmt.Errorf("%w: a reason is required", domainerrors.ErrInvalidFinanceInput)
	}
	if input.Reference != "" && !validFinanceText(input.Reference, 255) ||
		input.Reason != "" && !validFinanceText(input.Reason, 500) {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	return s.DecideWithdrawal(ctx, id, admin, input)
}

func (s *FinanceService) ResolvePartialWork(ctx context.Context, id uint64, admin, reason string) (*entities.FinanceContractStatement, error) {
	reason = strings.TrimSpace(reason)
	if !validFinanceText(reason, 500) {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	return s.SettlePartialWork(ctx, id, admin, reason)
}

func (s *FinanceService) ReviewBankDestination(ctx context.Context, id uint64, admin string, input entities.FinanceDestinationDecision) (*entities.FinanceAdminDestination, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	input.VerificationReference = strings.TrimSpace(input.VerificationReference)
	if !validFinanceText(input.Reason, 500) ||
		(input.Status == "verified" && !validFinanceText(input.VerificationReference, 255)) ||
		(input.Status == "rejected" && input.VerificationReference != "") {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	return s.ReviewDestination(ctx, id, admin, input)
}
