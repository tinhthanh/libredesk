package main

import (
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/zerodha/fastglue"
)

// omi: ghim hội thoại lên đầu danh sách, theo từng nhân viên (như Zalo, Messenger).

// handleGetPinnedConversations returns the list items of the agent's pinned conversations they can
// still access, last pinned first.
func handleGetPinnedConversations(r *fastglue.Request) error {
	app := r.Context.(*App)
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	uuids, err := app.conversation.PinnedUUIDs(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	allowed, err := app.conversation.FilterAuthorizedListUUIDs(auser.ID, uuids)
	if err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	set := uuidSet(allowed)
	ordered := make([]string, 0, len(allowed))
	for _, u := range uuids {
		if _, ok := set[u]; ok {
			ordered = append(ordered, u)
		}
	}
	return r.SendEnvelope(app.conversation.PinnedListItems(ordered))
}

// handlePinConversation pins a conversation the agent can access.
func handlePinConversation(r *fastglue.Request) error {
	app := r.Context.(*App)
	uuid := r.RequestCtx.UserValue("uuid").(string)
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if _, err := enforceConversationAccess(app, uuid, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	ok, err := app.conversation.Pin(uuid, auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !ok {
		return sendErrorEnvelope(r, envelope.NewError(envelope.InputError, "Chỉ ghim được tối đa 20 hội thoại.", nil))
	}
	return r.SendEnvelope(true)
}

// handleUnpinConversation removes the agent's own pin (no access check: it only touches their row).
func handleUnpinConversation(r *fastglue.Request) error {
	app := r.Context.(*App)
	uuid := r.RequestCtx.UserValue("uuid").(string)
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	if err := app.conversation.Unpin(uuid, auser.ID); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}
