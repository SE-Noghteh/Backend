package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SignupReviewService struct {
	uow       ports.UnitOfWork
	tokens    ports.TokenManager
	passwords ports.PasswordHasher
	storage   ports.Storage
	media     ports.MediaValidator
}

func NewSignupReviewService(uow ports.UnitOfWork, tokens ports.TokenManager, passwords ports.PasswordHasher, storage ports.Storage, media ports.MediaValidator) *SignupReviewService {
	return &SignupReviewService{uow: uow, tokens: tokens, passwords: passwords, storage: storage, media: media}
}

func (s *SignupReviewService) withAccount(ctx context.Context, role enums.AccountRole, token string, fn func(ports.SignupReviewRepository, uint64, *ports.SignupReviewAccount) error) error {
	return s.uow.WithTransaction(func(factory ports.RepositoryFactory) error {
		principal, err := activePrincipal(ctx, factory, s.tokens, token, role)
		if err != nil {
			return err
		}
		repo := factory.SignupReviewRepository()
		account, err := repo.LockSignup(ctx, role, principal.ID)
		if errors.Is(err, domainerrors.ErrReviewNotFound) {
			return domainerrors.ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		if account.SessionVersion != principal.SessionVersion {
			return domainerrors.ErrUnauthenticated
		}
		return fn(repo, principal.ID, account)
	})
}

func (s *SignupReviewService) Status(ctx context.Context, role enums.AccountRole, token, code string) (*valueobjects.SignupReviewStatus, error) {
	var status *valueobjects.SignupReviewStatus
	if code != "" {
		if len(code) != 35 {
			return nil, domainerrors.ErrReviewNotFound
		}
		err := s.uow.WithTransaction(func(factory ports.RepositoryFactory) error {
			var err error
			status, err = factory.SignupReviewRepository().SignupStatusByCode(ctx, role, code)
			return err
		})
		return status, err
	}
	if token == "" {
		return nil, domainerrors.ErrUnauthenticated
	}
	err := s.withAccount(ctx, role, token, func(_ ports.SignupReviewRepository, _ uint64, account *ports.SignupReviewAccount) error {
		status = &account.Status
		return nil
	})
	return status, err
}

func (s *SignupReviewService) Form(ctx context.Context, role enums.AccountRole, token string) (*usecase.SignupForm, error) {
	var form *usecase.SignupForm
	err := s.withAccount(ctx, role, token, func(_ ports.SignupReviewRepository, _ uint64, account *ports.SignupReviewAccount) error {
		form = &usecase.SignupForm{SignupReviewStatus: account.Status, Data: account.Fields, DocumentURLs: make(map[string]string)}
		for field, object := range account.Documents {
			url, err := employerDocumentURL(ctx, s.storage, &object)
			if err != nil {
				return err
			}
			form.DocumentURLs[field] = url
		}
		return nil
	})
	return form, err
}

func (s *SignupReviewService) Resubmit(ctx context.Context, role enums.AccountRole, token string, in usecase.SignupCorrection) (*valueobjects.SignupReviewStatus, error) {
	var uploaded, replaced []string
	var status *valueobjects.SignupReviewStatus
	err := s.withAccount(ctx, role, token, func(repo ports.SignupReviewRepository, id uint64, account *ports.SignupReviewAccount) error {
		if account.Status.Status != "needs_correction" || account.Status.CorrectionAttempts != in.ExpectedAttempt ||
			account.Status.CorrectionsRemaining <= 0 {
			return domainerrors.ErrSignupReviewConflict
		}
		changes, files, err := s.signupChanges(role, account, in)
		if err != nil {
			return err
		}
		if len(changes) == 0 && len(files) == 0 {
			return domainerrors.ErrInvalidSignup
		}
		if len(files) > 0 {
			objects, err := uploadEmployerFiles(ctx, s.storage, s.media, signupUploadNamespace(role), files, &uploaded)
			if err != nil {
				return err
			}
			for field, object := range objects {
				encoded, err := json.Marshal(object)
				if err != nil {
					return err
				}
				changes[field] = string(encoded)
			}
		}
		for field, object := range account.Documents {
			if _, changed := changes[field]; changed {
				replaced = append(replaced, object.Key)
			}
		}
		if err := repo.ResubmitSignup(ctx, role, id, changes); err != nil {
			return err
		}
		submission, err := repo.LockSignup(ctx, role, id)
		if err != nil {
			return err
		}
		status = &submission.Status
		return nil
	})
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, uploaded)
		return nil, err
	}
	cleanupEmployerUploads(ctx, s.storage, replaced)
	return status, nil
}

