package service

import (
	"context"
	"crypto/rand"
	"strings"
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
}

func NewFinanceService(repo ports.FinanceRepository, postings *EmployerJobPostingService, agreements *WorkAgreementService) *FinanceService {
	return &FinanceService{FinanceRepository: repo, postings: postings, agreements: agreements}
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

func (s *FinanceService) TopUpWallet(ctx context.Context, id uint64, key string, input entities.FinanceTopUpInput) (*entities.FinanceTopUp, error) {
	if input.AmountToman <= 0 || (key != "" && !workPaymentKey.MatchString(key)) {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	if key == "" {
		key = "$auto:" + rand.Text()
	}
	return s.CreditTopUp(ctx, id, key, input)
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
	if !workPaymentKey.MatchString(key) || input.AmountToman <= 0 {
		return nil, domainerrors.ErrInvalidFinanceInput
	}
	return s.Withdraw(ctx, owner, key, input)
}

func (s *FinanceService) ResolveWithdrawal(ctx context.Context, id uint64, admin string, input entities.FinanceWithdrawalDecision) (*entities.FinanceAdminWithdrawal, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Status != "completed" || (input.Reason != "" && !validFinanceText(input.Reason, 500)) {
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
