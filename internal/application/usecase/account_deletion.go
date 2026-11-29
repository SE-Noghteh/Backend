package usecase

import (
	"context"

	"zedlancer/backend/internal/domain/enums"
)

type AccountDeletionService interface {
	Delete(context.Context, enums.AccountRole, string, string) error
}
