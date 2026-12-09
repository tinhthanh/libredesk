package conversation

// Omnichannel (omi): importing chat history (e.g. the last days of a Zalo chat) with the messages'
// original times. Unlike InsertMessage, an import runs no hook at all: no automation rule, webhook,
// notification, SLA, CSAT, reopen, unread count or per-message websocket broadcast, and nothing is
// ever queued for sending (outgoing messages are stored as sent).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/stringutil"
)

// importRow is what insert-imported-message stores for one message.
type importRow struct {
	Type, Status, SenderType string
	SenderID                 int
	Content, TextContent     string
	ContentType, SourceID    string
	Meta                     json.RawMessage
	CreatedAt                time.Time
}

// buildImportRow maps a validated import message to its row: an incoming message comes from the
// conversation's contact (received), an outgoing one from the importing agent (sent, final, so the
// sender worker never picks it up). Meta is the caller's, then the keys the import owns.
func buildImportRow(in models.ImportMessage, contactID, agentID int) (importRow, error) {
	row := importRow{
		Type:        in.Type,
		Content:     in.Content,
		ContentType: in.ContentType,
		SourceID:    in.SourceID,
		CreatedAt:   in.CreatedAt,
	}
	switch in.Type {
	case models.MessageIncoming:
		row.Status, row.SenderType, row.SenderID = models.MessageStatusReceived, models.SenderTypeContact, contactID
	case models.MessageOutgoing:
		row.Status, row.SenderType, row.SenderID = models.MessageStatusSent, models.SenderTypeAgent, agentID
	default:
		return row, errors.New("bad message type")
	}
	if row.ContentType == "" {
		row.ContentType = models.ContentTypeText
	}
	if row.ContentType == models.ContentTypeText {
		row.TextContent = row.Content
	} else {
		row.TextContent = stringutil.HTML2Text(row.Content)
	}

	meta := make(map[string]any, len(in.Meta)+2)
	for k, v := range in.Meta {
		meta[k] = v
	}
	meta[models.MetaOmniImported] = true
	if in.Sender != nil && *in.Sender != (models.ImportSender{}) {
		meta[models.MetaOmniSender] = in.Sender
	}
	b, err := json.Marshal(meta)
	if err != nil {
		return row, err
	}
	row.Meta = b
	return row, nil
}

// importPreview is the conversation's last_message text for an imported message (like InsertMessage).
func (m *Manager) importPreview(row importRow, in models.ImportMessage) string {
	preview := row.TextContent
	if row.ContentType == models.ContentTypeHTML {
		if reply, ok := omniReplyBody(row.Content); ok {
			preview = stringutil.HTML2Text(reply)
		}
	}
	if strings.TrimSpace(preview) == "" && len(in.Media) > 0 {
		preview = m.getMediaPreview(in.Media[0])
	}
	return preview
}

