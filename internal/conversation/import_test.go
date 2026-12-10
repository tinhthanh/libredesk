package conversation

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

// Tin nhập về: vào từ khách thì người gửi là khách (received), gửi đi thì là người nhập (sent, không
// bao giờ pending); meta có omni_imported và omni_sender (nhóm), không ghi đè được.
func TestBuildImportRow(t *testing.T) {
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	in := models.ImportMessage{SourceID: "zalo:1", CreatedAt: at, Type: models.MessageIncoming, Content: "<p>Chào</p>", ContentType: models.ContentTypeHTML,
		Sender: &models.ImportSender{ExternalID: "u7", Name: "Lan"}, Meta: map[string]any{"quote": "zalo:0"}}
	row, err := buildImportRow(in, 11, 22)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.MessageStatusReceived || row.SenderType != models.SenderTypeContact || row.SenderID != 11 || row.TextContent != "Chào" || !row.CreatedAt.Equal(at) {
		t.Fatalf("incoming row: %+v", row)
	}
	var meta map[string]any
	if err := json.Unmarshal(row.Meta, &meta); err != nil {
		t.Fatal(err)
	}
	if meta[models.MetaOmniImported] != true || meta["quote"] != "zalo:0" || meta[models.MetaOmniSender].(map[string]any)["name"] != "Lan" {
		t.Fatalf("meta: %v", meta)
	}

	in = models.ImportMessage{SourceID: "zalo:2", CreatedAt: at, Type: models.MessageOutgoing, Content: "Dạ", Meta: map[string]any{models.MetaOmniImported: false}}
	row, err = buildImportRow(in, 11, 22)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.MessageStatusSent || row.SenderType != models.SenderTypeAgent || row.SenderID != 22 || row.ContentType != models.ContentTypeText || row.TextContent != "Dạ" {
		t.Fatalf("outgoing row: %+v", row)
	}
	meta = nil
	json.Unmarshal(row.Meta, &meta)
	if meta[models.MetaOmniImported] != true || meta[models.MetaOmniSender] != nil {
		t.Fatalf("outgoing meta: %v", meta)
	}

	if _, err := buildImportRow(models.ImportMessage{Type: "activity"}, 1, 2); err == nil {
		t.Fatal("activity accepted")
	}
}

// linkRecorder: mediaStore that links media like link-message-media and records the calls.
type linkRecorder struct {
	mediaStore
	calls map[int][]int // message id -> media ids
}

func (l *linkRecorder) LinkMessageMediaTx(tx *sqlx.Tx, messageID int, media []mmodels.Media, _ []string) error {
	for _, m := range media {
		l.calls[messageID] = append(l.calls[messageID], m.ID)
	}
	return nil
}

