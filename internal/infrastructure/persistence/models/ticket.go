package models

import (
	"time"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
)

type TicketRow struct {
	ID        uint64                          `gorm:"primaryKey"`
	OwnerID   uint64                          `gorm:"not null;index:ticket_owner,priority:2"`
	OwnerRole enums.AccountRole               `gorm:"size:24;not null;index:ticket_owner,priority:1"`
	Category  entities.TicketCategory         `gorm:"size:30;not null"`
	Subject   string                          `gorm:"size:120;not null"`
	Status    entities.TicketStatus           `gorm:"size:16;not null;index"`
	Reference *entities.TicketReferenceOption `gorm:"type:jsonb;serializer:json"`
	CreatedAt time.Time
	UpdatedAt time.Time `gorm:"index"`
}

func (TicketRow) TableName() string { return "tickets" }

func (row TicketRow) Entity() entities.Ticket {
	return entities.Ticket(row)
}

type TicketMessageRow struct {
	ID          uint64                          `gorm:"primaryKey;index:ticket_message_history,priority:2"`
	TicketID    uint64                          `gorm:"not null;index:ticket_message_history,priority:1"`
	Ticket      TicketRow                       `gorm:"foreignKey:TicketID;constraint:OnDelete:CASCADE"`
	Sender      string                          `gorm:"size:8;not null"`
	Admin       string                          `gorm:"type:text"`
	Text        string                          `gorm:"type:text;not null"`
	Attachments []entities.JobPostingAttachment `gorm:"type:jsonb;serializer:json"`
	CreatedAt   time.Time
}

func (TicketMessageRow) TableName() string { return "ticket_messages" }

func (row TicketMessageRow) Entity() entities.TicketMessage {
	items := make([]entities.AgreementAttachment, 0, len(row.Attachments))
	for i, attachment := range row.Attachments {
		items = append(items, entities.AgreementAttachment{
			ID: uint64(i + 1), Name: attachment.Name, ContentType: attachment.ContentType, Size: attachment.Size,
		})
	}
	return entities.TicketMessage{
		ID: row.ID, Sender: row.Sender, Text: row.Text, Attachments: items, CreatedAt: row.CreatedAt,
	}
}