// ImportMessages imports historical messages into a conversation, oldest first, in one
// transaction. A message whose source_id the conversation already has is skipped. The
// conversation's last message moves only to a newer imported message; status, assignee and team
// are untouched. agentID is the sender of outgoing messages (the importing user).
func (m *Manager) ImportMessages(conversationUUID string, agentID int, msgs []models.ImportMessage) (models.ImportResult, error) {
	var res models.ImportResult
	if len(msgs) == 0 {
		return res, nil
	}
	sorted := slices.Clone(msgs)
	slices.SortStableFunc(sorted, func(a, b models.ImportMessage) int { return a.CreatedAt.Compare(b.CreatedAt) })

	somethingWrong := envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	tx, err := m.db.Beginx()
	if err != nil {
		m.lo.Error("error beginning message import transaction", "error", err)
		return res, somethingWrong
	}
	defer tx.Rollback()

	var conv struct {
		ID        int `db:"id"`
		ContactID int `db:"contact_id"`
	}
	if err := tx.Stmtx(m.q.LockConversationForImport).Get(&conv, conversationUUID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return res, envelope.NewError(envelope.NotFoundError, m.i18n.T("validation.notFoundConversation"), nil)
		}
		m.lo.Error("error locking conversation for import", "conversation_uuid", conversationUUID, "error", err)
		return res, somethingWrong
	}

	var (
		oldest, newest time.Time
		newestRow      importRow
		newestMsg      models.ImportMessage
	)
	for _, in := range sorted {
		row, err := buildImportRow(in, conv.ContactID, agentID)
		if err != nil {
			return models.ImportResult{}, envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.badRequest"), nil)
		}
		var id int
		err = tx.Stmtx(m.q.InsertImportedMessage).QueryRow(row.Type, row.Status, conv.ID, row.Content, row.TextContent,
			row.SenderID, row.SenderType, row.ContentType, row.SourceID, row.Meta, row.CreatedAt).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			res.Skipped++
			continue
		}
		if err != nil {
			m.lo.Error("error inserting imported message", "conversation_uuid", conversationUUID, "source_id", row.SourceID, "error", err)
			return models.ImportResult{}, somethingWrong
		}
		// Only explicit media ids are linked (no inline /uploads/ references), and only media not
		// linked yet (link-message-media checks it again inside the transaction).
		if len(in.Media) > 0 {
			if err := m.mediaStore.LinkMessageMediaTx(tx, id, in.Media, nil); err != nil {
				return models.ImportResult{}, somethingWrong
			}
		}
		if res.Imported == 0 {
			oldest = row.CreatedAt
		}
		res.Imported++
		newest, newestRow, newestMsg = row.CreatedAt, row, in
	}

	var (
		lastChanged bool
		preview     string
	)
	if res.Imported > 0 {
		preview = m.importPreview(newestRow, newestMsg)
		err := tx.Stmtx(m.q.UpdateConversationLastMessageIfNewer).QueryRow(conv.ID, preview, newestRow.SenderType, newestRow.SenderID, newest).Scan(&lastChanged)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			m.lo.Error("error updating last message after import", "conversation_uuid", conversationUUID, "error", err)
			return models.ImportResult{}, somethingWrong
		}
		if _, err := tx.Stmtx(m.q.BackdateImportedConversation).Exec(conv.ID, oldest); err != nil {
			m.lo.Error("error backdating imported conversation", "conversation_uuid", conversationUUID, "error", err)
			return models.ImportResult{}, somethingWrong
		}
	}
	if err := tx.Commit(); err != nil {
		m.lo.Error("error committing message import", "conversation_uuid", conversationUUID, "error", err)
		return models.ImportResult{}, somethingWrong
	}

	// One conversation update for the whole import, only when the list's last message changed.
	if lastChanged && m.wsHub != nil {
		m.BroadcastConversationUpdate(conversationUUID, map[string]any{
			"last_message":        preview,
			"last_message_at":     wsTime(newest),
			"last_message_sender": newestRow.SenderType,
		})
	}
	return res, nil
}

// CreateImportConversation returns the contact's newest conversation in the inbox, or creates one
// with the given status and no message (created true). Nothing is broadcast and no hook runs; with
// no last_message_at it sorts after every other conversation (NULLS LAST) until messages are imported.
func (m *Manager) CreateImportConversation(contactID, inboxID int, status string) (string, bool, error) {
	somethingWrong := envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	var uuid string
	err := m.q.GetLatestContactInboxConversationUUID.Get(&uuid, contactID, inboxID)
	if err == nil {
		return uuid, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		m.lo.Error("error fetching contact conversation for import", "contact_id", contactID, "inbox_id", inboxID, "error", err)
		return "", false, somethingWrong
	}
	var id int
	if err := m.q.InsertImportedConversation.QueryRow(contactID, inboxID, status).Scan(&id, &uuid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.badRequest"), nil)
		}
		m.lo.Error("error inserting import conversation", "contact_id", contactID, "inbox_id", inboxID, "error", err)
		return "", false, somethingWrong
	}
	return uuid, true, nil
}
