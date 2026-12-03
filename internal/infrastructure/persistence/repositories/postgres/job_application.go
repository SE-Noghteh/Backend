package postgres

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type JobApplicationRepository struct {
	db *gorm.DB
}

func NewJobApplicationRepository(db *gorm.DB) *JobApplicationRepository {
	return &JobApplicationRepository{db: db}
}

func (r *JobApplicationRepository) Submit(ctx context.Context, seekerID, postingID uint64, message string) (*entities.JobApplication, error) {
	application := entities.JobApplication{
		JobPostingID: postingID, JobSeekerID: seekerID, Message: message, Status: entities.JobApplicationPending,
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var posting struct {
			ID                    uint64
			AcceptingApplications bool
		}
		err := tx.Model(&models.JobPostingModel{}).
			Select("id, COALESCE(status = 'published' AND "+openOpportunityDeadline+", false) AS accepting_applications").
			Where("id = ? AND status IN ('published', 'closed') AND details->>'opportunity_type' IN ('work', 'internship')", postingID).
			Clauses(clause.Locking{Strength: "SHARE"}).Take(&posting).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domainerrors.ErrJobPostingNotFound
		}
		if err != nil {
			return err
		}
		if !posting.AcceptingApplications {
			return domainerrors.ErrJobApplicationsClosed
		}

		result := tx.Table("job_applications").Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "job_posting_id"}, {Name: "job_seeker_id"}}, DoNothing: true,
		}).Create(&application)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domainerrors.ErrJobApplicationAlreadyExists
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &application, nil
}

func ownedApplications(db *gorm.DB, employerID uint64) *gorm.DB {
	return db.Table("job_applications").
		Joins("JOIN job_postings ON job_postings.id = job_applications.job_posting_id").
		Where("job_postings.employer_id = ?", employerID)
}

func (r *JobApplicationRepository) ListOwned(ctx context.Context, employerID uint64, filters entities.JobApplicationFilters) (*entities.JobApplicationPage, error) {
	query := ownedApplications(r.db.WithContext(ctx), employerID)
	if filters.JobPostingID != 0 {
		query = query.Where("job_applications.job_posting_id = ?", filters.JobPostingID)
	}
	if filters.Status != "" {
		query = query.Where("job_applications.status = ?", filters.Status)
	}
	page := &entities.JobApplicationPage{Data: []entities.EmployerJobApplication{}, Limit: filters.Limit, Offset: filters.Offset}
	if err := query.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
		return nil, err
	}
	err := query.Joins("JOIN job_seekers ON job_seekers.id = job_applications.job_seeker_id").Joins("LEFT JOIN work_agreements ON work_agreements.job_application_id = job_applications.id").
		Select("job_applications.*, job_postings.title AS job_posting_title, job_seekers.first_name, job_seekers.last_name, work_agreements.id AS contract_id, " + agreementStatusSQL + " AS contract_status").
		Order("job_applications.created_at DESC, job_applications.id DESC").
		Limit(filters.Limit).Offset(filters.Offset).Find(&page.Data).Error
	if err != nil {
		return nil, err
	}
	return page, nil
}

func (r *JobApplicationRepository) Decide(ctx context.Context, employerID, applicationID uint64, status entities.JobApplicationStatus) (*entities.JobApplication, error) {
	var application entities.JobApplication
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := ownedApplications(tx, employerID).Select("job_applications.*").
			Where("job_applications.id = ?", applicationID).Take(&application).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domainerrors.ErrJobApplicationNotFound
		}
		if err != nil {
			return err
		}
		var posting models.JobPostingModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&posting, application.JobPostingID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domainerrors.ErrJobApplicationNotFound
			}
			return err
		}
		// Match agreement mutations by locking the posting before the application.
		err = ownedApplications(tx, employerID).Select("job_applications.*").
			Where("job_applications.id = ?", applicationID).
			Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "job_applications"}}).
			Take(&application).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domainerrors.ErrJobApplicationNotFound
		}
		if err != nil {
			return err
		}
		if status == entities.JobApplicationNegotiating {
			agreement, err := agreementForApplication(tx, posting, application)
			if err != nil {
				return err
			}
			if agreement != nil {
				application.ContractID, application.ContractStatus = agreement.ID, agreement.At(tx.NowFunc()).Status
			}
		}
		if application.Status == status || (status == entities.JobApplicationNegotiating && application.Status == entities.JobApplicationSelected) {
			return nil
		}
		if application.Status != entities.JobApplicationPending {
			// Old work approvals have no agreement. The owner can clear them explicitly.
			var legacy bool
			if status == entities.JobApplicationRejected && application.Status == entities.JobApplicationNegotiating {
				if err := tx.Raw(`SELECT details->>'opportunity_type' = 'work' AND NOT EXISTS
					(SELECT 1 FROM work_agreements WHERE job_application_id = ?) FROM job_postings WHERE id = ?`, application.ID, posting.ID).
					Scan(&legacy).Error; err != nil {
					return err
				}
			}
			if !legacy {
				return domainerrors.ErrJobApplicationDecided
			}
		}
		return tx.Table("job_applications").Model(&application).Update("status", status).Error
	})
	if err != nil {
		return nil, err
	}
	return &application, nil
}
