package service

import (
	"context"

	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
)

type AccountDeletionService struct {
	uow       ports.UnitOfWork
	tokens    ports.TokenManager
	passwords ports.PasswordHasher
	storage   ports.Storage
}

func NewAccountDeletionService(uow ports.UnitOfWork, tokens ports.TokenManager, passwords ports.PasswordHasher, storage ports.Storage) *AccountDeletionService {
	return &AccountDeletionService{uow: uow, tokens: tokens, passwords: passwords, storage: storage}
}

func (s *AccountDeletionService) Delete(ctx context.Context, role enums.AccountRole, token, password string) error {
	var authErr error
	var removed []string
	err := s.uow.WithTransaction(func(factory ports.RepositoryFactory) error {
		principal, err := activePrincipal(ctx, factory, s.tokens, token, role)
		if err != nil {
			return err
		}
		repo := factory.AccountDeletionRepository()
		account, err := repo.LockAccount(ctx, role, principal.ID)
		if err != nil {
			return err
		}
		if account == nil || account.SessionVersion != principal.SessionVersion {
			return domainerrors.ErrUnauthenticated
		}

		attempts := factory.EmployerLoginAttemptRepository()
		minPasswordLength := 12
		if role == enums.RoleParent {
			attempts = factory.ParentRepository()
			minPasswordLength = 8
		}
		attempt, err := nextLoginAttempt(ctx, attempts, account.Phone)
		if err != nil {
			return err
		}
		if len(password) < minPasswordLength || len(password) > 72 || !s.passwords.Matches(account.PasswordHash, password) {
			attempt.Failures++
			authErr = domainerrors.ErrInvalidCredentials
			return attempts.SaveLoginAttempt(ctx, attempt)
		}
		postingKeys, err := repo.DeleteAccount(ctx, role, principal.ID, account.Phone)
		if err != nil {
			return err
		}
		removed = append(account.DocumentKeys, postingKeys...)
		return nil
	})
	if err != nil {
		return err
	}
	if authErr != nil {
		return authErr
	}
	cleanupEmployerUploads(ctx, s.storage, removed)
	return nil
}
