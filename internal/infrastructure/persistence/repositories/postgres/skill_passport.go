package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type SkillPassportRepository struct{ db *gorm.DB }

func NewSkillPassportRepository(db *gorm.DB) *SkillPassportRepository {
	return &SkillPassportRepository{db: db}
}

func (r *SkillPassportRepository) AboutMe(ctx context.Context, seeker uint64) (string, error) {
	var row models.JobSeekerModel
	err := r.db.WithContext(ctx).Select("about_me").Take(&row, seeker).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = domainerrors.ErrUnauthenticated
	}
	return row.AboutMe, err
}

func (r *SkillPassportRepository) UpdateAboutMe(ctx context.Context, seeker uint64, about string) error {
	result := r.db.WithContext(ctx).Model(&models.JobSeekerModel{}).Where("id = ?", seeker).Update("about_me", about)
	if result.Error == nil && result.RowsAffected == 0 {
		return domainerrors.ErrUnauthenticated
	}
	return result.Error
}

func (r *SkillPassportRepository) ActivityAgreements(ctx context.Context, seeker uint64, until time.Time) ([]entities.WorkAgreement, error) {
	var rows []models.WorkAgreementRow
	err := r.db.WithContext(ctx).Select("terms", "starts_at", "ends_at", "opportunity_type").
		Where("job_seeker_id = ? AND starts_at < ? AND status IN ?", seeker, until,
			[]entities.WorkAgreementStatus{entities.AgreementCompleted, entities.AgreementInProgress, entities.AgreementScheduled}).Find(&rows).Error
	agreements := make([]entities.WorkAgreement, 0, len(rows))
	for _, row := range rows {
		agreements = append(agreements, *row.Entity())
	}
	return agreements, err
}

func passportProjects(db *gorm.DB, seeker uint64) *gorm.DB {
	return db.Table("work_agreements AS a").
		Joins("LEFT JOIN agreement_workflows AS w ON w.contract_id = a.id").
		Joins("LEFT JOIN work_collaborations AS work ON work.contract_id = a.id").
		Where("a.job_seeker_id = ? AND a.status = ?", seeker, entities.AgreementCompleted)
}

const passportRatingsArray = `COALESCE(NULLIF(CASE WHEN a.versioned_work THEN work.state->'ratings' ELSE w.state->'ratings' END, 'null'::jsonb), '[]'::jsonb)`
const passportEmployerRating = `rating->>'role' IN ('individual_employer', 'legal_employer')`

const passportEmployerScore = `(SELECT (rating->>'score')::int FROM jsonb_array_elements(` + passportRatingsArray + `) AS rating
	WHERE ` + passportEmployerRating + ` LIMIT 1)`

const passportProjectColumns = `a.id AS contract_id, a.title, a.opportunity_type, ` + passportEmployerScore + ` AS rating`

func (r *SkillPassportRepository) SkillEvidence(ctx context.Context, seeker uint64) ([]entities.PassportSkillEvidence, error) {
	var evidence []entities.PassportSkillEvidence
	err := passportProjects(r.db.WithContext(ctx), seeker).
		Select(`a.terms->'skills' AS skills, ` + passportEmployerScore +
			` AS rating, to_char(a.starts_at AT TIME ZONE 'Asia/Tehran', 'YYYY-MM-DD') AS starts_on`).
		Order("a.starts_at DESC, a.id DESC").Scan(&evidence).Error
	return evidence, err
}

func (r *SkillPassportRepository) Projects(ctx context.Context, seeker uint64, limit, offset int) ([]entities.PassportProject, error) {
	projects := []entities.PassportProject{}
	err := passportProjects(r.db.WithContext(ctx), seeker).Select(passportProjectColumns).
		Order("a.id DESC").Limit(limit).Offset(offset).Scan(&projects).Error
	return projects, err
}

type passportProjectRow struct {
	entities.PassportProject
	Terms     json.RawMessage
	WorkFiles map[string][]entities.JobPostingAttachment `gorm:"serializer:json"`
	WorkState entities.WorkCollaboration                 `gorm:"serializer:json"`
	State     entities.AgreementWorkflow                 `gorm:"serializer:json"`
	Files     map[uint64][]entities.JobPostingAttachment `gorm:"serializer:json"`
}

func (r *SkillPassportRepository) Project(ctx context.Context, seeker, contract uint64) (*entities.PassportProjectSource, error) {
	var row passportProjectRow
	result := passportProjects(r.db.WithContext(ctx), seeker).Select(passportProjectColumns+", a.terms, w.state, w.files, work.state AS work_state, work.files AS work_files").
		Where("a.id = ?", contract).Scan(&row)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, domainerrors.ErrAgreementNotFound
	}
	var terms entities.JobPostingDetails
	if err := json.Unmarshal(row.Terms, &terms); err != nil {
		return nil, err
	}
	project := &entities.PassportProjectSource{PassportProject: row.PassportProject, Skills: terms.Skills}
	if len(row.WorkState.Deliveries) > 0 {
		final := row.WorkState.Deliveries[len(row.WorkState.Deliveries)-1]
		if final.ApprovedAt != nil {
			project.Attachments = row.WorkFiles[workSubmissionKey(final.Version, len(final.Submissions))]
		}
		return project, nil
	}
	// Prefer the approved delivery. A dispute can also complete an agreement using its latest delivery.
	deliveries := row.State.Deliveries
	if len(deliveries) > 0 {
		final := deliveries[len(deliveries)-1]
		for i := len(deliveries) - 1; i >= 0; i-- {
			if deliveries[i].Decision == "approve" {
				final = deliveries[i]
				break
			}
		}
		project.Attachments = row.Files[final.ID]
		project.FileURLs = final.Files
		project.Links = final.Links
	}
	return project, nil
}

