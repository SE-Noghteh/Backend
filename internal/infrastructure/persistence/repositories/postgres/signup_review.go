package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type signupTable struct {
	model                  any
	idColumn, statusColumn string
	pending                string
	prefix                 string
}

func signupTableFor(role enums.AccountRole) signupTable {
	switch role {
	case enums.RoleJobSeeker:
		return signupTable{&models.JobSeekerModel{}, "id", "admin_approval_status", "pending", "JS"}
	case enums.RoleParent:
		return signupTable{&models.ParentModel{}, "id", "admin_approval_status", "pending", "PA"}
	case enums.RoleIndividualEmployer:
		return signupTable{&models.IndividualEmployerModel{}, "employer_id", "review_status", "pending_review", "IE"}
	case enums.RoleLegalEmployer:
		return signupTable{&models.LegalEmployerModel{}, "employer_id", "review_status", "pending_review", "LE"}
	}
	panic("unsupported signup role")
}

func newSignupTrackingCode(role enums.AccountRole) *string {
	var nonce [16]byte
	rand.Read(nonce[:])
	code := signupTableFor(role).prefix + "-" + hex.EncodeToString(nonce[:])
	return &code
}

func signupMetadata(model models.SignupReviewModel) valueobjects.SignupReviewMetadata {
	meta := valueobjects.SignupReviewMetadata{CorrectionAttempts: model.CorrectionAttempts, FieldIssues: model.FieldIssues, CorrectionHistory: model.CorrectionHistory}
	if model.TrackingCode != nil {
		meta.TrackingCode = *model.TrackingCode
	}
	return meta
}

type signupReviewRow struct {
	models.SignupReviewModel
	AccountID      uint64
	SessionVersion uint64
	CreatedAt      time.Time
	ReviewedAt     *time.Time
	ReviewMessage  string
	ReviewStatus   string
	Profile        []byte
}

func (row signupReviewRow) status() valueobjects.SignupReviewStatus {
	status := valueobjects.SignupReviewStatus{
		Status: "pending", CreatedAt: row.CreatedAt, SubmittedAt: row.CreatedAt,
		ReviewedAt: row.ReviewedAt, ReviewMessage: row.ReviewMessage, FieldIssues: row.FieldIssues,
		CorrectionAttempts:   row.CorrectionAttempts,
		CorrectionsRemaining: valueobjects.MaxSignupCorrections - row.CorrectionAttempts,
		MaxCorrections:       valueobjects.MaxSignupCorrections,
		CorrectionHistory:    row.CorrectionHistory,
	}
	if row.TrackingCode != nil {
		status.TrackingCode = *row.TrackingCode
	}
	if row.SignupSubmittedAt != nil {
		status.SubmittedAt = *row.SignupSubmittedAt
	}
	if status.FieldIssues == nil {
		status.FieldIssues = []valueobjects.SignupFieldIssue{}
	}
	switch row.ReviewStatus {
	case "rejected":
		status.Status = "needs_correction"
	case "approved":
		status.Status = "approved"
	}
	return status
}

func (r *AdminReviewRepository) loadSignup(ctx context.Context, role enums.AccountRole, condition string, arg any, lock bool) (*signupReviewRow, error) {
	table := signupTableFor(role)
	fields, documents := valueobjects.SignupFields(role)
	columns := append(append([]string{"phone"}, fields...), documents...)
	pairs := make([]string, 0, len(columns))
	for _, column := range columns {
		pairs = append(pairs, "'"+column+"', "+column)
	}
	query := r.db.WithContext(ctx).Model(table.model).
		Select(table.idColumn+" AS account_id, "+table.statusColumn+" AS review_status, "+
			"created_at, session_version, tracking_code, correction_attempts, signup_submitted_at, field_issues, correction_history, "+
			"admin_reviewed_at AS reviewed_at, admin_review_message AS review_message, jsonb_build_object("+
			strings.Join(pairs, ", ")+") AS profile").
		Where(condition, arg).Where("phone_verified_at > ?", time.Time{})
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var row signupReviewRow
	result := query.Limit(1).Find(&row)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, domainerrors.ErrReviewNotFound
	}
	return &row, nil
}

