package conversation

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx/types"
	"github.com/zerodha/logf"
)

// noSettings: settingsStore không có gì (múi giờ rỗng).
type noSettings struct{}

func (noSettings) GetAppRootURL() (string, error)                    { return "", nil }
func (noSettings) GetByPrefix(prefix string) (types.JSONText, error) { return nil, nil }
func (noSettings) Get(key string) (types.JSONText, error)            { return types.JSONText(`""`), nil }

// listWorld: agent thuộc team T1. c1 của T1, c2 của T2, c3 giao cho agent, c4 không team, không người.
// Agent được nhắc tới trong cả bốn hội thoại.
type listWorld struct {
	m              *Manager
	agent, t1, t2  int
	c1, c2, c3, c4 int
}

func newListWorld(t *testing.T) *listWorld {
	t.Helper()
	db := testutil.NewDB(t, "conversation_list_access")
	var q queries
	if err := dbutil.ScanSQLFile("queries.sql", &q, db, efs); err != nil {
		t.Fatal(err)
	}
	lo := logf.New(logf.Opts{})
	w := &listWorld{m: &Manager{q: q, db: db, lo: &lo, i18n: testutil.NewI18n(t), settingsStore: noSettings{}}}
	one := func(dst *int, query string, args ...any) {
		t.Helper()
		if err := db.QueryRow(query, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	var inbox, contact, other, open int
	one(&inbox, `INSERT INTO inboxes (name, channel) VALUES ('Zalo acc2', 'livechat') RETURNING id`)
	one(&contact, `INSERT INTO users (type, first_name, last_name, external_user_id) VALUES ('contact', 'Khách', '', 'k1') RETURNING id`)
	one(&w.agent, `INSERT INTO users (type, email, first_name) VALUES ('agent', 'a@acme.test', 'A') RETURNING id`)
	one(&other, `INSERT INTO users (type, email, first_name) VALUES ('agent', 'b@acme.test', 'B') RETURNING id`)
	one(&w.t1, `INSERT INTO teams (name, conversation_assignment_type, timezone) VALUES ('branch:B1', 'Manual', 'UTC') RETURNING id`)
	one(&w.t2, `INSERT INTO teams (name, conversation_assignment_type, timezone) VALUES ('branch:B2', 'Manual', 'UTC') RETURNING id`)
	db.MustExec(`INSERT INTO team_members (user_id, team_id) VALUES ($1, $2)`, w.agent, w.t1)
	one(&open, `SELECT id FROM conversation_statuses WHERE name = 'Open'`)
	conv := func(dst *int, team, user any) {
		one(dst, `INSERT INTO conversations (contact_id, inbox_id, status_id, assigned_team_id, assigned_user_id, last_message_at)
			VALUES ($1, $2, $3, $4, $5, now()) RETURNING id`, contact, inbox, open, team, user)
		var msg int
		one(&msg, `INSERT INTO conversation_messages (type, status, conversation_id, content, sender_id, sender_type, private)
			VALUES ('outgoing', 'sent', $1, '@A', $2, 'agent', true) RETURNING id`, *dst, other)
		db.MustExec(`INSERT INTO conversation_mentions (conversation_id, message_id, mentioned_user_id, mentioned_by_user_id) VALUES ($1, $2, $3, $4)`,
			*dst, msg, w.agent, other)
	}
	conv(&w.c1, w.t1, nil)
	conv(&w.c2, w.t2, nil)
	conv(&w.c3, nil, w.agent)
	conv(&w.c4, nil, nil)
	return w
}

// idsOf: hàm lấy id (đã sắp) từ kết quả danh sách, dừng test nếu lỗi.
func idsOf(t *testing.T) func([]models.ConversationListItem, error) []int {
	return func(items []models.ConversationListItem, err error) []int {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]int, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
		}
		slices.Sort(ids)
		return ids
	}
}

// Agent không có team: danh sách theo team trả rỗng, không lỗi SQL IN ().
func TestConversationListNoTeams(t *testing.T) {
	w := newListWorld(t)
	listIDs := idsOf(t)
	got := listIDs(w.m.GetViewConversationsList(w.agent, w.agent, nil,
		[]string{models.TeamAllConversations}, "", "", "", 1, 50))
	if len(got) != 0 {
		t.Fatalf("team all without teams: %v", got)
	}
	got = listIDs(w.m.GetViewConversationsList(w.agent, w.agent, []int{},
		[]string{models.TeamUnassignedConversations, models.AssignedConversations}, "", "", "", 1, 50))
	if !slices.Equal(got, []int{w.c3}) {
		t.Fatalf("assigned + team inbox without teams: %v", got)
	}
}

