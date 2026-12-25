package postgres

import (
	"context"
	"database/sql"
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

type TicketRepository struct{ db *gorm.DB }

func NewTicketRepository(db *gorm.DB) *TicketRepository {
	return &TicketRepository{db: db}
}

func ticketReferences(db *gorm.DB, actor entities.AgreementActor, category entities.JobPostingType) *gorm.DB {
	agreements := db.Table("work_agreements").
		Select("'agreement' AS kind, id, title, status, updated_at").
		Where("opportunity_type = ?", category)
	if actor.Role == enums.RoleJobSeeker {
		return db.Table("(?) AS ticket_options", agreements.Where("job_seeker_id = ?", actor.ID))
	}
	agreements = agreements.Where("employer_id = ?", actor.ID)
	postings := db.Table("job_postings").
		Select("'posting' AS kind, id, title, "+postingStatusSQL+" AS status, updated_at").
		Where("employer_id = ? AND details->>'opportunity_type' = ?", actor.ID, category)
	return db.Table("((?) UNION ALL (?)) AS ticket_options", agreements, postings)
}

func (r *TicketRepository) Options(ctx context.Context, actor entities.AgreementActor, category entities.JobPostingType, limit, offset int) (*entities.TicketOptionsPage, error) {
	out := &entities.TicketOptionsPage{Options: []entities.TicketReferenceOption{}}
	err := ticketReferences(r.db.WithContext(ctx), actor, category).
		Order("updated_at DESC, kind, id DESC").Offset(offset).Limit(limit + 1).Scan(&out.Options).Error
	out.Options, out.NextOffset = ticketPage(out.Options, limit, offset)
	return out, err
}

func ticketPage[T any](items []T, limit, offset int) ([]T, *int) {
	if len(items) <= limit {
		return items, nil
	}
	next := offset + limit
	return items[:limit], &next
}

func (r *TicketRepository) Create(ctx context.Context, actor entities.AgreementActor, category entities.TicketCategory, ref entities.TicketReference, subject, text string, files []entities.JobPostingAttachment) (*entities.TicketThread, error) {
	var out entities.TicketThread
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket := models.TicketRow{
			OwnerID: actor.ID, OwnerRole: actor.Role, Category: category, Subject: subject, Status: entities.TicketOpen,
		}
		if ref.ID != 0 {
			var option entities.TicketReferenceOption
			result := ticketReferences(tx, actor, category.OpportunityType()).
				Where("kind = ? AND id = ?", ref.Kind, ref.ID).
				Select("kind, id, title").Limit(1).Scan(&option)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return domainerrors.ErrTicketReference
			}
			ticket.Reference = &option
		}
		if err := tx.Create(&ticket).Error; err != nil {
			return err
		}
		msg := models.TicketMessageRow{TicketID: ticket.ID, Sender: "user", Text: text, Attachments: files}
		if err := tx.Create(&msg).Error; err != nil {
			return err
		}
		out = entities.TicketThread{Ticket: ticket.Entity(), Messages: []entities.TicketMessage{msg.Entity()}}
		return nil
	})
	return &out, err
}

func ticketScope(db *gorm.DB, actor entities.AgreementActor) *gorm.DB {
	if actor.Role == enums.RoleAdmin {
		return db
	}
	return db.Where("owner_role = ? AND owner_id = ?", actor.Role, actor.ID)
}

func (r *TicketRepository) List(ctx context.Context, actor entities.AgreementActor, filter entities.TicketListFilter) (*entities.TicketPage, error) {
	query := ticketScope(r.db.WithContext(ctx), actor)
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Category != "" {
		query = query.Where("category = ?", filter.Category)
	}
	var rows []models.TicketRow
	if err := query.Order("updated_at DESC, id DESC").Offset(filter.Offset).Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	rows, next := ticketPage(rows, filter.Limit, filter.Offset)
	out := &entities.TicketPage{Tickets: make([]entities.Ticket, 0, len(rows)), NextOffset: next}
	for _, row := range rows {
		out.Tickets = append(out.Tickets, row.Entity())
	}
	return out, nil
}

