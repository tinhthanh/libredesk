package models

import (
	"time"

	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
)

// Omnichannel (omi): importing chat history with its original times
// (POST /api/v1/conversations/{uuid}/messages/import).
const (
	// MetaOmniImported marks an imported message (and a conversation created for an import). Imported
	// messages are never unread and never sent or emailed.
	MetaOmniImported = "omni_imported"
	// MetaOmniSender is the real author of an imported message in a group conversation, where the
	// message's sender is the contact standing for the group: {external_id, name, avatar_url}.
	MetaOmniSender = "omni_sender"
)

// ImportSender is the author of an imported group message (all fields optional).
type ImportSender struct {
	ExternalID string `json:"external_id,omitempty"`
	Name       string `json:"name,omitempty"`
	AvatarURL  string `json:"avatar_url,omitempty"`
}

// ImportMessage is one validated message to import.
type ImportMessage struct {
	SourceID    string
	CreatedAt   time.Time
	Type        string // MessageIncoming or MessageOutgoing
	Content     string
	ContentType string // ContentTypeText or ContentTypeHTML
	MediaIDs    []int
	// Media: the media of MediaIDs the caller may attach (resolved by the handler).
	Media  []mmodels.Media
	Sender *ImportSender
	// Meta: the caller's extra meta, without reserved keys.
	Meta map[string]any
}

// ImportResult is the answer of an import.
type ImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}
