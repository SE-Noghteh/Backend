package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
)

const passportEmployerColumns = `
	COALESCE(
		NULLIF(TRIM(CONCAT_WS(' ', individual.first_name, individual.last_name)), ''),
		NULLIF(TRIM(CONCAT_WS(' ', legal.representative_first_name, legal.representative_last_name)), ''),
		NULLIF(individual.business_name, ''), NULLIF(legal.company_name, ''), '') AS employer_name,
	COALESCE(NULLIF(legal.company_name, ''), individual.business_name, '') AS organization_name`

func passportHistory(db *gorm.DB, seeker uint64) *gorm.DB {
	return passportProjects(db, seeker).
		Joins("LEFT JOIN individual_employers AS individual ON individual.employer_id = a.employer_id").
		Joins("LEFT JOIN legal_employers AS legal ON legal.employer_id = a.employer_id")
}

type passportCollaborationRow struct {
	entities.PassportProject
	entities.PassportEmployer
	StartsAt          time.Time
	EndsAt            *time.Time
	Terms             json.RawMessage
	State             entities.AgreementWorkflow `gorm:"serializer:json"`
	CertificateIssued bool
	WorkState         entities.WorkCollaboration `gorm:"serializer:json"`
}

func (r *SkillPassportRepository) Collaborations(ctx context.Context, seeker uint64, limit, offset int) (*entities.PassportCollaborationPage, error) {
	page := &entities.PassportCollaborationPage{Items: []entities.PassportCollaboration{}, Limit: limit, Offset: offset}
	var rows []passportCollaborationRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := passportHistory(tx, seeker)
		if err := query.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
			return err
		}
		return query.Select(passportProjectColumns + ", " + passportEmployerColumns + ", a.starts_at, a.ends_at, a.terms, w.state, work.state AS work_state, EXISTS (SELECT 1 FROM internship_certificates WHERE contract_id = a.id) AS certificate_issued").
			Order("a.starts_at DESC, a.id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item, err := row.collaboration()
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

func (row passportCollaborationRow) collaboration() (entities.PassportCollaboration, error) {
	day := func(t time.Time) string { return t.In(agreementTimeZone).Format(time.DateOnly) }
	item := entities.PassportCollaboration{
		PassportProject: row.PassportProject, PassportEmployer: row.PassportEmployer, StartsOn: day(row.StartsAt),
	}
	var details entities.JobPostingDetails
	if err := json.Unmarshal(row.Terms, &details); err != nil {
		return item, err
	}
	item.EndsOn = details.DeliveryDeadline
	if row.EndsAt != nil {
		item.EndsOn = day(*row.EndsAt)
	}
	if details.Internship != nil {
		item.CertificateIncluded = details.Internship.IssuesCertificate
		if details.Internship.UsesDeliveryPlan() {
			item.CertificateIncluded = row.CertificateIssued
		}
	}
	if duration := calendarDaysBetween(item.StartsOn, item.EndsOn); duration != nil && *duration >= 0 {
		item.DurationDays = duration
	}
	for _, delivery := range row.State.Deliveries {
		switch delivery.Decision {
		case "request_revision":
			item.RevisionCount++
		case "approve":
			item.DeliveredOn = delivery.ReceivedOn
			if item.DeliveredOn == "" && !delivery.CreatedAt.IsZero() {
				item.DeliveredOn = day(delivery.CreatedAt)
			}
		}
	}
	for _, version := range row.WorkState.Deliveries {
		for _, submission := range version.Submissions {
			switch submission.Decision {
			case "request_correction":
				item.RevisionCount++
			case "approve":
				item.DeliveredOn = day(submission.SubmittedAt)
			}
		}
	}
	item.DeliveryDelayDays = calendarDaysBetween(item.EndsOn, item.DeliveredOn)
	for _, change := range row.State.Changes {
		if change.Status == "approved" && change.PreviousTerms.DeliveryDeadline != "" &&
			change.Terms.DeliveryDeadline > change.PreviousTerms.DeliveryDeadline {
			item.ExtensionCount++
		}
	}
	for _, extension := range row.State.InternshipDeadlineRequests {
		if extension.Status == "approved" {
			item.ExtensionCount++
		}
	}
	return item, nil
}

func calendarDaysBetween(start, end string) *int {
	from, err := time.Parse(time.DateOnly, start)
	if err != nil {
		return nil
	}
	to, err := time.Parse(time.DateOnly, end)
	if err != nil {
		return nil
	}
	days := int((to.Unix() - from.Unix()) / 86400)
	return &days
}

func (r *SkillPassportRepository) EmployerReviews(ctx context.Context, seeker uint64, limit, offset int) (*entities.PassportEmployerReviewPage, error) {
	page := &entities.PassportEmployerReviewPage{Items: []entities.PassportEmployerReview{}, Limit: limit, Offset: offset}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := passportHistory(tx, seeker).
			Joins("CROSS JOIN LATERAL jsonb_array_elements(" + passportRatingsArray + ") AS rating").
			Where(passportEmployerRating)
		if err := query.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
			return err
		}
		return query.Select(passportEmployerColumns + `, a.id AS contract_id, a.title, a.opportunity_type,
			(rating->>'score')::int AS score, COALESCE(rating->>'comment', '') AS comment,
			(rating->>'created_at')::timestamptz AS created_at`).
			Order("created_at DESC, a.id DESC").Limit(limit).Offset(offset).Scan(&page.Items).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return page, err
}
