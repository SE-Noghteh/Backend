package ports

import (
	"context"
	"encoding/json"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SignupReviewAccount struct {
	Status         valueobjects.SignupReviewStatus
	SessionVersion uint64
	Fields         map[string]json.RawMessage
	Documents      map[string]valueobjects.StoredObject
}

type SignupReviewRepository interface {
	LockSignup(context.Context, enums.AccountRole, uint64) (*SignupReviewAccount, error)
	SignupStatusByCode(context.Context, enums.AccountRole, string) (*valueobjects.SignupReviewStatus, error)
	ResubmitSignup(context.Context, enums.AccountRole, uint64, map[string]any) error
}
