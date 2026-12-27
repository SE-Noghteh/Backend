package postgres

import (
	"context"
	"encoding/json"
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
	return r.createPosting(ctx, posting, "published", &publishedAt)
}

func (r *JobPostingRepository) CreateDraft(ctx context.Context, posting *entities.JobPosting) error {
	return r.createPosting(ctx, posting, "draft", nil)
}

func (r *JobPostingRepository) createPosting(ctx context.Context, posting *entities.JobPosting, status string, publishedAt *time.Time) error {
	model := models.JobPostingModel{
		EmployerID: posting.EmployerID, Title: posting.Title,
		Description: posting.Description, Details: posting.Details, Attachments: posting.Attachments,
		Status: status, PublishedAt: publishedAt,
	}
	if publishedAt != nil {
		model.CreatedAt, model.UpdatedAt = *publishedAt, *publishedAt
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		return err
	}
	posting.ID, posting.Status = model.ID, model.Status
	posting.CreatedAt, posting.UpdatedAt = model.CreatedAt, model.UpdatedAt
	return nil
}

func (r *JobPostingRepository) PublishDraft(ctx context.Context, id, employerID uint64, at time.Time) error {
	result := r.db.WithContext(ctx).Model(&models.JobPostingModel{}).
		Where("id = ? AND employer_id = ? AND status = 'draft'", id, employerID).
		Updates(map[string]any{"status": "published", "published_at": at})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return domainerrors.ErrJobPostingNotPublishable
	}
	return nil
}

func (r *JobPostingRepository) FindOwned(ctx context.Context, id, employerID uint64, kind entities.JobPostingType, lock bool) (*entities.JobPosting, error) {
	query := r.db.WithContext(ctx).Model(&models.JobPostingModel{}).Where("id = ? AND employer_id = ? AND details->>'opportunity_type' = ?", id, employerID, kind)
	if lock {
		query = query.Select("job_postings.*").Clauses(clause.Locking{Strength: "UPDATE"})
	} else {
		query = query.Select("job_postings.*, " + postingStatusSQL + " AS displayed_status")
	}
	var row struct {
		models.JobPostingModel
		DisplayedStatus string
	}
	if err := query.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainerrors.ErrJobPostingNotFound
		}
		return nil, err
	}
	model := row.JobPostingModel
	if row.DisplayedStatus != "" {
		model.Status = row.DisplayedStatus
	}
	return &entities.JobPosting{
		ID: model.ID, EmployerID: model.EmployerID, Title: model.Title, Description: model.Description,
		Details: model.Details, Attachments: model.Attachments, Status: model.Status,
		CreatedAt: model.CreatedAt, UpdatedAt: model.UpdatedAt,
	}, nil
}

func (r *JobPostingRepository) UpdateOwned(ctx context.Context, posting *entities.JobPosting) error {
	db := r.db.WithContext(ctx)
	var current models.JobPostingModel
	if err := db.Where("employer_id = ?", posting.EmployerID).Take(&current, posting.ID).Error; err != nil {
		return err
	}
	var details entities.JobPostingDetails
	if err := json.Unmarshal(posting.Details, &details); err != nil {
		return err
	}
	var original entities.JobPostingDetails
	if err := json.Unmarshal(current.Details, &original); err != nil {
		return err
	}
	if original.HasPostingPlan() && (current.Status == "closed" || !details.HasPostingPlan()) {
		return domainerrors.ErrAgreementConflict
	}
	var negotiating bool
	if details.OpportunityType == entities.InternshipPosting && details.Internship != nil {
		occupied, err := countInternshipSeats(db, posting.ID)
		if err != nil {
			return err
		}
		if occupied > details.Internship.SeatLimit() {
			return domainerrors.ErrInternshipCapacity
		}
	} else {
		var err error
		negotiating, err = refreshPostingWorkPlan(db, posting, current, details)
		if err != nil {
			return err
		}
	}

	fields := models.JobPostingModel{
		Title: posting.Title, Description: posting.Description, Details: posting.Details, Attachments: posting.Attachments,
	}
	query := db.Model(&models.JobPostingModel{}).Where("id = ? AND employer_id = ?", posting.ID, posting.EmployerID)
	if !negotiating {
		query = query.Where("status <> 'published' OR ("+openOpportunityDeadline+") OR (?::jsonb->>'apply_deadline') < "+currentTehranDate, string(posting.Details))
	}
	result := query.Select("Title", "Description", "Details", "Attachments").Updates(&fields)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return domainerrors.ErrAgreementConflict
	}
	return nil
}

func (r *JobPostingRepository) DeleteOwned(ctx context.Context, id, employerID uint64) ([]entities.JobPostingAttachment, error) {
	db := r.db.WithContext(ctx)
	files, err := internshipFilesForPostings(db, db.Model(&models.JobPostingModel{}).Select("id").
		Where("id = ? AND employer_id = ?", id, employerID))
	if err != nil {
		return nil, err
	}
	result := db.Where("id = ? AND employer_id = ?", id, employerID).Delete(&models.JobPostingModel{})
	return files, agreementDeletionError(result.Error)
}

func internshipFilesForPostings(db *gorm.DB, postings *gorm.DB) ([]entities.JobPostingAttachment, error) {
	var courses []models.InternshipLearningRow
	if err := db.Select("storage_keys").Where("posting_id IN (?)", postings).Find(&courses).Error; err != nil {
		return nil, err
	}
	var files []entities.JobPostingAttachment
	for _, course := range courses {
		for _, key := range course.StorageKeys {
			files = append(files, entities.JobPostingAttachment{Key: key})
		}
	}
	return files, nil
}

const postingStatusSQL = "CASE WHEN status = 'published' AND NOT COALESCE(" + openOpportunityDeadline + ", false) THEN 'expired' ELSE status END"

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
	err := query.Select(`id, title, CASE WHEN status = 'published' AND NOT COALESCE(` + openOpportunityDeadline + `, false)
		THEN 'expired' ELSE status END AS status, COALESCE(details->>'start_date', details#>>'{internship,start_date}') AS start_date, details->>'opportunity_type' AS opportunity_type,
		details->>'apply_deadline' AS apply_deadline, published_at, created_at, updated_at`).
		Order("created_at DESC, id DESC").Limit(filters.Limit).Offset(filters.Offset).Find(&page.Data).Error
	return page, err
}