func signupUploadNamespace(role enums.AccountRole) string {
	switch role {
	case enums.RoleJobSeeker:
		return "job-seekers"
	case enums.RoleParent:
		return "parents"
	case enums.RoleIndividualEmployer:
		return "individual-employers"
	default:
		return "legal-employers"
	}
}

func (s *SignupReviewService) signupChanges(role enums.AccountRole, account *ports.SignupReviewAccount, in usecase.SignupCorrection) (map[string]any, []employerUpload, error) {
	fields, documents := valueobjects.SignupFields(role)
	merged := maps.Clone(account.Fields)
	changes := make(map[string]any)
	present := make(map[string]bool, len(documents))
	for name := range account.Documents {
		present[name] = true
	}
	invalid := func(field string) error { return fmt.Errorf("%w: %s", domainerrors.ErrInvalidSignup, field) }
	for name, value := range in.Data {
		isNull := bytes.Equal(bytes.TrimSpace(value), []byte("null"))
		switch {
		case slices.Contains(fields, name):
			if isNull && !optionalSignupField(name) {
				return nil, nil, invalid(name)
			}
			merged[name] = value
		case name == "phone":
			var submitted, verified string
			if json.Unmarshal(value, &submitted) != nil || json.Unmarshal(account.Fields[name], &verified) != nil {
				return nil, nil, invalid(name)
			}
			phone, err := normalizePhone(submitted)
			if err != nil || phone != verified {
				return nil, nil, invalid(name)
			}
		case name == "password":
			var password string
			if err := json.Unmarshal(value, &password); err != nil {
				return nil, nil, invalid(name)
			}
			if role == enums.RoleJobSeeker || role == enums.RoleParent {
				if len(password) < 8 || len(password) > 72 {
					return nil, nil, invalid("password must contain 8 to 72 bytes")
				}
			} else if err := validateEmployerPassword(password); err != nil {
				return nil, nil, err
			}
			hash, err := s.passwords.Hash(password)
			if err != nil {
				return nil, nil, err
			}
			changes["password_hash"] = hash
			changes["session_version"] = account.SessionVersion + 1
		case slices.Contains(documents, name) && isNull && optionalSignupDocument(name) && in.Files[name] == nil:
			if present[name] {
				present[name] = false
				changes[name] = nil
			}
		default:
			return nil, nil, invalid(name)
		}
	}
	var uploads []employerUpload
	for name, file := range in.Files {
		if !slices.Contains(documents, name) {
			return nil, nil, invalid(name)
		}
		if (role == enums.RoleParent || role == enums.RoleJobSeeker) && name == "identity_document" {
			switch strings.ToLower(filepath.Ext(file.Name)) {
			case ".png", ".jpg", ".jpeg":
			default:
				return nil, nil, fmt.Errorf("%w: identity_document must be PNG or JPEG", domainerrors.ErrInvalidUpload)
			}
		}
		present[name] = true
		uploads = append(uploads, employerUpload{kind: name, file: file, video: name == "verification_video" || name == "consent_video"})
	}
	for _, name := range documents {
		if !optionalSignupDocument(name) && !present[name] {
			return nil, nil, fmt.Errorf("%w: %s is required", domainerrors.ErrInvalidUpload, name)
		}
	}
	normalized, err := validateSignupCorrection(role, merged, present)
	if err != nil {
		return nil, nil, err
	}
	for name := range in.Data {
		if !slices.Contains(fields, name) {
			continue
		}
		value, err := signupFieldValue(name, normalized[name])
		if err != nil {
			return nil, nil, err
		}
		var saved any
		if err := json.Unmarshal(account.Fields[name], &saved); err != nil {
			return nil, nil, err
		}
		if reflect.DeepEqual(saved, value) {
			continue
		}
		if name == "interests" || name == "activities" {
			changes[name] = string(normalized[name])
		} else {
			changes[name] = value
		}
	}
	return changes, uploads, nil
}

