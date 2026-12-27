package postgres

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func issueInternshipCertificate(tx *gorm.DB, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, now time.Time) error {
	version := internshipAgreementVersion(flow)
	if version == nil || version.SignedAt == nil || !version.Internship.Internship.IssuesCertificate || row.EndsAt == nil ||
		currentInternshipStage(flow, version.Internship.Internship) != nil {
		return nil
	}
	var intern models.JobSeekerModel
	if err := tx.Select("first_name", "last_name").Take(&intern, row.JobSeekerID).Error; err != nil {
		return err
	}
	terms := version.Internship.Internship
	certificate := models.InternshipCertificateRow{InternshipCertificate: entities.InternshipCertificate{
		Code: rand.Text(), ContractID: row.ID, CourseTitle: version.Title, InternName: strings.TrimSpace(intern.FirstName + " " + intern.LastName),
		StartsAt: row.StartsAt, EndsAt: *row.EndsAt, DurationMonths: terms.DurationMonths, IssuedAt: now,
	}}
	if terms.Onsite != nil {
		certificate.SupervisorName = terms.Onsite.SupervisorName
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "contract_id"}}, DoNothing: true}).Create(&certificate).Error
}

func (r *WorkAgreementRepository) InternshipCertificate(ctx context.Context, actor entities.AgreementActor, id uint64) (*entities.InternshipCertificate, error) {
	if !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	db := r.db.WithContext(ctx)
	allowed := scopedAgreements(db, actor).Select("id").Where("id = ? AND opportunity_type = 'internship'", id)
	var certificate models.InternshipCertificateRow
	if err := db.Where("contract_id IN (?)", allowed).Take(&certificate).Error; err != nil {
		return nil, mapAgreementError(err)
	}
	return &certificate.InternshipCertificate, nil
}

func (r *WorkAgreementRepository) VerifyInternshipCertificate(ctx context.Context, code string) (*entities.InternshipCertificateVerification, error) {
	var verification entities.InternshipCertificateVerification
	err := r.db.WithContext(ctx).Model(&models.InternshipCertificateRow{}).
		Select("code, course_title, issued_at, TRUE AS valid").Where("code = ?", code).Take(&verification).Error
	if err != nil {
		return nil, mapAgreementError(err)
	}
	return &verification, nil
}