func (r *SkillPassportRepository) CreatePortfolio(ctx context.Context, record *entities.PassportPortfolioRecord) error {
	row := models.SkillPassportPortfolioRow{
		JobSeekerID: record.JobSeekerID, ContractID: record.ContractID, Title: record.Title,
		Description: record.Description, Skills: record.Skills, File: record.File,
	}
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "job_seeker_id"}, {Name: "contract_id"}}, DoNothing: true}).Create(&row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return domainerrors.ErrPortfolioProjectExists
	}
	*record = row.Record()
	return nil
}

func (r *SkillPassportRepository) ListPortfolio(ctx context.Context, seeker uint64, limit, offset int) ([]entities.PassportPortfolioRecord, int64, int64, error) {
	var rows []models.SkillPassportPortfolioRow
	var counts struct {
		Personal int64
		Projects int64
	}
	db := r.db.WithContext(ctx)
	err := db.Transaction(func(tx *gorm.DB) error {
		query := tx.Model(&models.SkillPassportPortfolioRow{}).Where("job_seeker_id = ?", seeker)
		if err := query.Session(&gorm.Session{}).Select("COUNT(*) FILTER (WHERE contract_id IS NULL) AS personal, COUNT(contract_id) AS projects").Scan(&counts).Error; err != nil {
			return err
		}
		return query.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	records := make([]entities.PassportPortfolioRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, row.Record())
	}
	return records, counts.Personal, counts.Projects, err
}

func passportPortfolio(db *gorm.DB, seeker, id uint64) *gorm.DB {
	return db.Where("job_seeker_id = ? AND id = ?", seeker, id)
}

func (r *SkillPassportRepository) Portfolio(ctx context.Context, seeker, id uint64) (*entities.PassportPortfolioRecord, error) {
	var row models.SkillPassportPortfolioRow
	if err := passportPortfolio(r.db.WithContext(ctx), seeker, id).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainerrors.ErrPortfolioNotFound
		}
		return nil, err
	}
	record := row.Record()
	return &record, nil
}

func (r *SkillPassportRepository) UpdatePortfolio(ctx context.Context, record entities.PassportPortfolioRecord) (string, error) {
	var replaced string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row models.SkillPassportPortfolioRow
		query := passportPortfolio(tx, record.JobSeekerID, record.ID)
		if err := query.Session(&gorm.Session{}).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domainerrors.ErrPortfolioNotFound
			}
			return err
		}
		fields := []string{"Description"}
		row.Description = record.Description
		if row.ContractID == nil {
			fields = append(fields, "Title", "Skills")
			row.Title, row.Skills = record.Title, record.Skills
		}
		if record.File != nil {
			if row.File != nil {
				replaced = row.File.Key
			}
			row.File = record.File
			fields = append(fields, "File")
		}
		return tx.Model(&row).Select(fields).Updates(&row).Error
	})
	return replaced, err
}

func (r *SkillPassportRepository) DeletePortfolio(ctx context.Context, seeker, id uint64) (string, error) {
	var row models.SkillPassportPortfolioRow
	result := passportPortfolio(r.db.WithContext(ctx), seeker, id).Clauses(clause.Returning{}).Delete(&row)
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected == 0 {
		return "", domainerrors.ErrPortfolioNotFound
	}
	if row.File != nil {
		return row.File.Key, nil
	}
	return "", nil
}

func (r *SkillPassportRepository) ListRelatedPortfolio(ctx context.Context, seeker uint64, postingSkills []string, limit int) ([]entities.PassportPortfolioRecord, int64, error) {
	names := make([]string, 0, len(postingSkills))
	for _, skill := range postingSkills {
		if name := entities.NormalizeOpportunityText(skill); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, 0, nil
	}
	var rows []models.SkillPassportPortfolioRow
	var total int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Model(&models.SkillPassportPortfolioRow{}).Table("skill_passport_portfolio_items AS portfolio").
			Joins("LEFT JOIN work_agreements AS project ON project.id = portfolio.contract_id AND project.job_seeker_id = portfolio.job_seeker_id AND project.status = ?", entities.AgreementCompleted).
			Where("portfolio.job_seeker_id = ?", seeker).
			Where(`EXISTS (
				SELECT 1
				FROM jsonb_array_elements_text(CASE
					WHEN portfolio.contract_id IS NULL AND jsonb_typeof(portfolio.skills) = 'array' THEN portfolio.skills
					WHEN jsonb_typeof(project.terms->'skills') = 'array' THEN project.terms->'skills'
					ELSE '[]'::jsonb END) AS portfolio_skill(name)
				WHERE `+normalizedOpportunityColumn("portfolio_skill.name")+` IN ?
			)`, names)
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		return query.Select("portfolio.*").Order("portfolio.id DESC").Limit(limit).Find(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	records := make([]entities.PassportPortfolioRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, row.Record())
	}
	return records, total, err
}
