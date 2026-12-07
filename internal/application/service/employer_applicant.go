package service

import (
	"context"
	"math"
	"time"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/valueobjects"
)

func (s *EmployerJobPostingService) GetEmployerApplication(ctx context.Context, token string, applicationID uint64) (*entities.EmployerApplicantApplication, error) {
	employerID, _, err := s.authenticatedEmployer(ctx, token)
	if err != nil {
		return nil, err
	}
	factory := s.uow.Factory()
	applicant, err := factory.JobApplicationRepository().GetOwned(ctx, employerID, applicationID)
	if err != nil {
		return nil, err
	}
	seeker, err := factory.JobSeekerRepository().FindByID(ctx, applicant.JobSeekerID)
	if err != nil {
		return nil, err
	}
	if seeker == nil {
		return nil, domainerrors.ErrJobApplicationNotFound
	}
	now := time.Now()
	age, err := seeker.AgeAt(now)
	if err != nil {
		return nil, err
	}
	approval, err := seeker.ApprovalAt(now)
	if err != nil {
		return nil, err
	}

	repo := factory.SkillPassportRepository()
	collaborations, err := repo.Collaborations(ctx, seeker.ID, 1, 0)
	if err != nil {
		return nil, err
	}
	records, total, err := repo.ListRelatedPortfolio(ctx, seeker.ID, applicant.PostingSkills, 3)
	if err != nil {
		return nil, err
	}
	passport := NewSkillPassportService(repo, s.storage, s.media)
	items, err := passport.renderPortfolio(ctx, seeker.ID, records)
	if err != nil {
		return nil, err
	}
	return &entities.EmployerApplicantApplication{
		EmployerJobApplication: applicant.EmployerJobApplication, Age: age,
		Verified:                approval.SignupStatus == valueobjects.JobSeekerApproved,
		CompletedCollaborations: collaborations.Total, MatchedSkills: append([]string{}, applicant.MatchedSkills...),
		RelatedPortfolio: entities.PortfolioPreview{Items: items, Total: total},
	}, nil
}

func (s *EmployerJobPostingService) GetEmployerApplicantResume(ctx context.Context, token string, applicationID uint64) (*entities.EmployerApplicantResume, error) {
	seekerID, err := s.employerApplicantID(ctx, token, applicationID)
	if err != nil {
		return nil, err
	}
	factory := s.uow.Factory()
	seeker, err := factory.JobSeekerRepository().FindByID(ctx, seekerID)
	if err != nil {
		return nil, err
	}
	if seeker == nil {
		return nil, domainerrors.ErrJobApplicationNotFound
	}
	repo := factory.SkillPassportRepository()
	about, err := repo.AboutMe(ctx, seekerID)
	if err != nil {
		return nil, err
	}
	passport := NewSkillPassportService(repo, s.storage, s.media)
	skills, err := passport.Skills(ctx, seekerID)
	if err != nil {
		return nil, err
	}
	history, err := repo.Collaborations(ctx, seekerID, -1, 0)
	if err != nil {
		return nil, err
	}
	resume := &entities.EmployerApplicantResume{
		AboutMe: about, Skills: skills, ProfileSkills: seeker.ProfileSkills(), CompletedCollaborations: history.Total,
		RecentCollaborations: history.Items[:min(3, len(history.Items))],
	}
	var ratings, ratingSum, deliveries, onTime int
	for _, item := range history.Items {
		if item.Rating != nil {
			ratings++
			ratingSum += *item.Rating
		}
		if item.DeliveryDelayDays != nil {
			deliveries++
			if *item.DeliveryDelayDays <= 0 {
				onTime++
			}
		}
	}
	if ratings > 0 {
		average := math.Round(float64(ratingSum)*100/float64(ratings)) / 100
		resume.AverageRating = &average
	}
	if deliveries > 0 {
		percent := int(math.Round(float64(onTime) * 100 / float64(deliveries)))
		resume.OnTimeDeliveryPercent = &percent
	}
	return resume, nil
}

func (s *EmployerJobPostingService) GetEmployerApplicantPortfolio(ctx context.Context, token string, applicationID uint64, limit, offset int) (*entities.PassportPortfolioList, error) {
	seekerID, err := s.employerApplicantID(ctx, token, applicationID)
	if err != nil {
		return nil, err
	}
	limit, err = jobApplicationPageLimit("", limit, offset)
	if err != nil {
		return nil, err
	}
	passport := NewSkillPassportService(s.uow.Factory().SkillPassportRepository(), s.storage, s.media)
	return passport.PortfolioItems(ctx, seekerID, limit, offset)
}

func (s *EmployerJobPostingService) employerApplicantID(ctx context.Context, token string, applicationID uint64) (uint64, error) {
	employerID, _, err := s.authenticatedEmployer(ctx, token)
	if err != nil {
		return 0, err
	}
	return s.uow.Factory().JobApplicationRepository().OwnedApplicantID(ctx, employerID, applicationID)
}
