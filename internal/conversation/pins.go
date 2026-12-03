package conversation

import (
	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
)

// MaxPins: conversations one agent can pin (Zalo allows 5, Messenger 3; a clinic desk follows more).
const MaxPins = 20

// PinnedUUIDs returns the conversations the agent pinned, last pinned first (omi).
func (c *Manager) PinnedUUIDs(userID int) ([]string, error) {
	uuids := make([]string, 0)
	if err := c.q.GetPinnedConversations.Select(&uuids, userID); err != nil {
		c.lo.Error("error fetching pinned conversations", "user_id", userID, "error", err)
		return nil, envelope.NewError(envelope.GeneralError, c.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return uuids, nil
}

// PinnedListItems returns the list items of the given pinned conversations, in order; ones that no
// longer exist are skipped.
func (c *Manager) PinnedListItems(uuids []string) []models.ConversationListItem {
	out := make([]models.ConversationListItem, 0, len(uuids))
	for _, uuid := range uuids {
		if item, err := c.GetConversationListItem(uuid); err == nil {
			out = append(out, item)
		}
	}
	return out
}

// Pin pins a conversation for the agent; false when the agent already has MaxPins pins.
func (c *Manager) Pin(uuid string, userID int) (bool, error) {
	res, err := c.q.PinConversation.Exec(userID, uuid, MaxPins)
	if err != nil {
		c.lo.Error("error pinning conversation", "user_id", userID, "conversation_uuid", uuid, "error", err)
		return false, envelope.NewError(envelope.GeneralError, c.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Already pinned is fine; full is not.
		var pinned bool
		if err := c.q.IsConversationPinned.Get(&pinned, userID, uuid); err == nil && pinned {
			return true, nil
		}
		return false, nil
	}
	return true, nil
}

// Unpin removes the agent's pin.
func (c *Manager) Unpin(uuid string, userID int) error {
	if _, err := c.q.UnpinConversation.Exec(userID, uuid); err != nil {
		c.lo.Error("error unpinning conversation", "user_id", userID, "conversation_uuid", uuid, "error", err)
		return envelope.NewError(envelope.GeneralError, c.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}

// SetContactNickname sets ("" clears) the nickname of the conversation's contact (omi).
func (c *Manager) SetContactNickname(uuid, nickname string) error {
	if _, err := c.q.SetContactNickname.Exec(uuid, nickname); err != nil {
		c.lo.Error("error setting contact nickname", "conversation_uuid", uuid, "error", err)
		return envelope.NewError(envelope.GeneralError, c.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}