// "Được nhắc tới" chỉ trả hội thoại người gọi xem được.
func TestMentionedConversationsFilteredByAccess(t *testing.T) {
	w := newListWorld(t)
	listIDs := idsOf(t)
	branchAgent := []string{models.AssignedConversations, models.TeamAllConversations}
	got := listIDs(w.m.GetMentionedConversationsList(w.agent, []int{w.t1}, branchAgent, "", "", "", 1, 50))
	if !slices.Equal(got, []int{w.c1, w.c3}) {
		t.Fatalf("branch agent: %v, want %v", got, []int{w.c1, w.c3})
	}
	// read_all: mọi hội thoại có nhắc tới, như trước.
	got = listIDs(w.m.GetMentionedConversationsList(w.agent, []int{w.t1}, []string{models.AllConversations}, "", "", "", 1, 50))
	if !slices.Equal(got, []int{w.c1, w.c2, w.c3, w.c4}) {
		t.Fatalf("read_all: %v", got)
	}
	// Không quyền xem nào: rỗng, không phải mọi lần nhắc.
	got = listIDs(w.m.GetMentionedConversationsList(w.agent, []int{w.t1}, nil, "", "", "", 1, 50))
	if len(got) != 0 {
		t.Fatalf("no access: %v", got)
	}
	// Không team: chỉ hội thoại được giao.
	got = listIDs(w.m.GetMentionedConversationsList(w.agent, nil, branchAgent, "", "", "", 1, 50))
	if !slices.Equal(got, []int{w.c3}) {
		t.Fatalf("no teams: %v", got)
	}
}

// Lọc "Chưa đọc" (omni_unread): theo last_seen_at của agent đang xem, như unread_message_count.
func TestConversationListUnreadFilter(t *testing.T) {
	w := newListWorld(t)
	listIDs := idsOf(t)
	seen := func(conv int, at string) {
		w.m.db.MustExec(`INSERT INTO conversation_last_seen (conversation_id, user_id, last_seen_at) VALUES ($1, $2, `+at+`)`, conv, w.agent)
	}
	// Mỗi hội thoại một tin của khách lúc now(); tin nhân viên (kể cả ghi chú) không tính là chưa đọc.
	for _, c := range []int{w.c1, w.c2, w.c3, w.c4} {
		w.m.db.MustExec(`INSERT INTO conversation_messages (type, status, conversation_id, content, sender_id, sender_type, private)
			SELECT 'incoming', 'received', id, 'hi', contact_id, 'contact', false FROM conversations WHERE id = $1`, c)
	}
	seen(w.c1, "now() + interval '1 hour'")
	seen(w.c3, "now() - interval '1 hour'")
	// c1 đã đọc; nhân viên trả lời sau lần xem: vẫn đã đọc.
	w.m.db.MustExec(`INSERT INTO conversation_messages (type, status, conversation_id, content, sender_id, sender_type, private, created_at)
		VALUES ('outgoing', 'sent', $1, 'dạ', $2, 'agent', false, now() + interval '2 hours')`, w.c1, w.agent)
	all := []string{models.AllConversations}
	got := listIDs(w.m.GetViewConversationsList(w.agent, w.agent, nil, all, "", "",
		`[{"model":"conversations","field":"omni_unread","operator":"set","value":""}]`, 1, 50))
	if !slices.Equal(got, []int{w.c2, w.c3, w.c4}) {
		t.Fatalf("unread: %v, want %v", got, []int{w.c2, w.c3, w.c4})
	}
	got = listIDs(w.m.GetViewConversationsList(w.agent, w.agent, nil, all, "", "",
		`[{"model":"conversations","field":"omni_unread","operator":"not set","value":""}]`, 1, 50))
	if !slices.Equal(got, []int{w.c1}) {
		t.Fatalf("read: %v", got)
	}
	items, err := w.m.GetViewConversationsList(w.agent, w.agent, nil, all, "", "", "", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		want := 1
		if it.ID == w.c1 {
			want = 0
		}
		if it.UnreadMessageCount != want {
			t.Fatalf("unread count of %d: %d, want %d", it.ID, it.UnreadMessageCount, want)
		}
	}
	if err := w.m.ValidateListFilters(`[{"model":"conversations","field":"omni_unread","operator":"equals","value":"1"}]`); err == nil {
		t.Fatal("equals must be rejected")
	}
}

