package models

import (
	"time"

	"github.com/volatiletech/null/v9"
)

type ConversationResult struct {
	CreatedAt       time.Time `db:"created_at" json:"created_at"`
	UUID            string    `db:"uuid" json:"uuid"`
	ReferenceNumber string    `db:"reference_number" json:"reference_number"`
	Subject         string    `db:"subject" json:"subject"`
	Status          string    `db:"status" json:"status"`
}

type MessageResult struct {
	CreatedAt                   time.Time `db:"created_at" json:"created_at"`
	TextContent                 string    `db:"text_content" json:"text_content"`
	ConversationCreatedAt       time.Time `db:"conversation_created_at" json:"conversation_created_at"`
	ConversationUUID            string    `db:"conversation_uuid" json:"conversation_uuid"`
	ConversationReferenceNumber string    `db:"conversation_reference_number" json:"conversation_reference_number"`
	ConversationStatus          string    `db:"conversation_status" json:"conversation_status"`
}

// ConversationMessageResult is a message found in one conversation (omni "Tìm tin nhắn").
type ConversationMessageResult struct {
	UUID        string    `db:"uuid" json:"uuid"`
	CreatedAt   time.Time `db:"created_at" json:"created_at"`
	Type        string    `db:"type" json:"type"`
	Private     bool      `db:"private" json:"private"`
	TextContent string    `db:"text_content" json:"text_content"`
}

type ContactResult struct {
	ID             int         `db:"id" json:"id"`
	CreatedAt      time.Time   `db:"created_at" json:"created_at"`
	FirstName      string      `db:"first_name" json:"first_name"`
	LastName       string      `db:"last_name" json:"last_name"`
	Email          string      `db:"email" json:"email"`
	ExternalUserID null.String `db:"external_user_id" json:"external_user_id"`
}
