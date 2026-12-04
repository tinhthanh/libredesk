package search

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/zerodha/logf"
)

// "Tìm tin nhắn" trong một hội thoại: không phân biệt hoa thường, dấu tiếng Việt; % _ tìm đúng nghĩa đen; chỉ hội
// thoại đó; không tin hoạt động.
func TestConversationMessagesIgnoresDiacritics(t *testing.T) {
	db := testutil.NewDB(t, "search_conversation_messages")
	lo := logf.New(logf.Opts{})
	m, err := New(Opts{DB: db, Lo: &lo, I18n: testutil.NewI18n(t)})
	if err != nil {
		t.Fatal(err)
	}
	one := func(query string, args ...any) (id int) {
		t.Helper()
		if err := db.QueryRow(query, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return id
	}
	inbox := one(`INSERT INTO inboxes (name, channel) VALUES ('Zalo shop1', 'livechat') RETURNING id`)
	contact := one(`INSERT INTO users (type, first_name, last_name, external_user_id) VALUES ('contact', 'Khách', '', 'k1') RETURNING id`)
	open := one(`SELECT id FROM conversation_statuses WHERE name = 'Open'`)
	conv := func() (id int, uuid string) {
		if err := db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, status_id, last_message_at) VALUES ($1, $2, $3, now()) RETURNING id, uuid`,
			contact, inbox, open).Scan(&id, &uuid); err != nil {
			t.Fatal(err)
		}
		return id, uuid
	}
	c1, u1 := conv()
	c2, _ := conv()
	msg := func(conv int, typ, text string) {
		db.MustExec(`INSERT INTO conversation_messages (type, status, conversation_id, content, text_content, sender_id, sender_type, private)
			VALUES ($1, 'received', $2, $3, $3, $4, 'contact', false)`, typ, conv, text, contact)
	}
	msg(c1, "incoming", "Bé nhà em BỎ ĂN từ hôm qua")
	msg(c1, "incoming", "Giảm 50% phí khám")
	msg(c1, "activity", "bo an (hoạt động)")
	msg(c2, "incoming", "bỏ ăn ở hội thoại khác")
	count := func(q string) int {
		t.Helper()
		res, err := m.ConversationMessages(u1, q)
		if err != nil {
			t.Fatal(err)
		}
		return len(res)
	}
	for q, want := range map[string]int{"bo an": 1, "BỎ ĂN": 1, "be nha em": 1, "50%": 1, "5_%": 0, "zzz": 0} {
		if got := count(q); got != want {
			t.Errorf("search %q: %d results, want %d", q, got, want)
		}
	}
}
