package ws

import (
	"encoding/json"
	"testing"

	"github.com/abhinavxd/libredesk/internal/ws/models"
	"github.com/zerodha/logf"
)

func TestRemoveClient(t *testing.T) {
	newHubWith := func(n int) (*Hub, []*Client) {
		lo := logf.New(logf.Opts{})
		h := NewHub(&lo, nil)
		clients := make([]*Client, n)
		for i := range clients {
			clients[i] = &Client{ID: 7, Hub: h}
			h.AddClient(clients[i])
		}
		return h, clients
	}

	for n := 1; n <= 4; n++ {
		for remove := 0; remove < n; remove++ {
			h, clients := newHubWith(n)
			h.RemoveClient(clients[remove])

			got := h.clients[7]
			if len(got) != n-1 {
				t.Fatalf("n=%d remove=%d: want len %d, got %d", n, remove, n-1, len(got))
			}
			if n-1 == 0 {
				if _, ok := h.clients[7]; ok {
					t.Fatalf("n=%d remove=%d: expected map entry deleted", n, remove)
				}
				continue
			}
			// Order preserved and the removed client is gone.
			want := append(append([]*Client{}, clients[:remove]...), clients[remove+1:]...)
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("n=%d remove=%d: order changed at %d", n, remove, i)
				}
			}
			// The slot past the new length must not still reference the removed client.
			full := got[:len(got)+1]
			if full[len(got)] != nil {
				t.Fatalf("n=%d remove=%d: stale pointer left in hidden slot", n, remove)
			}
		}
	}
}

func TestRemoveClientUnknown(t *testing.T) {
	lo := logf.New(logf.Opts{})
	h := NewHub(&lo, nil)
	a := &Client{ID: 1, Hub: h}
	h.AddClient(a)
	h.RemoveClient(&Client{ID: 1, Hub: h})
	if len(h.clients[1]) != 1 || h.clients[1][0] != a {
		t.Fatalf("removing an unregistered client must not change the slice: %v", h.clients[1])
	}
}

// "X đang trả lời…": chỉ nhân viên khác đang theo dõi hội thoại nhận, không phải chính người gõ (kể cả tab khác của họ)
// hay người không theo dõi hội thoại đó.
func TestBroadcastAgentTyping(t *testing.T) {
	lo := logf.New(logf.Opts{})
	h := NewHub(&lo, nil)
	mk := func(id int) *Client {
		c := &Client{ID: id, Hub: h, Send: make(chan models.WSMessage, 4)}
		h.AddClient(c)
		return c
	}
	sender, senderTab, colleague, other := mk(7), mk(7), mk(8), mk(9)
	h.SubscribeOpenConv(sender, "conv-1")
	h.SubscribeListReplace(senderTab, []string{"conv-1"})
	h.SubscribeListReplace(colleague, []string{"conv-1", "conv-2"})
	h.SubscribeListReplace(other, []string{"conv-2"})

	h.BroadcastAgentTyping("conv-1", 7, models.TypingMessage{ConversationUUID: "conv-1", IsTyping: true, IsPrivateMessage: true})

	if len(sender.Send) != 0 || len(senderTab.Send) != 0 || len(other.Send) != 0 {
		t.Fatalf("sent to wrong clients: sender=%d tab=%d other=%d", len(sender.Send), len(senderTab.Send), len(other.Send))
	}
	if len(colleague.Send) != 1 {
		t.Fatalf("colleague got %d messages", len(colleague.Send))
	}
	var msg struct {
		Type string `json:"type"`
		Data struct {
			ConversationUUID string `json:"conversation_uuid"`
			UserID           int    `json:"user_id"`
			IsTyping         bool   `json:"is_typing"`
			IsPrivate        bool   `json:"is_private"`
		} `json:"data"`
	}
	if err := json.Unmarshal((<-colleague.Send).Data, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Type != "agent_typing" || msg.Data.ConversationUUID != "conv-1" || msg.Data.UserID != 7 || !msg.Data.IsTyping || !msg.Data.IsPrivate {
		t.Fatalf("message %+v", msg)
	}
}
