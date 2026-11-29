package postgres

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type JobPostingRepository struct{ db *gorm.DB }

func NewJobPostingRepository(db *gorm.DB) *JobPostingRepository {
	return &JobPostingRepository{db: db}
}

func (r *JobPostingRepository) CreatePublished(ctx context.Context, posting *entities.JobPosting, publishedAt time.Time) error {
	model := models.JobPostingModel{
		EmployerID: posting.EmployerID, Title: posting.Title,
		Description: posting.Description, Details: posting.Details, Attachments: posting.Attachments,
		Status: "published", PublishedAt: &publishedAt, CreatedAt: publishedAt, UpdatedAt: publishedAt,
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		return err
	}
	posting.ID, posting.Status = model.ID, model.Status
	posting.CreatedAt, posting.UpdatedAt = model.CreatedAt, model.UpdatedAt
	return nil
}

func (r *JobPostingRepository) FindOwned(ctx context.Context, id, employerID uint64, kind entities.JobPostingType, lock bool) (*entities.JobPosting, error) {
	query := r.db.WithContext(ctx).Where("id = ? AND employer_id = ? AND details->>'opportunity_type' = ?", id, employerID, kind)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var model models.JobPostingModel
	if err := query.Take(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainerrors.ErrJobPostingNotFound
		}
		return nil, err
	}
	return &entities.JobPosting{
		ID: model.ID, EmployerID: model.EmployerID, Title: model.Title, Description: model.Description,
		Details: model.Details, Attachments: model.Attachments, Status: model.Status,
		CreatedAt: model.CreatedAt, UpdatedAt: model.UpdatedAt,
	}, nil
}

func (r *JobPostingRepository) UpdateOwned(ctx context.Context, posting *entities.JobPosting) error {
	fields := models.JobPostingModel{
		Title: posting.Title, Description: posting.Description, Details: posting.Details, Attachments: posting.Attachments,
	}
	return r.db.WithContext(ctx).Model(&models.JobPostingModel{}).
		Where("id = ? AND employer_id = ?", posting.ID, posting.EmployerID).
		Select("Title", "Description", "Details", "Attachments").Updates(&fields).Error
}

func (r *JobPostingRepository) DeleteOwned(ctx context.Context, id, employerID uint64) (bool, error) {
	result := r.db.WithContext(ctx).Where("id = ? AND employer_id = ?", id, employerID).
		Delete(&models.JobPostingModel{})
	return result.RowsAffected > 0, result.Error
}

func (r *JobPostingRepository) ListOwned(ctx context.Context, employerID uint64, filters entities.EmployerPostingFilters) (*entities.EmployerPostingPage, error) {
	query := r.db.WithContext(ctx).Model(&models.JobPostingModel{}).Where("employer_id = ?", employerID)
	if filters.OpportunityType != "" {
		query = query.Where("details->>'opportunity_type' = ?", filters.OpportunityType)
	}
	page := &entities.EmployerPostingPage{
		Data: make([]entities.EmployerPostingSummary, 0), Limit: filters.Limit, Offset: filters.Offset,
	}
	if err := query.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
		return nil, err
	}
	err := query.Select(`id, title, status, details->>'opportunity_type' AS opportunity_type,
		details->>'apply_deadline' AS apply_deadline, published_at, created_at, updated_at`).
		Order("created_at DESC, id DESC").Limit(filters.Limit).Offset(filters.Offset).Find(&page.Data).Error
	return page, err
}