func readTicket(db *gorm.DB, actor entities.AgreementActor, id uint64) (*models.TicketRow, error) {
	var row models.TicketRow
	err := ticketScope(db, actor).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainerrors.ErrTicketNotFound
	}
	return &row, err
}

func (r *TicketRepository) Thread(ctx context.Context, actor entities.AgreementActor, id, before uint64, limit int) (*entities.TicketThread, error) {
	var out entities.TicketThread
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := readTicket(tx, actor, id)
		if err != nil {
			return err
		}
		query := tx.Where("ticket_id = ?", id)
		if before > 0 {
			query = query.Where("id < ?", before)
		}
		var rows []models.TicketMessageRow
		if err := query.Order("id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
			return err
		}
		out.Ticket = ticket.Entity()
		if len(rows) > limit {
			rows = rows[:limit]
			out.NextBeforeID = rows[len(rows)-1].ID
		}
		slices.Reverse(rows)
		out.Messages = make([]entities.TicketMessage, 0, len(rows))
		for _, row := range rows {
			out.Messages = append(out.Messages, row.Entity())
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return &out, err
}

func (r *TicketRepository) AddMessage(ctx context.Context, actor entities.AgreementActor, id uint64, text string, files []entities.JobPostingAttachment) (*entities.TicketMessage, error) {
	var out entities.TicketMessage
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := readTicket(tx.Clauses(clause.Locking{Strength: "UPDATE"}), actor, id)
		if err != nil {
			return err
		}
		if ticket.Status == entities.TicketClosed {
			return domainerrors.ErrTicketClosed
		}
		status := entities.TicketOpen
		msg := models.TicketMessageRow{TicketID: id, Sender: "user", Text: text, Attachments: files}
		if actor.Role == enums.RoleAdmin {
			status, msg.Sender, msg.Admin = entities.TicketAnswered, "admin", actor.Username
		}
		if err := tx.Create(&msg).Error; err != nil {
			return err
		}
		out = msg.Entity()
		return tx.Model(ticket).Updates(map[string]any{"status": status, "updated_at": msg.CreatedAt}).Error
	})
	return &out, err
}

func (r *TicketRepository) SetClosed(ctx context.Context, id uint64, closed bool) (*entities.Ticket, error) {
	var out entities.Ticket
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := readTicket(tx.Clauses(clause.Locking{Strength: "UPDATE"}), entities.AgreementActor{Role: enums.RoleAdmin}, id)
		if err != nil {
			return err
		}
		if closed && ticket.Status != entities.TicketClosed {
			ticket.Status = entities.TicketClosed
		} else if !closed && ticket.Status == entities.TicketClosed {
			ticket.Status = entities.TicketOpen
		} else {
			out = ticket.Entity()
			return nil
		}
		ticket.UpdatedAt = time.Now().UTC()
		out = ticket.Entity()
		return tx.Model(ticket).Updates(map[string]any{"status": ticket.Status, "updated_at": ticket.UpdatedAt}).Error
	})
	return &out, err
}

func (r *TicketRepository) Attachment(ctx context.Context, actor entities.AgreementActor, id, messageID, attachmentID uint64) (*entities.JobPostingAttachment, error) {
	db := r.db.WithContext(ctx)
	if _, err := readTicket(db, actor, id); err != nil {
		return nil, err
	}
	var msg models.TicketMessageRow
	err := db.First(&msg, "ticket_id = ? AND id = ?", id, messageID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainerrors.ErrTicketNotFound
	}
	if err != nil {
		return nil, err
	}
	if attachmentID == 0 || attachmentID > uint64(len(msg.Attachments)) {
		return nil, domainerrors.ErrTicketNotFound
	}
	return &msg.Attachments[attachmentID-1], nil
}
