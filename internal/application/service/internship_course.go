package service

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
)

func (s *WorkAgreementService) InternshipEnrollments(ctx context.Context, token string, role enums.AccountRole, posting uint64, limit, offset int) (*entities.InternshipEnrollmentPage, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.repository().InternshipEnrollments(ctx, actor, posting, limit, offset)
}

func (s *WorkAgreementService) InternshipCertificate(ctx context.Context, token string, id uint64) (*entities.InternshipCertificate, error) {
	actor, err := s.contractActor(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.repository().InternshipCertificate(ctx, actor, id)
}

func (s *WorkAgreementService) VerifyInternshipCertificate(ctx context.Context, code string) (*entities.InternshipCertificateVerification, error) {
	if len(code) != 26 {
		return nil, domainerrors.ErrAgreementNotFound
	}
	return s.repository().VerifyInternshipCertificate(ctx, code)
}