func signupFieldValue(name string, data json.RawMessage) (any, error) {
	if name == "birth_date" {
		var birth valueobjects.JalaliDate
		if err := json.Unmarshal(data, &birth); err != nil {
			return nil, err
		}
		return birth.String(), nil
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, err
	}
	if optionalSignupField(name) && value == "" {
		return nil, nil
	}
	return value, nil
}

func optionalSignupField(field string) bool {
	return field == "business_name" || field == "business_activity" || field == "website" || field == "email"
}

func optionalSignupDocument(field string) bool {
	return field == "business_license" || field == "activity_license" || field == "authorization_document"
}

func validateSignupCorrection(role enums.AccountRole, data map[string]json.RawMessage, documents map[string]bool) (map[string]json.RawMessage, error) {
	// The existing signup form accepts separate Jalali date components. Also accept
	// the YYYY/MM/DD string returned by GET /signup.
	if date := data["birth_date"]; len(date) > 0 && date[0] == '"' {
		var text string
		var birth valueobjects.JalaliDate
		if err := json.Unmarshal(date, &text); err != nil {
			return nil, fmt.Errorf("%w: birth_date", domainerrors.ErrInvalidSignup)
		}
		if count, err := fmt.Sscanf(text, "%d/%d/%d", &birth.Year, &birth.Month, &birth.Day); err != nil || count != 3 || birth.String() != text {
			return nil, fmt.Errorf("%w: birth_date", domainerrors.ErrInvalidSignup)
		}
		encoded, err := json.Marshal(birth)
		if err != nil {
			return nil, err
		}
		data["birth_date"] = encoded
	}
	switch role {
	case enums.RoleJobSeeker:
		return normalizeSignupProfile(data, func(in *usecase.SignupJobSeeker) error {
			return validateJobSeekerProfile(in, time.Now().UTC())
		})
	case enums.RoleIndividualEmployer:
		return normalizeSignupProfile(data, validateIndividualEmployerProfile)
	case enums.RoleLegalEmployer:
		return normalizeSignupProfile(data, func(in *usecase.SignupLegalEmployer) error {
			return validateLegalEmployerProfile(in, documents["activity_license"], documents["authorization_document"])
		})
	default:
		return normalizeSignupProfile(data, validateParentCorrection)
	}
}

func normalizeSignupProfile[T any](data map[string]json.RawMessage, validate func(*T) error) (map[string]json.RawMessage, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var profile T
	if err := json.Unmarshal(payload, &profile); err != nil {
		return nil, fmt.Errorf("%w: %s", domainerrors.ErrInvalidSignup, err)
	}
	if err := validate(&profile); err != nil {
		return nil, err
	}
	payload, err = json.Marshal(profile)
	if err != nil {
		return nil, err
	}
	var normalized map[string]json.RawMessage
	err = json.Unmarshal(payload, &normalized)
	return normalized, err
}

type parentCorrectionProfile struct {
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	Relationship string `json:"relationship"`
}

func validateParentCorrection(profile *parentCorrectionProfile) error {
	profile.FirstName, profile.LastName = strings.TrimSpace(profile.FirstName), strings.TrimSpace(profile.LastName)
	if profile.FirstName == "" || utf8.RuneCountInString(profile.FirstName) > 100 {
		return invalidParent("first_name")
	}
	if profile.LastName == "" || utf8.RuneCountInString(profile.LastName) > 100 {
		return invalidParent("last_name")
	}
	if profile.Relationship != "father" && profile.Relationship != "mother" && profile.Relationship != "guardian" {
		return invalidParent("relationship must be father, mother, or guardian")
	}
	return nil
}
