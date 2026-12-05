package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// omi: ghi chú về khách trong khung thông tin của hộp thư VetGo, theo hội thoại. Các route
// /contacts/{id}/notes chỉ kiểm quyền chung (đoán id là đọc được ghi chú khách của chi nhánh khác);
// ở đây nhân viên chỉ chạm được khách của hội thoại mình được xem (enforceConversationAccess), với
// quyền conversations:* sẵn có của vai trò chi nhánh.

// maxContactNoteRunes: độ dài tối đa một ghi chú.
const maxContactNoteRunes = 2000

// conversationContact returns the conversation if the agent can access it.
func conversationContact(r *fastglue.Request) (*App, amodels.User, *cmodels.Conversation, error) {
	app := r.Context.(*App)
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return app, auser, nil, err
	}
	conv, err := enforceConversationAccess(app, r.RequestCtx.UserValue("uuid").(string), user)
	return app, auser, conv, err
}

// handleGetConversationContactNotes returns the notes about the conversation's contact.
func handleGetConversationContactNotes(r *fastglue.Request) error {
	app, _, conv, err := conversationContact(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	notes, err := app.user.GetNotes(conv.ContactID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(notes)
}

// handleCreateConversationContactNote adds a note about the conversation's contact.
func handleCreateConversationContactNote(r *fastglue.Request) error {
	app, auser, conv, err := conversationContact(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	var req createContactNoteReq
	if err := r.Decode(&req, "json"); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil))
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.Ts("globals.messages.empty", "name", "note"), nil, envelope.InputError)
	}
	if utf8.RuneCountInString(note) > maxContactNoteRunes {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Ghi chú dài quá 2000 ký tự.", nil, envelope.InputError)
	}
	n, err := app.user.CreateNote(conv.ContactID, auser.ID, note)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if n, err = app.user.GetNote(n.ID); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(n)
}

// handleDeleteConversationContactNote deletes one of the agent's own notes about the conversation's
// contact (admins: any note of that contact).
func handleDeleteConversationContactNote(r *fastglue.Request) error {
	app, auser, conv, err := conversationContact(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	noteID, _ := strconv.Atoi(r.RequestCtx.UserValue("note_id").(string))
	if noteID <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}
	note, err := app.user.GetNote(noteID)
	if err != nil || note.ContactID != conv.ContactID {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.NotFoundError)
	}
	agent, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if note.UserID != auser.ID && !agent.HasAdminRole() {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("errors.canOnlyDeleteOwnNote"), nil, envelope.PermissionError)
	}
	if err := app.user.DeleteNote(noteID, conv.ContactID); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}

// maxNicknameRunes: độ dài tối đa tên gợi nhớ.
const maxNicknameRunes = 60

type contactNicknameReq struct {
	Nickname string `json:"nickname"`
}

// handleSetContactNickname sets ("" clears) the nickname of the conversation's contact, shared by the
// clinic's agents (like a Zalo nickname). The gateway never touches it.
func handleSetContactNickname(r *fastglue.Request) error {
	app, _, conv, err := conversationContact(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	var req contactNicknameReq
	if err := r.Decode(&req, "json"); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil))
	}
	nickname := strings.Join(strings.Fields(req.Nickname), " ")
	if utf8.RuneCountInString(nickname) > maxNicknameRunes {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Tên gợi nhớ dài quá 60 ký tự.", nil, envelope.InputError)
	}
	if err := app.conversation.SetContactNickname(conv.UUID, nickname); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]string{"nickname": nickname})
}

type contactCustomerReq struct {
	CustomerID *string `json:"customer_id"`
}

// customerIDPattern: the app's customer id. VetGo uses the phone as typed (foreign numbers "+8210…", "(090)…") or a
// generated id; it is only stored and compared, so anything printable up to cmodels.CustomerIDMaxRunes characters.
var customerIDPattern = regexp.MustCompile(fmt.Sprintf(`^[^\x00-\x1f\x7f]{1,%d}$`, cmodels.CustomerIDMaxRunes))

// handleSetContactCustomer links (null unlinks) the conversation's contact to the app's customer, stored in the
// contact's custom attributes. The app's quick message then finds the customer's conversations on every channel
// (filter omi_customer), including Messenger / Fanpage, which have no phone number.
func handleSetContactCustomer(r *fastglue.Request) error {
	app, _, conv, err := conversationContact(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	var req contactCustomerReq
	if err := r.Decode(&req, "json"); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil))
	}
	var value any
	if req.CustomerID != nil {
		id := strings.TrimSpace(*req.CustomerID)
		if !customerIDPattern.MatchString(id) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Mã khách không hợp lệ.", nil, envelope.InputError)
		}
		value = id
	}
	if err := app.user.SaveCustomAttributes(conv.ContactID, map[string]any{cmodels.CustomerAttribute: value}, false); err != nil {
		return sendErrorEnvelope(r, err)
	}
	// Other agents (and the app's quick message window) with one of the contact's conversations open see the link.
	app.conversation.BroadcastContactUpdate(conv.ContactID, map[string]any{"custom_attributes": map[string]any{cmodels.CustomerAttribute: value}})
	return r.SendEnvelope(map[string]any{"customer_id": value})
}

type customerTypingReq struct {
	IsTyping bool `json:"is_typing"`
}

// handleCustomerTyping lets the omnichannel gateway relay "customer is typing" from a chat bot
// (Zalo / Facebook) to the agents' WebSocket clients, so the inbox list shows it like Zalo /
// Messenger. Not exposed through omi-api: only the gateway (System user) calls it.
func handleCustomerTyping(r *fastglue.Request) error {
	app, _, conv, err := conversationContact(r)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	var req customerTypingReq
	if err := r.Decode(&req, "json"); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil))
	}
	app.conversation.BroadcastTypingToConversation(conv.UUID, req.IsTyping, false)
	return r.SendEnvelope(true)
}
