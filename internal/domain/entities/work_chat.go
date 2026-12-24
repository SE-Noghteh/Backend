package entities

import "time"

type WorkChatMessage struct {
	ID        uint64    `json:"id"`
	Sender    string    `json:"sender" enums:"employer,job_seeker"`
	ClientID  string    `json:"client_id"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type WorkChatPage struct {
	Messages     []WorkChatMessage `json:"messages"`
	NextBeforeID uint64            `json:"next_before_id,omitempty"`
	CanSend      bool              `json:"can_send"`
}

type WorkChatQuery struct {
	// AfterID is set for a live connection, which reads in chronological order.
	AfterID  *uint64
	BeforeID uint64
	Limit    int
}
