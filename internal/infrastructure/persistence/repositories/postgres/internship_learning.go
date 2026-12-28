package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func lockInternshipPosting(db *gorm.DB, actor entities.AgreementActor, postingID uint64) error {
	if !employerActor(actor) {
		return domainerrors.ErrAgreementNotFound
	}
	return db.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
		Where("employer_id = ? AND details->>'opportunity_type' = 'internship'", actor.ID).
		Take(&models.JobPostingModel{}, postingID).Error
}

func loadInternshipLearning(db *gorm.DB, postingID uint64) (*models.InternshipLearningRow, error) {
	var row models.InternshipLearningRow
	err := db.Take(&row, "posting_id = ?", postingID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &models.InternshipLearningRow{PostingID: postingID, State: entities.InternshipLearning{
			PostingID: postingID, Chapters: []entities.InternshipChapter{}, Lessons: []entities.InternshipLesson{},
			Announcements: []entities.InternshipAnnouncement{},
		}, StorageKeys: map[uint64]string{}}, nil
	}
	if err != nil {
		return nil, err
	}
	if row.StorageKeys == nil {
		row.StorageKeys = map[uint64]string{}
	}
	return &row, nil
}

func internshipLearningAccess(tx *gorm.DB, actor entities.AgreementActor, id uint64) (uint64, *models.AgreementWorkflowRow, error) {
	if employerActor(actor) {
		err := tx.Select("id").Where("employer_id = ? AND details->>'opportunity_type' = 'internship'", actor.ID).
			Take(&models.JobPostingModel{}, id).Error
		return id, nil, err
	}
	if actor.Role != enums.RoleJobSeeker {
		return 0, nil, domainerrors.ErrAgreementNotFound
	}
	var row models.WorkAgreementRow
	if err := scopedAgreements(tx, actor).Where("opportunity_type = 'internship'").Take(&row, id).Error; err != nil {
		return 0, nil, err
	}
	if !agreementInWork(&row, tx.NowFunc()) && row.Status != entities.AgreementCompleted {
		return 0, nil, domainerrors.ErrAgreementConflict
	}
	flow, err := loadWorkflow(tx, &row)
	if err != nil {
		return 0, nil, err
	}
	if !internshipEnrolled(&row, &flow.State) {
		return 0, nil, domainerrors.ErrAgreementConflict
	}
	return row.JobPostingID, flow, nil
}

func (r *WorkAgreementRepository) ReadInternshipLearning(ctx context.Context, actor entities.AgreementActor, id uint64) (*entities.InternshipLearning, error) {
	db := r.db.WithContext(ctx)
	postingID, flow, err := internshipLearningAccess(db, actor, id)
	if err != nil {
		return nil, mapAgreementError(err)
	}
	row, err := loadInternshipLearning(db, postingID)
	if err != nil {
		return nil, err
	}
	if flow != nil {
		for index := range row.State.Lessons {
			lesson := &row.State.Lessons[index]
			if readAt, ok := flow.State.InternshipLessonsRead[lesson.ID]; ok {
				lesson.ReadAt = &readAt
			}
		}
	}
	return &row.State, nil
}

func (r *WorkAgreementRepository) SaveInternshipLearning(ctx context.Context, actor entities.AgreementActor, id uint64, input entities.InternshipLearningInput) (*entities.InternshipLearning, []string, error) {
	var state *entities.InternshipLearning
	var removed []string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockInternshipPosting(tx, actor, id); err != nil {
			return err
		}
		row, err := loadInternshipLearning(tx, id)
		if err != nil {
			return err
		}
		if row.State.Revision != input.Revision {
			return domainerrors.ErrAgreementConflict
		}
		row.State.Chapters = append([]entities.InternshipChapter{}, input.Chapters...)
		previous := make(map[string]entities.InternshipLesson, len(row.State.Lessons))
		for _, lesson := range row.State.Lessons {
			previous[lesson.ID] = lesson
		}
		row.State.Lessons = make([]entities.InternshipLesson, 0, len(input.Lessons))
		for _, lesson := range input.Lessons {
			if row.RetiredLessons[lesson.ID] {
				return domainerrors.ErrAgreementConflict
			}
			resources := append([]entities.InternshipResource{}, previous[lesson.ID].Resources...)
			row.State.Lessons = append(row.State.Lessons, entities.InternshipLesson{InternshipLessonInput: lesson, Resources: resources})
			delete(previous, lesson.ID)
		}
		if len(previous) > 0 && row.RetiredLessons == nil {
			row.RetiredLessons = map[string]bool{}
		}
		for _, lesson := range previous {
			row.RetiredLessons[lesson.ID] = true
			for _, resource := range lesson.Resources {
				removed = append(removed, row.StorageKeys[resource.ID])
				delete(row.StorageKeys, resource.ID)
			}
		}
		announcements := make(map[string]entities.InternshipAnnouncement, len(row.State.Announcements))
		for _, item := range row.State.Announcements {
			announcements[item.ID] = item
		}
		now := tx.NowFunc()
		row.State.Announcements = make([]entities.InternshipAnnouncement, 0, len(input.Announcements))
		for _, entry := range input.Announcements {
			item, found := announcements[entry.ID]
			if !found {
				item.AuthorID, item.CreatedAt = actor.ID, now
			}
			if !found || item.InternshipAnnouncementInput != entry {
				item.InternshipAnnouncementInput, item.UpdatedAt = entry, now
			}
			row.State.Announcements = append(row.State.Announcements, item)
		}
		row.State.Revision++
		state = &row.State
		return tx.Save(row).Error
	})
	return state, removed, mapAgreementError(err)
}