func (r *AdminReviewRepository) ensureSignupTracking(ctx context.Context, role enums.AccountRole, row *signupReviewRow) error {
	if row.TrackingCode != nil {
		return nil
	}
	table := signupTableFor(role)
	row.TrackingCode = newSignupTrackingCode(role)
	return r.db.WithContext(ctx).Model(table.model).Where(table.idColumn+" = ?", row.AccountID).
		Update("tracking_code", row.TrackingCode).Error
}

func (r *AdminReviewRepository) lockSignupRow(ctx context.Context, role enums.AccountRole, id uint64) (*signupReviewRow, error) {
	if role != enums.RoleJobSeeker {
		if err := lockAccountPhone(ctx, r.db, role, id); err != nil {
			return nil, err
		}
	}
	table := signupTableFor(role)
	return r.loadSignup(ctx, role, table.idColumn+" = ?", id, true)
}

func (r *AdminReviewRepository) LockSignup(ctx context.Context, role enums.AccountRole, id uint64) (*ports.SignupReviewAccount, error) {
	row, err := r.lockSignupRow(ctx, role, id)
	if err != nil {
		return nil, err
	}
	if err := r.ensureSignupTracking(ctx, role, row); err != nil {
		return nil, err
	}
	account := &ports.SignupReviewAccount{
		Status: row.status(), SessionVersion: row.SessionVersion,
		Documents: make(map[string]valueobjects.StoredObject),
	}
	if err := json.Unmarshal(row.Profile, &account.Fields); err != nil {
		return nil, err
	}
	_, documents := valueobjects.SignupFields(role)
	for _, field := range documents {
		var object valueobjects.StoredObject
		if err := json.Unmarshal(account.Fields[field], &object); err != nil {
			return nil, err
		}
		if object.Key != "" {
			account.Documents[field] = object
		}
		delete(account.Fields, field)
	}
	if err := r.applyParentStatus(ctx, role, id, &account.Status); err != nil {
		return nil, err
	}
	return account, nil
}

func (r *AdminReviewRepository) applyParentStatus(ctx context.Context, role enums.AccountRole, id uint64, status *valueobjects.SignupReviewStatus) error {
	if role != enums.RoleJobSeeker || status.Status != "approved" {
		return nil
	}
	seeker, err := r.FindJobSeeker(ctx, id)
	if err != nil {
		return err
	}
	if seeker == nil {
		return domainerrors.ErrReviewNotFound
	}
	approval, err := seeker.ApprovalAt(time.Now())
	if err != nil {
		return err
	}
	if approval.SignupStatus != valueobjects.JobSeekerApproved {
		status.Status = "pending"
	}
	return nil
}

func (r *AdminReviewRepository) SignupStatusByCode(ctx context.Context, role enums.AccountRole, code string) (*valueobjects.SignupReviewStatus, error) {
	row, err := r.loadSignup(ctx, role, "tracking_code = ?", code, true)
	if err == nil {
		status := row.status()
		return &status, r.applyParentStatus(ctx, role, row.AccountID, &status)
	}
	if !errors.Is(err, domainerrors.ErrReviewNotFound) {
		return nil, err
	}
	var cancelled models.CancelledSignupModel
	result := r.db.WithContext(ctx).Where("tracking_code = ? AND role = ?", code, role).Limit(1).Find(&cancelled)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, domainerrors.ErrReviewNotFound
	}
	// Archived signups are final rejections, including records written as "cancelled".
	status := &cancelled.Status
	status.Status = valueobjects.SignupReviewRejected
	if len(status.CorrectionHistory) == 0 && (status.ReviewedAt != nil || status.ReviewMessage != "" || len(status.FieldIssues) > 0) {
		status.CorrectionHistory = []valueobjects.SignupCorrectionReview{{
			CorrectionAttempts: status.CorrectionAttempts, ReviewedAt: status.ReviewedAt,
			ReviewMessage: status.ReviewMessage, FieldIssues: status.FieldIssues,
		}}
	}
	return status, nil
}