// Nhập lịch sử: giữ giờ gốc, chống trùng theo source_id, không gửi, không chưa đọc, tin cuối chỉ
// đổi khi tin nhập mới hơn, không đổi trạng thái. Manager không có webhook / automation: một
// hook bị gọi là panic.
func TestImportMessages(t *testing.T) {
	db := testutil.NewDB(t, "conversation_import")
	var q queries
	if err := dbutil.ScanSQLFile("queries.sql", &q, db, efs); err != nil {
		t.Fatal(err)
	}
	lo := logf.New(logf.Opts{})
	media := &linkRecorder{calls: map[int][]int{}}
	m := &Manager{q: q, db: db, lo: &lo, i18n: testutil.NewI18n(t), settingsStore: noSettings{}, mediaStore: media, wsHub: ws.NewHub(&lo, nil)}

	one := func(dst any, query string, args ...any) {
		t.Helper()
		if err := db.QueryRow(query, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	var inboxID, contact, system int
	one(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Zalo acc1', 'livechat') RETURNING id`)
	one(&contact, `INSERT INTO users (type, first_name, last_name, external_user_id) VALUES ('contact', 'Khách', '', 'k1') RETURNING id`)
	one(&system, `INSERT INTO users (type, email, first_name) VALUES ('agent', 'System', 'System') RETURNING id`)

	// The conversation: created without a message, Resolved, idempotent.
	uuid, created, err := m.CreateImportConversation(contact, inboxID, models.StatusResolved)
	if err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	again, created, err := m.CreateImportConversation(contact, inboxID, models.StatusOpen)
	if err != nil || created || again != uuid {
		t.Fatalf("create again: %q %v %v, want %q", again, created, err, uuid)
	}
	var (
		status    string
		lastAt    null.Time
		nMessages int
	)
	one(&status, `SELECT s.name FROM conversations c JOIN conversation_statuses s ON s.id = c.status_id WHERE c.uuid = $1`, uuid)
	one(&lastAt, `SELECT last_message_at FROM conversations WHERE uuid = $1`, uuid)
	one(&nMessages, `SELECT COUNT(*) FROM conversation_messages m JOIN conversations c ON c.id = m.conversation_id WHERE c.uuid = $1`, uuid)
	if status != models.StatusResolved || lastAt.Valid || nMessages != 0 {
		t.Fatalf("new conversation: status %s last_message_at %v messages %d", status, lastAt, nMessages)
	}

	// Nhân viên trả lời trong hội thoại nhập: vòng gửi phải đọc được tin pending (subject không NULL,
	// kẻo cả hàng đợi của phòng khám kẹt ở "Đang gửi").
	var replyConvID int
	one(&replyConvID, `SELECT id FROM conversations WHERE uuid = $1`, uuid)
	if _, err := db.Exec(`INSERT INTO conversation_messages (conversation_id, type, status, content, text_content, content_type, sender_id, sender_type)
		VALUES ($1, 'outgoing', 'pending', 'Dạ', 'Dạ', 'text', $2, 'agent')`, replyConvID, system); err != nil {
		t.Fatal(err)
	}
	var pendingMsgs []models.Message
	if err := q.GetOutgoingPendingMessages.Select(&pendingMsgs, pq.Array([]int{})); err != nil || len(pendingMsgs) != 1 {
		t.Fatalf("pending reply in an imported conversation: %d %v", len(pendingMsgs), err)
	}
	if _, err := db.Exec(`DELETE FROM conversation_messages WHERE conversation_id = $1`, replyConvID); err != nil {
		t.Fatal(err)
	}

	t1 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	t2, t3 := t1.Add(time.Minute), t1.Add(2*time.Minute)
	msgs := []models.ImportMessage{
		{SourceID: "zalo:3", CreatedAt: t3, Type: models.MessageIncoming, Content: "Cảm ơn", ContentType: models.ContentTypeText,
			Sender: &models.ImportSender{ExternalID: "u7", Name: "Lan"}},
		{SourceID: "zalo:1", CreatedAt: t1, Type: models.MessageIncoming, Content: "Chào", ContentType: models.ContentTypeText},
		{SourceID: "zalo:2", CreatedAt: t2, Type: models.MessageOutgoing, Content: "Dạ", ContentType: models.ContentTypeText,
			MediaIDs: []int{42}, Media: []mmodels.Media{{ID: 42, ContentType: "image/png"}}},
		{SourceID: "zalo:2", CreatedAt: t2, Type: models.MessageOutgoing, Content: "Dạ (trùng trong lô)", ContentType: models.ContentTypeText},
	}
	res, err := m.ImportMessages(uuid, system, msgs)
	if err != nil {
		t.Fatal(err)
	}
	if res != (models.ImportResult{Imported: 3, Skipped: 1}) {
		t.Fatalf("first import: %+v", res)
	}

	type row struct {
		Type       string         `db:"type"`
		Status     string         `db:"status"`
		SenderID   int            `db:"sender_id"`
		SenderType string         `db:"sender_type"`
		Private    bool           `db:"private"`
		CreatedAt  time.Time      `db:"created_at"`
		SourceID   string         `db:"source_id"`
		Meta       map[string]any `db:"-"`
		MetaRaw    []byte         `db:"meta"`
		ID         int            `db:"id"`
	}
	var rows []row
	if err := db.Select(&rows, `SELECT m.id, m.type, m.status, m.sender_id, m.sender_type, m.private, m.created_at, m.source_id, m.meta
		FROM conversation_messages m JOIN conversations c ON c.id = m.conversation_id WHERE c.uuid = $1 ORDER BY m.created_at`, uuid); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows: %+v", rows)
	}
	want := []struct {
		src, typ, status, senderType string
		sender                       int
		at                           time.Time
	}{
		{"zalo:1", "incoming", "received", "contact", contact, t1},
		{"zalo:2", "outgoing", "sent", "agent", system, t2},
		{"zalo:3", "incoming", "received", "contact", contact, t3},
	}
	for i, w := range want {
		r := rows[i]
		if r.SourceID != w.src || r.Type != w.typ || r.Status != w.status || r.SenderType != w.senderType || r.SenderID != w.sender || r.Private || !r.CreatedAt.Equal(w.at) {
			t.Fatalf("row %d: %+v, want %+v", i, r, w)
		}
		json.Unmarshal(r.MetaRaw, &rows[i].Meta)
		if rows[i].Meta[models.MetaOmniImported] != true {
			t.Fatalf("row %d meta: %s", i, r.MetaRaw)
		}
	}
	if s, _ := rows[2].Meta[models.MetaOmniSender].(map[string]any); s["external_id"] != "u7" || s["name"] != "Lan" {
		t.Fatalf("group sender meta: %s", rows[2].MetaRaw)
	}
	if ids := media.calls[rows[1].ID]; len(ids) != 1 || ids[0] != 42 || len(media.calls) != 1 {
		t.Fatalf("media links: %v", media.calls)
	}

	// Never sent: the sender worker's query finds nothing, nor does the continuity email's.
	pending, err := m.q.GetOutgoingPendingMessages.Queryx(pq.Array([]int{}))
	if err != nil {
		t.Fatal(err)
	}
	if pending.Next() {
		t.Fatal("an imported message is pending")
	}
	pending.Close()
	var convID int
	one(&convID, `SELECT id FROM conversations WHERE uuid = $1`, uuid)
	unsent, err := m.q.GetUnreadMessages.Queryx(convID, time.Unix(0, 0), 50)
	if err != nil {
		t.Fatal(err)
	}
	if unsent.Next() {
		t.Fatal("an imported message would go out in a continuity email")
	}
	unsent.Close()

	// Never unread for agents.
	var unread bool
	one(&unread, `SELECT `+unreadSQL+` FROM conversations WHERE id = $2`, system, convID)
	if unread {
		t.Fatal("imported messages count as unread")
	}

	// Last message = newest import, status unchanged, created_at moved back to the oldest import.
	var (
		lastMsg, lastSender string
		createdAt           time.Time
	)
	one(&lastMsg, `SELECT last_message FROM conversations WHERE id = $1`, convID)
	one(&lastSender, `SELECT last_message_sender FROM conversations WHERE id = $1`, convID)
	one(&lastAt, `SELECT last_message_at FROM conversations WHERE id = $1`, convID)
	one(&createdAt, `SELECT created_at FROM conversations WHERE id = $1`, convID)
	one(&status, `SELECT s.name FROM conversations c JOIN conversation_statuses s ON s.id = c.status_id WHERE c.id = $1`, convID)
	if lastMsg != "Cảm ơn" || lastSender != "contact" || !lastAt.Time.Equal(t3) || !createdAt.Equal(t1) || status != models.StatusResolved {
		t.Fatalf("conversation: %q %s %v created %v status %s", lastMsg, lastSender, lastAt, createdAt, status)
	}

	// Re-run with one older message: the three are skipped, the last message stays.
	t0 := t1.Add(-time.Hour)
	res, err = m.ImportMessages(uuid, system, append(msgs[:3:3], models.ImportMessage{SourceID: "zalo:0", CreatedAt: t0, Type: models.MessageOutgoing, Content: "Cũ"}))
	if err != nil {
		t.Fatal(err)
	}
	if res != (models.ImportResult{Imported: 1, Skipped: 3}) {
		t.Fatalf("re-run: %+v", res)
	}
	one(&lastMsg, `SELECT last_message FROM conversations WHERE id = $1`, convID)
	one(&createdAt, `SELECT created_at FROM conversations WHERE id = $1`, convID)
	if lastMsg != "Cảm ơn" || !createdAt.Equal(t0) {
		t.Fatalf("after re-run: last %q created %v", lastMsg, createdAt)
	}

	// A conversation with a live message newer than the import keeps its last message, its
	// created_at (not created for an import) and its status.
	var live string
	one(&live, `INSERT INTO conversations (contact_id, inbox_id, status_id, last_message, last_message_at, last_message_sender)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE name = 'Open'), 'live', now(), 'contact') RETURNING uuid`, contact, inboxID)
	var liveCreated time.Time
	one(&liveCreated, `SELECT created_at FROM conversations WHERE uuid = $1`, live)
	res, err = m.ImportMessages(live, system, msgs[:3])
	if err != nil || res.Imported != 3 {
		t.Fatalf("import into live conversation: %+v %v", res, err)
	}
	var liveAfter time.Time
	one(&lastMsg, `SELECT last_message FROM conversations WHERE uuid = $1`, live)
	one(&liveAfter, `SELECT created_at FROM conversations WHERE uuid = $1`, live)
	one(&status, `SELECT s.name FROM conversations c JOIN conversation_statuses s ON s.id = c.status_id WHERE c.uuid = $1`, live)
	if lastMsg != "live" || !liveAfter.Equal(liveCreated) || status != models.StatusOpen {
		t.Fatalf("live conversation changed: %q %v %s", lastMsg, liveAfter, status)
	}

	// Unknown conversation.
	_, err = m.ImportMessages("00000000-0000-0000-0000-000000000000", system, msgs[:1])
	if e, ok := err.(envelope.Error); !ok || e.ErrorType != envelope.NotFoundError {
		t.Fatalf("unknown conversation: %v", err)
	}
}
