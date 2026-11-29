package ports

import (
	"context"

	"zedlancer/backend/internal/domain/enums"
)

type AccountForDeletion struct {
	Phone          string
	PasswordHash   string
	SessionVersion uint64
	DocumentKeys   []string
}

type AccountDeletionRepository interface {
	LockAccount(context.Context, enums.AccountRole, uint64) (*AccountForDeletion, error)
	DeleteAccount(context.Context, enums.AccountRole, uint64, string) ([]string, error)
}
