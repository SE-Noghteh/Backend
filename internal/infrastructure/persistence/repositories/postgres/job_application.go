package postgres

import (
	"context"
	"encoding/json"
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
			Details               json.RawMessage
		}
		err := tx.Model(&models.JobPostingModel{}).
			Select("id, details, COALESCE(status = 'published' AND "+openOpportunityDeadline+", false) AS accepting_applications").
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

		var details entities.JobPostingDetails
		if err := json.Unmarshal(posting.Details, &details); err != nil {
			return err
		}
		if details.OpportunityType == entities.InternshipPosting && details.Internship != nil {
			occupied, err := countInternshipSeats(tx, postingID)
			if err != nil {
				return err
			}
			if occupied >= details.Internship.SeatLimit() {
				return domainerrors.ErrJobApplicationsClosed
			}
		}
		seeker, err := NewJobSeekerRepository(tx).FindByID(ctx, seekerID)
		if err != nil {
			return err
		}
		if seeker == nil {
			return domainerrors.ErrUnauthenticated
		}
		age, err := seeker.AgeAt(tx.NowFunc())
		if err != nil {
			return err
		}
		if age < details.MinimumAge || (details.MaximumAge > 0 && age > details.MaximumAge) ||
			(age < 18 && (!details.AcceptUnder18 || !details.RequiresParentApproval)) {
			return domainerrors.ErrJobApplicationAgeIneligible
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

func jobSeekerApplications(db *gorm.DB, seekerID uint64) *gorm.DB {
	return db.Table("job_applications").
		Where("job_applications.job_seeker_id = ?", seekerID)
}

func withJobSeekerApplicationDetails(query *gorm.DB) *gorm.DB {
	return query.Joins("JOIN job_postings ON job_postings.id = job_applications.job_posting_id").
		Joins("LEFT JOIN work_agreements ON work_agreements.job_application_id = job_applications.id").
		Select("job_applications.*, job_postings.title AS job_posting_title, work_agreements.id AS contract_id, " +
			agreementStatusSQL + " AS contract_status")
}

func (r *JobApplicationRepository) ListByJobSeeker(ctx context.Context, seekerID uint64, filters entities.JobSeekerJobApplicationFilters) (*entities.JobSeekerJobApplicationPage, error) {
	query := jobSeekerApplications(r.db.WithContext(ctx), seekerID)
	if filters.JobPostingID != 0 {
		query = query.Where("job_applications.job_posting_id = ?", filters.JobPostingID)
	}
	if filters.Status != "" {
		query = query.Where("job_applications.status = ?", filters.Status)
	}
	page := &entities.JobSeekerJobApplicationPage{
		Data: []entities.JobSeekerJobApplication{}, Limit: filters.Limit, Offset: filters.Offset,
	}
	if err := query.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
		return nil, err
	}
	err := withJobSeekerApplicationDetails(query).
		Order("job_applications.created_at DESC, job_applications.id DESC").
		Limit(filters.Limit).Offset(filters.Offset).Find(&page.Data).Error
	if err != nil {
		return nil, err
	}
	return page, nil
}

func (r *JobApplicationRepository) GetByJobSeeker(ctx context.Context, seekerID, applicationID uint64) (*entities.JobSeekerJobApplication, error) {
	var application entities.JobSeekerJobApplication
	err := withJobSeekerApplicationDetails(jobSeekerApplications(r.db.WithContext(ctx), seekerID)).
		Where("job_applications.id = ?", applicationID).Take(&application).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainerrors.ErrJobApplicationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &application, nil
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
	query = withEmployerApplicantMatch(query).Select(employerApplicantColumns)
	if filters.Sort == "best_match" {
		query = query.Order("applicant_match.match_percent DESC NULLS LAST").
			Order("applicant_match.related_rating DESC NULLS LAST")
	}
	err := query.Order("job_applications.created_at DESC, job_applications.id DESC").
		Limit(filters.Limit).Offset(filters.Offset).Find(&page.Data).Error
	if err != nil {
		return nil, err
	}
	return page, nil
}

const employerApplicantColumns = "job_applications.*, job_postings.title AS job_posting_title, job_seekers.first_name, job_seekers.last_name, work_agreements.id AS contract_id, " +
	agreementStatusSQL + " AS contract_status, applicant_match.match_percent"

func withEmployerApplicantMatch(query *gorm.DB) *gorm.DB {
	return query.Joins("JOIN job_seekers ON job_seekers.id = job_applications.job_seeker_id").
		Joins("LEFT JOIN work_agreements ON work_agreements.job_application_id = job_applications.id").
		Joins(applicantMatchJoin(), entities.AgreementCompleted)
}

func (r *JobApplicationRepository) GetOwned(ctx context.Context, employerID, applicationID uint64) (*entities.OwnedApplicant, error) {
	var applicant entities.OwnedApplicant
	err := withEmployerApplicantMatch(ownedApplications(r.db.WithContext(ctx), employerID)).
		Select(employerApplicantColumns+", job_postings.details->'skills' AS posting_skills, applicant_match.matched_skills").
		Where("job_applications.id = ?", applicationID).Take(&applicant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainerrors.ErrJobApplicationNotFound
	}
	return &applicant, err
}

func (r *JobApplicationRepository) OwnedApplicantID(ctx context.Context, employerID, applicationID uint64) (uint64, error) {
	var applicant struct{ JobSeekerID uint64 }
	err := ownedApplications(r.db.WithContext(ctx), employerID).Select("job_applications.job_seeker_id").
		Where("job_applications.id = ?", applicationID).Take(&applicant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = domainerrors.ErrJobApplicationNotFound
	}
	return applicant.JobSeekerID, err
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