func (r *AdminReviewRepository) ResubmitSignup(ctx context.Context, role enums.AccountRole, id uint64, changes map[string]any) error {
	table := signupTableFor(role)
	changes[table.statusColumn] = table.pending
	changes["correction_attempts"] = gorm.Expr("correction_attempts + 1")
	changes["signup_submitted_at"] = time.Now().UTC()
	changes["field_issues"] = nil
	changes["admin_review_message"] = ""
	changes["admin_reviewed_at"] = nil
	changes["admin_reviewed_by"] = ""
	result := r.db.WithContext(ctx).Model(table.model).
		Where(table.idColumn+" = ? AND "+table.statusColumn+" = ? AND correction_attempts < ?", id, "rejected", valueobjects.MaxSignupCorrections).
		Updates(changes)
	var pgErr *pgconn.PgError
	if errors.Is(result.Error, gorm.ErrDuplicatedKey) || (errors.As(result.Error, &pgErr) && pgErr.Code == "23505") {
		return domainerrors.ErrSignupConflict
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return domainerrors.ErrSignupReviewConflict
	}
	if role == enums.RoleParent {
		if relationship, changed := changes["relationship"]; changed {
			return r.db.WithContext(ctx).Model(&models.JobSeekerModel{}).Where("parent_id = ?", id).
				Update("parent_relationship", relationship).Error
		}
	}
	return nil
}

func (r *AdminReviewRepository) reviewSignup(ctx context.Context, role enums.AccountRole, id uint64, review valueobjects.AdminReview) ([]string, error) {
	table := signupTableFor(role)
	row, err := r.lockSignupRow(ctx, role, id)
	if err != nil {
		return nil, err
	}
	if (review.ExpectedCorrectionAttempt != nil && *review.ExpectedCorrectionAttempt != row.CorrectionAttempts) ||
		(row.CorrectionAttempts > 0 && (review.ExpectedCorrectionAttempt == nil || row.ReviewStatus != table.pending)) {
		return nil, domainerrors.ErrSignupReviewConflict
	}
	if len(review.FieldIssues) != 0 && row.ReviewStatus == "approved" {
		return nil, domainerrors.ErrSignupReviewConflict
	}
	rejected := review.AdminApprovalStatus == enums.AdminReviewRejected
	if rejected {
		row.CorrectionHistory = append(row.CorrectionHistory, review.CorrectionForAttempt(row.CorrectionAttempts))
	}
	if rejected && row.CorrectionAttempts == valueobjects.MaxSignupCorrections {
		if err := r.ensureSignupTracking(ctx, role, row); err != nil {
			return nil, err
		}
		status := row.status()
		status.Status = valueobjects.SignupReviewRejected
		status.ReviewedAt, status.ReviewMessage = review.AdminReviewedAt, review.AdminReviewMessage
		if review.FieldIssues != nil {
			status.FieldIssues = review.FieldIssues
		}
		if err := r.db.WithContext(ctx).Create(&models.CancelledSignupModel{TrackingCode: status.TrackingCode, Role: role, Status: status}).Error; err != nil {
			return nil, err
		}
		return r.deleteCancelledSignup(ctx, role, row)
	}
	updates := reviewUpdates(review)
	delete(updates, "admin_approval_status")
	updates[table.statusColumn] = review.AdminApprovalStatus
	encoded, err := json.Marshal(review.FieldIssues)
	if err != nil {
		return nil, err
	}
	updates["field_issues"] = string(encoded)
	if rejected {
		history, err := json.Marshal(row.CorrectionHistory)
		if err != nil {
			return nil, err
		}
		updates["correction_history"] = string(history)
	}
	return nil, r.db.WithContext(ctx).Model(table.model).Where(table.idColumn+" = ?", id).Updates(updates).Error
}

func (r *AdminReviewRepository) deleteCancelledSignup(ctx context.Context, role enums.AccountRole, row *signupReviewRow) ([]string, error) {
	var profile struct{ Phone string }
	if err := json.Unmarshal(row.Profile, &profile); err != nil {
		return nil, err
	}
	repo := NewAccountDeletionRepository(r.db)
	if role == enums.RoleJobSeeker {
		if err := NewJobSeekerRepository(r.db).LockPhone(ctx, profile.Phone); err != nil {
			return nil, err
		}
	}
	return repo.DeleteAccount(ctx, role, row.AccountID, profile.Phone)
}