func (r *WorkAgreementRepository) SaveInternshipResource(ctx context.Context, actor entities.AgreementActor, postingID uint64, lessonID string, asset entities.InternshipResource, key string) (*entities.InternshipResource, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockInternshipPosting(tx, actor, postingID); err != nil {
			return err
		}
		row, err := loadInternshipLearning(tx, postingID)
		if err != nil {
			return err
		}
		for index := range row.State.Lessons {
			if lesson := &row.State.Lessons[index]; lesson.ID == lessonID {
				if len(lesson.Resources) >= 50 {
					return domainerrors.ErrInvalidUpload
				}
				row.NextResourceID++
				asset.ID = row.NextResourceID
				lesson.Resources = append(lesson.Resources, asset)
				row.StorageKeys[asset.ID] = key
				row.State.Revision++
				return tx.Save(row).Error
			}
		}
		return domainerrors.ErrAgreementNotFound
	})
	return &asset, mapAgreementError(err)
}

func (r *WorkAgreementRepository) FindInternshipResource(ctx context.Context, actor entities.AgreementActor, id, resourceID uint64) (string, error) {
	db := r.db.WithContext(ctx)
	postingID, _, err := internshipLearningAccess(db, actor, id)
	if err != nil {
		return "", mapAgreementError(err)
	}
	row, err := loadInternshipLearning(db, postingID)
	if err != nil {
		return "", err
	}
	key := row.StorageKeys[resourceID]
	if key == "" {
		return "", domainerrors.ErrAgreementNotFound
	}
	return key, nil
}

func (r *WorkAgreementRepository) DeleteInternshipResource(ctx context.Context, actor entities.AgreementActor, postingID, resourceID uint64) (string, error) {
	var key string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockInternshipPosting(tx, actor, postingID); err != nil {
			return err
		}
		row, err := loadInternshipLearning(tx, postingID)
		if err != nil {
			return err
		}
		key = row.StorageKeys[resourceID]
		if key == "" {
			return domainerrors.ErrAgreementNotFound
		}
		for index := range row.State.Lessons {
			lesson := &row.State.Lessons[index]
			lesson.Resources = slices.DeleteFunc(lesson.Resources, func(asset entities.InternshipResource) bool { return asset.ID == resourceID })
		}
		delete(row.StorageKeys, resourceID)
		row.State.Revision++
		return tx.Save(row).Error
	})
	return key, mapAgreementError(err)
}

func (r *WorkAgreementRepository) ReadInternshipLesson(ctx context.Context, actor entities.AgreementActor, contractID uint64, lessonID string) (*entities.InternshipLesson, error) {
	var result *entities.InternshipLesson
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if actor.Role != enums.RoleJobSeeker {
			return domainerrors.ErrAgreementNotFound
		}
		if err := scopedAgreements(tx, actor).Select("id").Take(&models.WorkAgreementRow{}, contractID).Error; err != nil {
			return err
		}
		if _, err := lockAgreement(tx, contractID); err != nil {
			return err
		}
		postingID, flow, err := internshipLearningAccess(tx, actor, contractID)
		if err != nil {
			return err
		}
		content, err := loadInternshipLearning(tx, postingID)
		if err != nil {
			return err
		}
		for _, lesson := range content.State.Lessons {
			if lesson.ID != lessonID {
				continue
			}
			if flow.State.InternshipLessonsRead == nil {
				flow.State.InternshipLessonsRead = map[string]time.Time{}
			}
			readAt, exists := flow.State.InternshipLessonsRead[lessonID]
			if !exists {
				readAt = tx.NowFunc()
				flow.State.InternshipLessonsRead[lessonID] = readAt
				if err := tx.Save(flow).Error; err != nil {
					return err
				}
			}
			lesson.ReadAt, result = &readAt, &lesson
			return nil
		}
		return domainerrors.ErrAgreementNotFound
	})
	return result, mapAgreementError(err)
}
