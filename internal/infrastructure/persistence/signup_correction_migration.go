package persistence

import "gorm.io/gorm"

// Older rejected accounts still have their latest feedback in the review columns.
func migrateSignupCorrectionHistory(db *gorm.DB) error {
	for _, account := range []struct {
		table  string
		status string
	}{
		{"job_seekers", "admin_approval_status"},
		{"parents", "admin_approval_status"},
		{"individual_employers", "review_status"},
		{"legal_employers", "review_status"},
	} {
		err := db.Table(account.table).
			Where(account.status+" = ?", "rejected").
			Where("correction_history IS NULL").
			UpdateColumn("correction_history", gorm.Expr(`
				jsonb_build_array(jsonb_strip_nulls(jsonb_build_object(
					'correction_attempts', correction_attempts,
					'reviewed_at', admin_reviewed_at,
					'review_message', NULLIF(admin_review_message, ''),
					'field_issues', NULLIF(field_issues, '[]'::jsonb)
				)))
			`)).Error
		if err != nil {
			return err
		}
	}
	return nil
}
