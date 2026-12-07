package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SkillPassportService struct {
	repo      ports.SkillPassportRepository
	storage   ports.Storage
	validator ports.JobPostingAttachmentValidator
}

func NewSkillPassportService(repo ports.SkillPassportRepository, storage ports.Storage, validator ports.JobPostingAttachmentValidator) *SkillPassportService {
	return &SkillPassportService{repo: repo, storage: storage, validator: validator}
}

func (s *SkillPassportService) AboutMe(ctx context.Context, seeker uint64) (string, error) {
	return s.repo.AboutMe(ctx, seeker)
}

func (s *SkillPassportService) Collaborations(ctx context.Context, seeker uint64, limit, offset int) (*entities.PassportCollaborationPage, error) {
	return s.repo.Collaborations(ctx, seeker, limit, offset)
}

func (s *SkillPassportService) EmployerReviews(ctx context.Context, seeker uint64, limit, offset int) (*entities.PassportEmployerReviewPage, error) {
	return s.repo.EmployerReviews(ctx, seeker, limit, offset)
}

func (s *SkillPassportService) Projects(ctx context.Context, seeker uint64, limit, offset int) ([]entities.PassportProject, error) {
	return s.repo.Projects(ctx, seeker, limit, offset)
}

func (s *SkillPassportService) ProjectPreview(ctx context.Context, seeker, contract uint64) (*entities.PassportProjectDetail, error) {
	project, err := s.repo.Project(ctx, seeker, contract)
	if err != nil {
		return nil, err
	}
	detail := &entities.PassportProjectDetail{
		PassportProject: project.PassportProject,
		Skills:          append([]string{}, project.Skills...),
		Links:           append([]string{}, project.Links...),
	}
	detail.Files, err = s.portfolioFiles(ctx, project.Attachments, project.FileURLs)
	return detail, err
}

func (s *SkillPassportService) SetAboutMe(ctx context.Context, seeker uint64, about string) error {
	about = strings.TrimSpace(about)
	if utf8.RuneCountInString(about) > 5000 {
		return domainerrors.ErrInvalidPassport
	}
	return s.repo.UpdateAboutMe(ctx, seeker, about)
}

func (s *SkillPassportService) SavePersonal(ctx context.Context, seeker, id uint64, title, description string, skills []string, file *ports.UploadFile) (*entities.PassportPortfolioItem, error) {
	title, description = strings.TrimSpace(title), strings.TrimSpace(description)
	if title == "" || utf8.RuneCountInString(title) > 255 || utf8.RuneCountInString(description) > 5000 || len(skills) > 30 {
		return nil, domainerrors.ErrInvalidPassport
	}
	names := make([]string, 0, len(skills))
	seen := make(map[string]bool, len(skills))
	for _, skill := range skills {
		name := strings.TrimSpace(skill)
		key := entities.NormalizeOpportunityText(name)
		if key == "" || seen[key] || utf8.RuneCountInString(name) > 100 {
			return nil, domainerrors.ErrInvalidPassport
		}
		seen[key] = true
		names = append(names, name)
	}
	if id != 0 {
		record, err := s.repo.Portfolio(ctx, seeker, id)
		if err != nil {
			return nil, err
		}
		if record.ContractID != nil {
			return nil, domainerrors.ErrInvalidPassport
		}
	} else if file == nil {
		return nil, domainerrors.ErrInvalidUpload
	}

	record := entities.PassportPortfolioRecord{ID: id, JobSeekerID: seeker, Title: title, Description: description, Skills: names}
	var keys []string
	if file != nil {
		validated, err := validateAttachments(s.validator, []ports.UploadFile{*file})
		if err != nil {
			return nil, err
		}
		attachments, uploaded, err := uploadAttachments(ctx, s.storage, fmt.Sprintf("skill-passports/%d/", seeker), validated)
		keys = uploaded
		if err != nil {
			cleanupEmployerUploads(ctx, s.storage, keys)
			return nil, err
		}
		record.File = &attachments[0]
	}
	if id == 0 {
		item, err := s.createPortfolioItem(ctx, &record, nil)
		if err != nil && len(keys) > 0 {
			cleanupEmployerUploads(ctx, s.storage, keys)
		}
		return item, err
	}

	replaced, err := s.repo.UpdatePortfolio(ctx, record)
	if err != nil && len(keys) > 0 {
		cleanupEmployerUploads(ctx, s.storage, keys)
	}
	if err == nil && replaced != "" {
		cleanupEmployerUploads(ctx, s.storage, []string{replaced})
	}
	return nil, err
}

