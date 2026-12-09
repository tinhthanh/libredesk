package main

import (
	"strings"
	"testing"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
)

var importNow = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func okImportMsg() importMessageReq {
	return importMessageReq{
		SourceID:  "zalo:123",
		CreatedAt: "2026-12-01T08:30:00+07:00",
		Type:      "incoming",
		Content:   "Chào phòng khám",
	}
}

func TestValidateImportMessagesOK(t *testing.T) {
	out := okImportMsg()
	out.Type = "outgoing"
	out.ContentType = "html"
	out.Content = "<p>Dạ</p>"
	out.MediaIDs = []int{4, 4, 5}
	in := okImportMsg()
	in.Sender = &cmodels.ImportSender{ExternalID: " u1 ", Name: "Lan", AvatarURL: "https://zalo.example/a.jpg"}
	in.Meta = map[string]any{"quote": map[string]any{"source_id": "zalo:1"}}

	msgs, err := validateImportMessages(importMessagesReq{Messages: []importMessageReq{in, out}}, importNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := msgs[0].CreatedAt; !got.Equal(time.Date(2026, 12, 1, 1, 30, 0, 0, time.UTC)) {
		t.Fatalf("created_at %v", got)
	}
	if msgs[0].ContentType != cmodels.ContentTypeText {
		t.Fatalf("content_type defaults to text, got %q", msgs[0].ContentType)
	}
	if msgs[0].Sender == nil || msgs[0].Sender.ExternalID != "u1" || msgs[0].Meta["quote"] == nil {
		t.Fatalf("sender / meta not kept: %+v", msgs[0])
	}
	if len(msgs[1].MediaIDs) != 2 || msgs[1].ContentType != cmodels.ContentTypeHTML {
		t.Fatalf("media ids deduped, html kept: %+v", msgs[1])
	}
}

func TestValidateImportMessagesRejects(t *testing.T) {
	cases := map[string]func(m *importMessageReq){
		"no source_id":         func(m *importMessageReq) { m.SourceID = "" },
		"source_id no channel": func(m *importMessageReq) { m.SourceID = "123" },
		"source_id email id":   func(m *importMessageReq) { m.SourceID = "CAF123@mail.gmail.com" },
		"source_id spaces":     func(m *importMessageReq) { m.SourceID = "zalo:1 2" },
		"no created_at":        func(m *importMessageReq) { m.CreatedAt = "" },
		"zero created_at":      func(m *importMessageReq) { m.CreatedAt = "0001-01-01T00:00:00Z" },
		"unix zero":            func(m *importMessageReq) { m.CreatedAt = "1970-01-01T00:00:00Z" },
		"not rfc3339":          func(m *importMessageReq) { m.CreatedAt = "2026-12-01 08:30" },
		"future":               func(m *importMessageReq) { m.CreatedAt = importNow.Add(10 * time.Minute).Format(time.RFC3339) },
		"bad type":             func(m *importMessageReq) { m.Type = "activity" },
		"bad content_type":     func(m *importMessageReq) { m.ContentType = "markdown" },
		"empty":                func(m *importMessageReq) { m.Content = "  " },
		"too long":             func(m *importMessageReq) { m.Content = strings.Repeat("a", maxImportContentBytes+1) },
		"bad media id":         func(m *importMessageReq) { m.MediaIDs = []int{0} },
		"too many media":       func(m *importMessageReq) { m.MediaIDs = make([]int, maxImportMediaPerMessage+1) },
		"avatar javascript":    func(m *importMessageReq) { m.Sender = &cmodels.ImportSender{AvatarURL: "javascript:alert(1)"} },
		"sender name too long": func(m *importMessageReq) { m.Sender = &cmodels.ImportSender{Name: strings.Repeat("a", 256)} },
		"meta omni_imported":   func(m *importMessageReq) { m.Meta = map[string]any{"omni_imported": false} },
		"meta omni_sender":     func(m *importMessageReq) { m.Meta = map[string]any{"omni_sender": "x"} },
		"meta is_csat":         func(m *importMessageReq) { m.Meta = map[string]any{"is_csat": true} },
		"meta csat_uuid":       func(m *importMessageReq) { m.Meta = map[string]any{"csat_uuid": "x"} },
		"meta continuity":      func(m *importMessageReq) { m.Meta = map[string]any{"continuity_email": true} },
		"meta too large":       func(m *importMessageReq) { m.Meta = map[string]any{"x": strings.Repeat("a", maxImportMetaBytes)} },
	}
	for name, mutate := range cases {
		m := okImportMsg()
		mutate(&m)
		if _, err := validateImportMessages(importMessagesReq{Messages: []importMessageReq{m}}, importNow); err == nil {
			t.Errorf("%s: accepted", name)
		} else if !strings.HasPrefix(err.Error(), "messages[0]: ") {
			t.Errorf("%s: error does not name the message: %v", name, err)
		}
	}
}

func TestValidateImportMessagesEdges(t *testing.T) {
	// A small clock skew is fine; media alone is fine; an all-empty sender is dropped.
	m := okImportMsg()
	m.CreatedAt = importNow.Add(time.Minute).Format(time.RFC3339)
	m.Content = ""
	m.MediaIDs = []int{9}
	m.Sender = &cmodels.ImportSender{Name: "  "}
	msgs, err := validateImportMessages(importMessagesReq{Messages: []importMessageReq{m}}, importNow)
	if err != nil {
		t.Fatal(err)
	}
	if msgs[0].Sender != nil {
		t.Fatalf("empty sender kept: %+v", msgs[0].Sender)
	}

	// The cap: 500 is fine, 501 is not; none is fine.
	many := make([]importMessageReq, maxImportMessages+1)
	for i := range many {
		many[i] = okImportMsg()
	}
	if _, err := validateImportMessages(importMessagesReq{Messages: many[:maxImportMessages]}, importNow); err != nil {
		t.Fatalf("500 messages: %v", err)
	}
	if _, err := validateImportMessages(importMessagesReq{Messages: many}, importNow); err == nil {
		t.Fatal("501 messages accepted")
	}
	if msgs, err := validateImportMessages(importMessagesReq{}, importNow); err != nil || len(msgs) != 0 {
		t.Fatalf("no messages: %v %v", msgs, err)
	}
}

func TestAttachImportMedia(t *testing.T) {
	msgs := []cmodels.ImportMessage{{MediaIDs: []int{1, 2}}, {MediaIDs: []int{2, 3}}}
	// 3 is not allowed (linked elsewhere or another agent's upload): left out. 2 goes to the first message only.
	attachImportMedia(msgs, []mmodels.Media{{ID: 1}, {ID: 2}})
	if len(msgs[0].Media) != 2 || len(msgs[1].Media) != 0 {
		t.Fatalf("media: %+v / %+v", msgs[0].Media, msgs[1].Media)
	}
}

func TestValidateImportConversation(t *testing.T) {
	var req importConversationReq
	req.Contact.ExternalUserID = " zalo:acc1:u1 "
	req.Contact.FirstName = "👥 Nhóm chó mèo"
	req.Contact.Email = " U1@Example.COM "
	if err := validateImportConversation(&req); err != nil {
		t.Fatal(err)
	}
	if req.Status != cmodels.StatusResolved || req.Contact.ExternalUserID != "zalo:acc1:u1" || req.Contact.Email != "u1@example.com" {
		t.Fatalf("normalized: %+v", req)
	}

	bad := map[string]func(r *importConversationReq){
		"no external id": func(r *importConversationReq) { r.Contact.ExternalUserID = "" },
		"long external":  func(r *importConversationReq) { r.Contact.ExternalUserID = strings.Repeat("x", 129) },
		"no first name":  func(r *importConversationReq) { r.Contact.FirstName = "" },
		"bad email":      func(r *importConversationReq) { r.Contact.Email = "nope" },
		"bad status":     func(r *importConversationReq) { r.Status = "Snoozed" },
	}
	for name, mutate := range bad {
		r := importConversationReq{Status: "Open"}
		r.Contact.ExternalUserID, r.Contact.FirstName = "k1", "Khách"
		mutate(&r)
		if err := validateImportConversation(&r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	ok := importConversationReq{Status: "Open"}
	ok.Contact.ExternalUserID, ok.Contact.FirstName = "k1", "Khách"
	if err := validateImportConversation(&ok); err != nil || ok.Status != "Open" {
		t.Fatalf("Open, no email: %v %q", err, ok.Status)
	}
}
