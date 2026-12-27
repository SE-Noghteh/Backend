package persistence

import (
	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
)

// Only restart negotiations that have never had a live checkout, held funds,
// a delivery, or an active change or case. The old workflow remains on record.
func migrateWorkNegotiations(db *gorm.DB) error {
	return db.Exec(`
		WITH restarted AS (
			UPDATE work_agreements AS a SET
				versioned_work = TRUE, status = ?, amount_toman = 0,
				starts_at = NULL, ends_at = NULL, seeker_decision_deadline = NULL,
				parent_decision_deadline = NULL, payment_deadline = NULL,
				parent_id = NULL, requires_parent_approval = FALSE, reason = '',
				updated_at = CURRENT_TIMESTAMP
			FROM job_postings AS p
			WHERE a.opportunity_type = 'work' AND a.terms->>'opportunity_type' = 'work'
				AND NOT a.versioned_work AND a.active AND a.status IN ?
				AND a.held_amount_toman = 0 AND a.funded_at IS NULL
				AND p.id = a.job_posting_id AND p.status = 'published'
				AND NOT EXISTS (
					SELECT 1 FROM work_payments AS pay WHERE pay.work_agreement_id = a.id
					AND (pay.status IS DISTINCT FROM 'failed' OR pay.verified_amount_toman IS NOT NULL OR pay.paid_at IS NOT NULL)
				)
				AND NOT EXISTS (
					SELECT 1 FROM agreement_workflows AS w WHERE w.contract_id = a.id AND (
						COALESCE(w.state->'change_requests', '[]'::jsonb) NOT IN ('[]'::jsonb, 'null'::jsonb)
						OR COALESCE(w.state->'deliveries', '[]'::jsonb) NOT IN ('[]'::jsonb, 'null'::jsonb)
						OR COALESCE(w.state->'reports', '[]'::jsonb) NOT IN ('[]'::jsonb, 'null'::jsonb)
						OR COALESCE(w.state->'dispute', 'null'::jsonb) <> 'null'::jsonb
						OR COALESCE(w.state->'disputes', '[]'::jsonb) NOT IN ('[]'::jsonb, 'null'::jsonb)
						OR COALESCE(w.state->'ratings', '[]'::jsonb) NOT IN ('[]'::jsonb, 'null'::jsonb)
						OR COALESCE(w.state->'settlement', 'null'::jsonb) <> 'null'::jsonb
					)
				)
				AND NOT EXISTS (SELECT 1 FROM agreement_transfers AS transfer WHERE transfer.contract_id = a.id)
			RETURNING a.id
		)
		INSERT INTO work_collaborations (contract_id, state)
		SELECT id, '{"delivery_plans":[],"deliveries":[],"ratings":[],"released_toman":0}'::jsonb
		FROM restarted`, entities.AwaitingWorkTerms, []entities.WorkAgreementStatus{
		entities.AwaitingSeekerApproval, entities.AwaitingParentApproval, entities.AwaitingEmployerPayment,
	}).Error
}
