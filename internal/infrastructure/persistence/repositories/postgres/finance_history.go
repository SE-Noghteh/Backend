package postgres

import (
	"context"
	"database/sql"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

// Existing publication receipts, gateway payments, and agreement histories are
// authoritative for records created before the finance API was introduced.
const financeTransactions = `
	WITH owned_contracts AS (
		SELECT a.*,
			CASE WHEN @side = 'job_seeker' THEN COALESCE(NULLIF(CONCAT_WS(' ', i.first_name, i.last_name), ''), l.company_name, '') ELSE '' END AS party
		FROM work_agreements a
		LEFT JOIN individual_employers i ON i.employer_id = a.employer_id
		LEFT JOIN legal_employers l ON l.employer_id = a.employer_id
		WHERE (@side = 'employer' AND a.employer_id = @owner) OR (@side = 'job_seeker' AND a.job_seeker_id = @owner)
	), history AS (
		SELECT id, 'top_up'::text AS type, 'credit'::text AS direction, 'شارژ کیف پول'::text AS title,
			''::text AS counterparty, amount_toman, status, reference, contract_id, NULL::bigint AS version_id,
			''::text AS masked_destination, ''::text AS failure_reason, created_at, updated_at, paid_at AS settled_at
		FROM finance_top_ups WHERE @side = 'employer' AND employer_id = @owner
		UNION ALL
		SELECT 'withdrawal:' || id, 'withdrawal', 'debit', 'برداشت از کیف پول',
			bank_name, amount_toman, status, reference, NULL, NULL, masked_destination, failure_reason, created_at, updated_at, settled_at
		FROM finance_withdrawals WHERE side = @side AND owner_id = @owner
		UNION ALL
		SELECT 'publication:' || p.job_posting_id, 'publication_fee', 'debit', COALESCE(NULLIF(p.title, ''), NULLIF(j.title, ''), 'هزینه انتشار آگهی'),
			'', p.fee_toman, 'completed', NULL, NULL, NULL, '', '', p.published_at, p.published_at, p.published_at
		FROM job_posting_publications p LEFT JOIN job_postings j ON j.id = p.job_posting_id
		WHERE @side = 'employer' AND p.employer_id = @owner
		UNION ALL
		SELECT 'escrow:' || a.id, 'escrow', 'debit', a.title, a.party, a.amount_toman,
			CASE WHEN a.held_amount_toman = 0 THEN 'completed' ELSE 'held' END,
			NULL, a.id, NULL, '', '', a.funded_at, a.updated_at, CASE WHEN a.held_amount_toman = 0 THEN a.updated_at END
		FROM owned_contracts a WHERE @side = 'employer' AND a.versioned_work AND a.funded_at IS NOT NULL
		UNION ALL
		SELECT 'checkout:' || p.id, 'escrow', 'debit', a.title, a.party, p.amount_toman,
			p.status, p.gateway_reference, a.id, NULL, '', '', p.created_at, p.updated_at, p.paid_at
		FROM owned_contracts a JOIN work_payments p ON p.work_agreement_id = a.id
		WHERE @side = 'employer' AND p.status <> 'simulated'
		UNION ALL
		SELECT 'release:' || a.id || ':' || (d->>'version'), 'release',
			CASE WHEN @side = 'employer' THEN 'debit' ELSE 'credit' END, a.title, a.party,
			(d->>'released_toman')::bigint, 'completed', NULL, a.id, (d->>'version')::bigint, '', '',
			(d->>'approved_at')::timestamptz, (d->>'approved_at')::timestamptz, (d->>'approved_at')::timestamptz
		FROM owned_contracts a JOIN work_collaborations c ON c.contract_id = a.id
		CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(c.state->'deliveries', 'null'), '[]')) d
		WHERE d->>'approved_at' IS NOT NULL AND (d->>'released_toman')::bigint > 0
		UNION ALL
		SELECT 'settlement:' || encode(sha256(convert_to(t.reference, 'UTF8')), 'hex'), 'release', CASE WHEN @side = 'employer' THEN 'debit' ELSE 'credit' END,
			a.title, a.party, t.seeker_amount_toman, 'completed', t.reference, a.id, NULL, '', '', t.created_at, t.created_at, t.created_at
		FROM owned_contracts a JOIN agreement_transfers t ON t.contract_id = a.id WHERE t.seeker_amount_toman > 0
		UNION ALL
		SELECT 'refund:' || encode(sha256(convert_to(t.reference, 'UTF8')), 'hex'), 'refund', 'credit', a.title, a.party, t.employer_amount_toman,
			'completed', t.reference, a.id, NULL, '', '', t.created_at, t.created_at, t.created_at
		FROM owned_contracts a JOIN agreement_transfers t ON t.contract_id = a.id
		WHERE @side = 'employer' AND t.employer_amount_toman > 0
	)
	SELECT h.*, COALESCE(l.balance_after_toman, p.balance_after_toman) AS balance_after_toman
	FROM history h
	LEFT JOIN job_posting_publications p ON @side = 'employer' AND p.employer_id = @owner AND h.id = 'publication:' || p.job_posting_id
	LEFT JOIN LATERAL (
		SELECT balance_after_toman FROM finance_ledger l
		WHERE l.side = @side AND l.owner_id = @owner AND l.transaction_id = h.id
			AND l.balance_after_toman IS NOT NULL
		ORDER BY l.id DESC LIMIT 1
	) l ON TRUE
`

func financeHistory(db *gorm.DB, owner entities.FinanceOwner) *gorm.DB {
	return db.Table("(?) AS transactions", db.Raw(financeTransactions, sql.Named("side", owner.Side), sql.Named("owner", owner.ID)))
}

func invoiceHistory(query *gorm.DB) *gorm.DB {
	return query.Where("type = 'publication_fee' OR (type = 'escrow' AND status IN ('held', 'released', 'completed'))")
}

func (r *FinanceRepository) Transactions(ctx context.Context, owner entities.FinanceOwner, filter entities.FinanceFilter, invoices bool) (*entities.FinanceTransactionPage, error) {
	db := financeHistory(r.db.WithContext(ctx), owner)
	if invoices {
		db = invoiceHistory(db)
	}
	switch filter.Type {
	case "":
	case "wallet":
		db = db.Where("type IN ?", []string{"top_up", "withdrawal"})
	case "deposits":
		db = db.Where("type = 'release' AND direction = 'credit'")
	case "withdrawals":
		db = db.Where("type = 'withdrawal'")
	case "in_progress":
		db = db.Where("status IN ?", []string{"pending", "requested", "processing", "requires_reconciliation"})
	default:
		db = db.Where("type = ?", filter.Type)
	}
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	if filter.ContractID != 0 {
		db = db.Where("contract_id = ?", filter.ContractID)
	}
	if filter.From != nil {
		db = db.Where("created_at >= ?", filter.From)
	}
	if filter.To != nil {
		db = db.Where("created_at < ?", filter.To.AddDate(0, 0, 1))
	}
	items := []entities.FinanceTransaction{}
	err := db.Order("created_at DESC, id DESC").Limit(filter.Limit + 1).Offset(filter.Offset).Find(&items).Error
	hasMore := len(items) > filter.Limit
	if hasMore {
		items = items[:filter.Limit]
	}
	return &entities.FinanceTransactionPage{Items: items, Limit: filter.Limit, Offset: filter.Offset, HasMore: hasMore}, err
}

func (r *FinanceRepository) Transaction(ctx context.Context, owner entities.FinanceOwner, id string, invoice bool) (*entities.FinanceTransaction, error) {
	var item entities.FinanceTransaction
	var events []entities.FinanceEvent
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := financeHistory(tx, owner)
		if invoice {
			query = invoiceHistory(query)
		}
		if err := query.Where("id = ?", id).Take(&item).Error; err != nil {
			return financeNotFound(err)
		}
		return financeOwnerScope(tx.Model(&models.FinanceLedgerRow{}), owner).
			Where("transaction_id = ?", id).Order("id ASC").Find(&events).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	if len(events) == 0 {
		events = []entities.FinanceEvent{{Kind: "registered", Status: "recorded", AmountToman: item.AmountToman, CreatedAt: item.CreatedAt}}
	}
	last := events[len(events)-1]
	if last.Status != item.Status {
		at := item.UpdatedAt
		if item.SettledAt != nil && !item.SettledAt.Equal(time.Time{}) {
			at = *item.SettledAt
		}
		events = append(events, entities.FinanceEvent{Kind: item.Type, Status: item.Status, AmountToman: item.AmountToman,
			BalanceAfterToman: item.BalanceAfterToman, CreatedAt: at})
	}
	item.Timeline = events
	return &item, nil
}

func (r *FinanceRepository) AuditEvents(ctx context.Context, filter entities.FinanceAdminFilter) ([]entities.FinanceAuditEvent, error) {
	events := []entities.FinanceAuditEvent{}
	err := financeAdminFilter(r.db.WithContext(ctx).Model(&models.FinanceLedgerRow{}), filter, "status").Find(&events).Error
	return events, err
}
