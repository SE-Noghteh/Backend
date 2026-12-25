package models

import "time"

type WorkChatMessageRow struct {
	ID         uint64             `gorm:"primaryKey;index:work_chat_history,priority:2"`
	ContractID uint64             `gorm:"not null;index:work_chat_history,priority:1;uniqueIndex:work_chat_client_message,priority:1"`
	Sender     string             `gorm:"size:16;not null;uniqueIndex:work_chat_client_message,priority:2"`
	ClientID   string             `gorm:"size:64;not null;uniqueIndex:work_chat_client_message,priority:3"`
	Text       string             `gorm:"type:text;not null"`
	CreatedAt  time.Time          `gorm:"not null"`
	Agreement  WorkAgreementModel `gorm:"foreignKey:ContractID;constraint:OnDelete:RESTRICT"`
}

func (WorkChatMessageRow) TableName() string { return "work_chat_messages" }
