package service

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

func (s *WorkAgreementService) ReadInternshipLearning(ctx context.Context, token string, role enums.AccountRole, id uint64) (*entities.InternshipLearning, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return nil, err
	}
	return s.repository().ReadInternshipLearning(ctx, actor, id)
}

func (s *WorkAgreementService) SaveInternshipLearning(ctx context.Context, token string, id uint64, input entities.InternshipLearningInput) (*entities.InternshipLearning, error) {
	actor, err := s.actor(ctx, token, enums.RoleIndividualEmployer)
	if err != nil {
		return nil, err
	}
	if err := validateInternshipLearning(input); err != nil {
		return nil, err
	}
	content, removed, err := s.repository().SaveInternshipLearning(ctx, actor, id, input)
	if err == nil {
		cleanupEmployerUploads(ctx, s.storage, removed)
	}
	return content, err
}

func validateInternshipLearning(input entities.InternshipLearningInput) error {
	chapters := map[string]bool{}
	for _, chapter := range input.Chapters {
		if !internshipStageID.MatchString(chapter.ID) || chapters[chapter.ID] || strings.TrimSpace(chapter.Title) == "" {
			return domainerrors.ErrInvalidJobApplication
		}
		chapters[chapter.ID] = true
	}
	lessons := map[string]bool{}
	for _, lesson := range input.Lessons {
		if !internshipStageID.MatchString(lesson.ID) || lessons[lesson.ID] || strings.TrimSpace(lesson.Title) == "" ||
			(lesson.ChapterID != "" && !chapters[lesson.ChapterID]) || !validInternshipLinks(lesson.Links) {
			return domainerrors.ErrInvalidJobApplication
		}
		lessons[lesson.ID] = true
	}
	announcements := map[string]bool{}
	for _, entry := range input.Announcements {
		if !internshipStageID.MatchString(entry.ID) || announcements[entry.ID] ||
			strings.TrimSpace(entry.Title) == "" || strings.TrimSpace(entry.Body) == "" {
			return domainerrors.ErrInvalidJobApplication
		}
		announcements[entry.ID] = true
	}
	return nil
}

func (s *WorkAgreementService) UploadInternshipResource(ctx context.Context, token string, postingID uint64, lessonID, caption string, file ports.UploadFile) (*entities.InternshipResource, error) {
	actor, err := s.actor(ctx, token, enums.RoleIndividualEmployer)
	if err != nil {
		return nil, err
	}
	if !internshipStageID.MatchString(lessonID) || utf8.RuneCountInString(caption) > 5000 || len(file.Name) > 255 {
		return nil, domainerrors.ErrInvalidUpload
	}
	content, err := s.repository().ReadInternshipLearning(ctx, actor, postingID)
	if err != nil {
		return nil, err
	}
	found := false
	for _, lesson := range content.Lessons {
		if lesson.ID == lessonID {
			found = true
			break
		}
	}
	if !found {
		return nil, domainerrors.ErrAgreementNotFound
	}
	validated, kind, err := s.attachments.InternshipResource(ctx, file)
	if err != nil {
		return nil, err
	}
	files, keys, err := uploadAttachments(ctx, s.storage, "internships/", []*ports.ValidatedFile{validated})
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
		return nil, err
	}
	stored := files[0]
	resource, err := s.repository().SaveInternshipResource(ctx, actor, postingID, lessonID, entities.InternshipResource{
		Name: stored.Name, ContentType: stored.ContentType, Size: stored.Size, Kind: kind, Caption: strings.TrimSpace(caption),
	}, stored.Key)
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
	}
	return resource, err
}

func (s *WorkAgreementService) InternshipResourceURL(ctx context.Context, token string, role enums.AccountRole, id, resourceID uint64) (string, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return "", err
	}
	key, err := s.repository().FindInternshipResource(ctx, actor, id, resourceID)
	if err != nil {
		return "", err
	}
	return employerDocumentURL(ctx, s.storage, &valueobjects.StoredObject{Key: key})
}

func (s *WorkAgreementService) DeleteInternshipResource(ctx context.Context, token string, id, resourceID uint64) error {
	actor, err := s.actor(ctx, token, enums.RoleIndividualEmployer)
	if err != nil {
		return err
	}
	key, err := s.repository().DeleteInternshipResource(ctx, actor, id, resourceID)
	if err == nil {
		cleanupEmployerUploads(ctx, s.storage, []string{key})
	}
	return err
}

func (s *WorkAgreementService) ReadInternshipLesson(ctx context.Context, token string, id uint64, lessonID string) (*entities.InternshipLesson, error) {
	actor, err := s.actor(ctx, token, enums.RoleJobSeeker)
	if err != nil {
		return nil, err
	}
	return s.repository().ReadInternshipLesson(ctx, actor, id, lessonID)
}

func validInternshipLinks(links []string) bool {
	for _, raw := range links {
		link, err := url.ParseRequestURI(raw)
		if err != nil || link.Hostname() == "" || (link.Scheme != "https" && link.Scheme != "http") {
			return false
		}
	}
	return true
}
