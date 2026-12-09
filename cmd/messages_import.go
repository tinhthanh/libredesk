package main

// Omnichannel (omi): importing chat history (e.g. the last days of a Zalo chat) with the messages'
// original times. Called by the omnichannel gateway as the System user; see
// internal/conversation/import.go for what an import does and does not do.
//
//   POST /api/v1/inboxes/{id}/conversations/import      the contact's conversation, created without a message
//   POST /api/v1/conversations/{cuuid}/messages/import  the messages

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/inbox"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

const (
	maxImportMessages        = 500
	maxImportContentBytes    = 64 * 1024
	maxImportMediaPerMessage = 20
	maxImportMetaBytes       = 8 * 1024
	maxImportSenderField     = 255
	maxImportAvatarURL       = 2048
	// importFutureSkew: how far after now a message time may be (clocks of the gateway and here).
	importFutureSkew = 5 * time.Minute
)

// importMinTime: older times are a bug of the caller (e.g. a zero Unix time), not chat history.
var importMinTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// importSourceIDPattern: "<channel>:<id>", e.g. zalo:123. The channel prefix keeps imported ids
// apart from the email Message-IDs that also live in conversation_messages.source_id.
var importSourceIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}:\S{1,255}$`)

// importReservedMeta: meta keys a caller may not set: the import's own, and those that change how
// Libredesk treats a message (CSAT, continuity email, activity, email recipients, deletion...).
var importReservedMeta = map[string]bool{
	cmodels.MetaOmniImported: true, cmodels.MetaOmniSender: true,
	"is_csat": true, "is_confirmation": true, "activity_type": true, "deleted_at": true,
	"echo_id": true, "to": true, "cc": true, "bcc": true,
}

var importReservedMetaPrefixes = []string{"csat", "continuity_"}

type importMessageReq struct {
	SourceID    string                `json:"source_id"`
	CreatedAt   string                `json:"created_at"`
	Type        string                `json:"type"`
	Content     string                `json:"content"`
	ContentType string                `json:"content_type"`
	MediaIDs    []int                 `json:"media_ids"`
	Sender      *cmodels.ImportSender `json:"sender"`
	Meta        map[string]any        `json:"meta"`
}

type importMessagesReq struct {
	Messages []importMessageReq `json:"messages"`
}

// validateImportMessages checks an import request and returns its messages (media not resolved yet).
func validateImportMessages(req importMessagesReq, now time.Time) ([]cmodels.ImportMessage, error) {
	if len(req.Messages) > maxImportMessages {
		return nil, fmt.Errorf("at most %d messages per request", maxImportMessages)
	}
	out := make([]cmodels.ImportMessage, 0, len(req.Messages))
	for i, m := range req.Messages {
		msg, err := validateImportMessage(m, now)
		if err != nil {
			return nil, fmt.Errorf("messages[%d]: %w", i, err)
		}
		out = append(out, msg)
	}
	return out, nil
}

func validateImportMessage(m importMessageReq, now time.Time) (cmodels.ImportMessage, error) {
	msg := cmodels.ImportMessage{
		SourceID:    strings.TrimSpace(m.SourceID),
		Type:        m.Type,
		Content:     m.Content,
		ContentType: m.ContentType,
	}
	if !importSourceIDPattern.MatchString(msg.SourceID) {
		return msg, errors.New("source_id must look like <channel>:<id>, e.g. zalo:123")
	}

	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(m.CreatedAt))
	switch {
	case err != nil:
		return msg, errors.New("created_at must be an RFC 3339 time")
	case t.Before(importMinTime):
		return msg, errors.New("created_at is too old")
	case t.After(now.Add(importFutureSkew)):
		return msg, errors.New("created_at is in the future")
	}
	msg.CreatedAt = t

	if msg.Type != cmodels.MessageIncoming && msg.Type != cmodels.MessageOutgoing {
		return msg, errors.New("type must be incoming or outgoing")
	}
	if msg.ContentType == "" {
		msg.ContentType = cmodels.ContentTypeText
	}
	if msg.ContentType != cmodels.ContentTypeText && msg.ContentType != cmodels.ContentTypeHTML {
		return msg, errors.New("content_type must be text or html")
	}
	if len(msg.Content) > maxImportContentBytes {
		return msg, errors.New("content is too long")
	}

	if len(m.MediaIDs) > maxImportMediaPerMessage {
		return msg, fmt.Errorf("at most %d media_ids per message", maxImportMediaPerMessage)
	}
	seen := make(map[int]bool, len(m.MediaIDs))
	for _, id := range m.MediaIDs {
		if id <= 0 {
			return msg, errors.New("bad media id")
		}
		if !seen[id] {
			seen[id] = true
			msg.MediaIDs = append(msg.MediaIDs, id)
		}
	}
	if strings.TrimSpace(msg.Content) == "" && len(msg.MediaIDs) == 0 {
		return msg, errors.New("content or media_ids is required")
	}

	if m.Sender != nil {
		s := cmodels.ImportSender{
			ExternalID: strings.TrimSpace(m.Sender.ExternalID),
			Name:       strings.TrimSpace(m.Sender.Name),
			AvatarURL:  strings.TrimSpace(m.Sender.AvatarURL),
		}
		if len(s.ExternalID) > maxImportSenderField || len(s.Name) > maxImportSenderField {
			return msg, errors.New("sender field is too long")
		}
		if s.AvatarURL != "" && !validImportAvatarURL(s.AvatarURL) {
			return msg, errors.New("sender.avatar_url must be an http(s) URL")
		}
		if s != (cmodels.ImportSender{}) {
			msg.Sender = &s
		}
	}

	if len(m.Meta) > 0 {
		for k := range m.Meta {
			if importMetaKeyReserved(k) {
				return msg, fmt.Errorf("meta key %q is reserved", k)
			}
		}
		b, err := json.Marshal(m.Meta)
		if err != nil {
			return msg, errors.New("bad meta")
		}
		if len(b) > maxImportMetaBytes {
			return msg, errors.New("meta is too large")
		}
		msg.Meta = m.Meta
	}
	return msg, nil
}

func importMetaKeyReserved(k string) bool {
	if importReservedMeta[k] {
		return true
	}
	for _, p := range importReservedMetaPrefixes {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

func validImportAvatarURL(s string) bool {
	if len(s) > maxImportAvatarURL {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// attachImportMedia gives each message the media of its media_ids that the user may attach: not
// linked to anything yet and not uploaded by another agent (getUnassociatedMedia). Others are
// left out, as when sending a message.
func attachImportMedia(msgs []cmodels.ImportMessage, allowed []mmodels.Media) {
	byID := make(map[int]mmodels.Media, len(allowed))
	for _, m := range allowed {
		byID[m.ID] = m
	}
	used := map[int]bool{}
	for i := range msgs {
		for _, id := range msgs[i].MediaIDs {
			if m, ok := byID[id]; ok && !used[id] {
				used[id] = true
				msgs[i].Media = append(msgs[i].Media, m)
			}
		}
	}
}

// handleImportMessages imports historical messages into a live chat conversation.
func handleImportMessages(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
		uuid  = r.RequestCtx.UserValue("cuuid").(string)
		req   importMessagesReq
	)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	conv, err := enforceConversationAccess(app, uuid, user)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	// Live chat only (the omnichannel inboxes): an email conversation threads by source_id.
	ib, err := app.inbox.GetDBRecord(conv.InboxID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if ib.Channel != inbox.ChannelLiveChat {
		return sendImportBadRequest(r, app, errors.New("only live chat conversations can import messages"))
	}

	if err := r.Decode(&req, "json"); err != nil {
		return sendImportBadRequest(r, app, errors.New("bad JSON body"))
	}
	msgs, err := validateImportMessages(req, time.Now())
	if err != nil {
		return sendImportBadRequest(r, app, err)
	}

	var mediaIDs []int
	for _, m := range msgs {
		mediaIDs = append(mediaIDs, m.MediaIDs...)
	}
	if len(mediaIDs) > 0 {
		allowed, err := getUnassociatedMedia(app, mediaIDs, auser.ID)
		if err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
		}
		attachImportMedia(msgs, allowed)
	}

	res, err := app.conversation.ImportMessages(uuid, user.ID, msgs)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	app.lo.Info("imported messages", "conversation_uuid", uuid, "actor_id", user.ID, "imported", res.Imported, "skipped", res.Skipped)
	return r.SendEnvelope(res)
}

type importConversationReq struct {
	Contact struct {
		ExternalUserID string `json:"external_user_id"`
		FirstName      string `json:"first_name"`
		LastName       string `json:"last_name"`
		Email          string `json:"email"`
	} `json:"contact"`
	Status string `json:"status"`
}

// validateImportConversation trims the request and checks it like the widget's JWT exchange does
// (same limits), with email optional; status defaults to Resolved.
func validateImportConversation(req *importConversationReq) error {
	c := &req.Contact
	c.ExternalUserID = strings.TrimSpace(c.ExternalUserID)
	c.FirstName = strings.TrimSpace(c.FirstName)
	c.LastName = strings.TrimSpace(c.LastName)
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	switch {
	case c.ExternalUserID == "" || len(c.ExternalUserID) > maxExternalUserIDLength:
		return errors.New("contact.external_user_id is required (at most 128 bytes)")
	case c.FirstName == "" || len(c.FirstName) > maxNameLength:
		return errors.New("contact.first_name is required (at most 128 bytes)")
	case len(c.LastName) > maxNameLength:
		return errors.New("contact.last_name is too long")
	case c.Email != "" && (len(c.Email) > maxEmailLength || !stringutil.ValidEmail(c.Email)):
		return errors.New("contact.email is not valid")
	}
	if req.Status == "" {
		req.Status = cmodels.StatusResolved
	}
	if req.Status != cmodels.StatusResolved && req.Status != cmodels.StatusOpen {
		return errors.New("status must be Resolved or Open")
	}
	return nil
}

// handleImportConversation upserts a contact by external_user_id exactly like the widget's JWT
// exchange (resolveOrCreateExternalContact), so the gateway's live messages land on the same
// contact, then returns its newest conversation in the inbox or creates one without a message.
func handleImportConversation(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
		req   importConversationReq
	)
	inboxID, err := strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	if err != nil || inboxID <= 0 {
		return sendImportBadRequest(r, app, errors.New("bad inbox id"))
	}
	ib, err := app.inbox.GetDBRecord(inboxID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if ib.Channel != inbox.ChannelLiveChat || !ib.Enabled {
		return sendImportBadRequest(r, app, errors.New("the inbox must be an enabled live chat inbox"))
	}
	if err := r.Decode(&req, "json"); err != nil {
		return sendImportBadRequest(r, app, errors.New("bad JSON body"))
	}
	if err := validateImportConversation(&req); err != nil {
		return sendImportBadRequest(r, app, err)
	}

	contactID, err := resolveOrCreateExternalContact(app, Claims{
		ExternalUserID: req.Contact.ExternalUserID,
		Email:          req.Contact.Email,
		FirstName:      req.Contact.FirstName,
		LastName:       req.Contact.LastName,
	})
	if err != nil {
		if e, ok := err.(envelope.Error); ok && e.ErrorType == envelope.PermissionError {
			return sendErrorEnvelope(r, err) // blocked contact
		}
		app.lo.Error("error resolving contact for import", "external_user_id", req.Contact.ExternalUserID, "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
	}

	uuid, created, err := app.conversation.CreateImportConversation(contactID, inboxID, req.Status)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	app.lo.Info("import conversation", "conversation_uuid", uuid, "inbox_id", inboxID, "contact_id", contactID, "created", created, "actor_id", auser.ID)
	return r.SendEnvelope(map[string]any{
		"uuid":       uuid,
		"contact_id": contactID,
		"created":    created,
	})
}

func sendImportBadRequest(r *fastglue.Request, app *App, err error) error {
	return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest")+": "+err.Error(), nil, envelope.InputError)
}