// Tìm hội thoại (omni_search) trên mọi hội thoại xem được: tên, tên gợi nhớ, số điện thoại của khách, tin cuối;
// không phân biệt hoa thường; ký tự % _ được tìm đúng nghĩa đen.
func TestConversationListSearchFilter(t *testing.T) {
	w := newListWorld(t)
	listIDs := idsOf(t)
	var lan int
	if err := w.m.db.QueryRow(`INSERT INTO users (type, first_name, last_name, external_user_id, phone_number, omni_nickname)
		VALUES ('contact', 'Lan', 'Nguyễn', 'k2', '0909123456', 'Chị Lan Milo') RETURNING id`).Scan(&lan); err != nil {
		t.Fatal(err)
	}
	w.m.db.MustExec(`UPDATE conversations SET contact_id = $1 WHERE id = $2`, lan, w.c1)
	w.m.db.MustExec(`UPDATE conversations SET last_message = 'Hẹn tái khám thứ 7' WHERE id = $1`, w.c2)
	all := []string{models.AllConversations}
	search := func(text string) []int {
		t.Helper()
		f := `[{"model":"conversations","field":"omni_search","operator":"contains","value":` + strconv.Quote(text) + `}]`
		return listIDs(w.m.GetViewConversationsList(w.agent, w.agent, nil, all, "", "", f, 1, 50))
	}
	for text, want := range map[string][]int{
		"lan nguyễn": {w.c1},
		"MILO":       {w.c1},
		"0909123":    {w.c1},
		"tái khám":   {w.c2},
		"nguyen":     {w.c1},
		"LAN NGUYEN": {w.c1},
		"tai kham":   {w.c2},
		"khach":      {w.c2, w.c3, w.c4},
		"khách":      {w.c2, w.c3, w.c4},
		"%":          nil,
		"zzz":        nil,
	} {
		if got := search(text); !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Fatalf("search %q: %v, want %v", text, got, want)
		}
	}
	// Chỉ trong hội thoại người gọi xem được (agent chỉ thấy hội thoại được giao: c3).
	f := `[{"model":"conversations","field":"omni_search","operator":"contains","value":"khách"}]`
	if got := listIDs(w.m.GetViewConversationsList(w.agent, w.agent, nil, []string{models.AssignedConversations}, "", "", f, 1, 50)); !slices.Equal(got, []int{w.c3}) {
		t.Fatalf("assigned only: %v", got)
	}
	if err := w.m.ValidateListFilters(`[{"model":"conversations","field":"omni_search","operator":"equals","value":"x"}]`); err == nil {
		t.Fatal("equals must be rejected")
	}
}

// Hội thoại của một khách của app (omi_customer, custom_attributes.vetgo_customer_id): quick message tìm được cả
// hội thoại Messenger / Fanpage không có số điện thoại. Chỉ equals, giá trị rỗng / quá dài bị từ chối.
func TestConversationListCustomerFilter(t *testing.T) {
	w := newListWorld(t)
	listIDs := idsOf(t)
	var linked int
	if err := w.m.db.QueryRow(`INSERT INTO users (type, first_name, last_name, external_user_id, custom_attributes)
		VALUES ('contact', 'Lan', 'Messenger', 'fb:k3', '{"vetgo_customer_id":"0900000777","other":"x"}') RETURNING id`).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	w.m.db.MustExec(`UPDATE conversations SET contact_id = $1 WHERE id IN ($2, $3)`, linked, w.c1, w.c2)
	all := []string{models.AllConversations}
	byCustomer := func(id string) []int {
		t.Helper()
		f := `[{"model":"conversations","field":"omi_customer","operator":"equals","value":` + strconv.Quote(id) + `}]`
		return listIDs(w.m.GetViewConversationsList(w.agent, w.agent, nil, all, "", "", f, 1, 50))
	}
	if got := byCustomer("0900000777"); !slices.Equal(got, []int{w.c1, w.c2}) && !slices.Equal(got, []int{w.c2, w.c1}) {
		t.Fatalf("linked: %v", got)
	}
	if got := byCustomer("0900000778"); len(got) != 0 {
		t.Fatalf("other customer: %v", got)
	}
	// Ids the link endpoint accepts are found too: a foreign phone, and the longest id.
	long := strings.Repeat("k", models.CustomerIDMaxRunes)
	w.m.db.MustExec(`UPDATE users SET custom_attributes = jsonb_build_object('vetgo_customer_id', $2::text) WHERE id = $1`, linked, "+821012345678")
	if got := byCustomer("+821012345678"); len(got) != 2 {
		t.Fatalf("foreign phone: %v", got)
	}
	w.m.db.MustExec(`UPDATE users SET custom_attributes = jsonb_build_object('vetgo_customer_id', $2::text) WHERE id = $1`, linked, long)
	if got := byCustomer(long); len(got) != 2 {
		t.Fatalf("longest id: %v", got)
	}
	for _, bad := range []string{
		`[{"model":"conversations","field":"omi_customer","operator":"contains","value":"0900"}]`,
		`[{"model":"conversations","field":"omi_customer","operator":"equals","value":" "}]`,
		`[{"model":"conversations","field":"omi_customer","operator":"equals","value":"` + strings.Repeat("9", models.CustomerIDMaxRunes+1) + `"}]`,
	} {
		if err := w.m.ValidateListFilters(bad); err == nil {
			t.Fatalf("must be rejected: %s", bad)
		}
	}
}