func (s *SkillPassportService) AddProject(ctx context.Context, seeker, contract uint64, description string) (*entities.PassportPortfolioItem, error) {
	description = strings.TrimSpace(description)
	if contract == 0 || utf8.RuneCountInString(description) > 5000 {
		return nil, domainerrors.ErrInvalidPassport
	}
	project, err := s.repo.Project(ctx, seeker, contract)
	if err != nil {
		return nil, err
	}
	record := entities.PassportPortfolioRecord{JobSeekerID: seeker, ContractID: &contract, Description: description}
	return s.createPortfolioItem(ctx, &record, project)
}

func (s *SkillPassportService) EditProject(ctx context.Context, seeker, id uint64, description string) error {
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > 5000 {
		return domainerrors.ErrInvalidPassport
	}
	record, err := s.repo.Portfolio(ctx, seeker, id)
	if err != nil {
		return err
	}
	if record.ContractID == nil {
		return domainerrors.ErrInvalidPassport
	}
	record.Description = description
	_, err = s.repo.UpdatePortfolio(ctx, *record)
	return err
}

func (s *SkillPassportService) RemovePortfolioItem(ctx context.Context, seeker, id uint64) error {
	key, err := s.repo.DeletePortfolio(ctx, seeker, id)
	if err == nil && key != "" {
		cleanupEmployerUploads(ctx, s.storage, []string{key})
	}
	return err
}

func (s *SkillPassportService) PortfolioItems(ctx context.Context, seeker uint64, limit, offset int) (*entities.PassportPortfolioList, error) {
	records, personal, projects, err := s.repo.ListPortfolio(ctx, seeker, limit, offset)
	if err != nil {
		return nil, err
	}
	items, err := s.renderPortfolio(ctx, seeker, records)
	if err != nil {
		return nil, err
	}
	return &entities.PassportPortfolioList{Items: items, PersonalCount: personal, ProjectCount: projects}, nil
}

func (s *SkillPassportService) renderPortfolio(ctx context.Context, seeker uint64, records []entities.PassportPortfolioRecord) ([]entities.PassportPortfolioItem, error) {
	items := make([]entities.PassportPortfolioItem, 0, len(records))
	for _, record := range records {
		var project *entities.PassportProjectSource
		if record.ContractID != nil {
			var err error
			project, err = s.repo.Project(ctx, seeker, *record.ContractID)
			if err != nil {
				return nil, err
			}
		}
		item, err := s.portfolioItem(ctx, record, project)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, nil
}

func (s *SkillPassportService) createPortfolioItem(ctx context.Context, record *entities.PassportPortfolioRecord, project *entities.PassportProjectSource) (*entities.PassportPortfolioItem, error) {
	item, err := s.portfolioItem(ctx, *record, project)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreatePortfolio(ctx, record); err != nil {
		return nil, err
	}
	item.ID, item.CreatedAt = record.ID, record.CreatedAt
	return item, nil
}

func (s *SkillPassportService) portfolioItem(ctx context.Context, record entities.PassportPortfolioRecord, project *entities.PassportProjectSource) (*entities.PassportPortfolioItem, error) {
	item := &entities.PassportPortfolioItem{
		ID: record.ID, Source: "personal", Title: record.Title, Description: record.Description,
		Skills: append([]string{}, record.Skills...), Links: []string{}, CreatedAt: record.CreatedAt,
	}
	var files []entities.JobPostingAttachment
	var fileURLs []string
	if record.File != nil {
		files = append(files, *record.File)
	}
	if project != nil {
		item.Source, item.Title, item.Project = "project", project.Title, &project.PassportProject
		item.Skills = append([]string{}, project.Skills...)
		item.Links = append(item.Links, project.Links...)
		files = project.Attachments
		fileURLs = project.FileURLs
	}
	var err error
	item.Files, err = s.portfolioFiles(ctx, files, fileURLs)
	return item, err
}

func (s *SkillPassportService) portfolioFiles(ctx context.Context, files []entities.JobPostingAttachment, fileURLs []string) ([]entities.PassportPortfolioFile, error) {
	result := make([]entities.PassportPortfolioFile, 0, len(files)+len(fileURLs))
	for _, url := range fileURLs {
		result = append(result, entities.PassportPortfolioFile{URL: url})
	}
	for _, file := range files {
		url, err := employerDocumentURL(ctx, s.storage, &valueobjects.StoredObject{Key: file.Key})
		if err != nil {
			return nil, err
		}
		result = append(result, entities.PassportPortfolioFile{Name: file.Name, ContentType: file.ContentType, Size: file.Size, URL: url})
	}
	return result, nil
}
