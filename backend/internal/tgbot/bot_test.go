package tgbot

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"jobhub-ai/backend/internal/providers/telegram"
)

type memStore struct {
	subs map[int64]Subscriber
	jobs []Job
}

func (m *memStore) Register(_ context.Context, s Subscriber) (Subscriber, error) {
	old, ok := m.subs[s.ChatID]
	if ok {
		s.Categories, s.CityID, s.LastNotifiedAt = old.Categories, old.CityID, old.LastNotifiedAt
	}
	s.Status = "active"
	m.subs[s.ChatID] = s
	return s, nil
}
func (m *memStore) Get(_ context.Context, id int64) (Subscriber, error) {
	s, ok := m.subs[id]
	if !ok {
		return s, ErrNotFound
	}
	return s, nil
}
func (m *memStore) ToggleCategory(_ context.Context, id int64, key string) (Subscriber, error) {
	s := m.subs[id]
	if i := slices.Index(s.Categories, key); i >= 0 {
		s.Categories = slices.Delete(s.Categories, i, i+1)
	} else {
		s.Categories = append(s.Categories, key)
	}
	m.subs[id] = s
	return s, nil
}
func (m *memStore) ClearCategories(_ context.Context, id int64) (Subscriber, error) {
	s := m.subs[id]
	s.Categories = nil
	m.subs[id] = s
	return s, nil
}
func (m *memStore) SetCity(_ context.Context, id int64, city string) (Subscriber, error) {
	s := m.subs[id]
	s.CityID = city
	m.subs[id] = s
	return s, nil
}
func (m *memStore) Stop(_ context.Context, id int64) (bool, error) {
	s, ok := m.subs[id]
	if !ok || s.Status != "active" {
		return false, nil
	}
	s.Status = "stopped"
	m.subs[id] = s
	return true, nil
}
func (m *memStore) Active(context.Context) ([]Subscriber, error) {
	var out []Subscriber
	for _, s := range m.subs {
		if s.Status == "active" {
			out = append(out, s)
		}
	}
	return out, nil
}
func (m *memStore) NewJobs(_ context.Context, after, until time.Time, _ int) ([]Job, error) {
	var out []Job
	for _, j := range m.jobs {
		if j.FirstSeenAt.After(after) && !j.FirstSeenAt.After(until) {
			out = append(out, j)
		}
	}
	return out, nil
}
func (m *memStore) MarkNotified(_ context.Context, id int64, at time.Time) error {
	s := m.subs[id]
	s.LastNotifiedAt = at
	m.subs[id] = s
	return nil
}

type sent struct {
	chat int64
	text string
	rows [][]telegram.Button
}

type fakeTelegram struct {
	sent, edited []sent
	forbidden    map[int64]bool
}

func (f *fakeTelegram) SendKeyboard(_ context.Context, chat int64, text string, rows [][]telegram.Button) (int64, error) {
	if f.forbidden[chat] {
		return 0, &telegram.APIError{Category: "TELEGRAM_FORBIDDEN"}
	}
	f.sent = append(f.sent, sent{chat, text, rows})
	return int64(len(f.sent)), nil
}
func (f *fakeTelegram) EditKeyboard(_ context.Context, chat, _ int64, text string, rows [][]telegram.Button) error {
	f.edited = append(f.edited, sent{chat, text, rows})
	return nil
}
func (f *fakeTelegram) AnswerButton(context.Context, string, string) error { return nil }

func update(t *testing.T, raw string) telegram.Update {
	t.Helper()
	var u telegram.Update
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	return u
}

func text(chat int64, body string) string {
	return `{"update_id":1,"message":{"message_id":5,"text":"` + body + `","chat":{"id":` + itoa(chat) + `,"type":"private"},"from":{"id":` + itoa(chat) + `,"language_code":"ru","first_name":"Айдос","username":"aidos"}}}`
}

func press(chat int64, data string) string {
	return `{"update_id":2,"callback_query":{"id":"q1","data":"` + data + `","from":{"id":` + itoa(chat) + `,"language_code":"ru"},"message":{"message_id":7,"chat":{"id":` + itoa(chat) + `,"type":"private"}}}}`
}

func itoa(v int64) string { b, _ := json.Marshal(v); return string(b) }

func newBot(store *memStore, tg *fakeTelegram, now time.Time) *Bot {
	return &Bot{Store: store, Telegram: tg, BaseURL: "https://jobhub.kz", ChannelURL: "https://t.me/jobhub_kz", GroupURL: "https://t.me/jobhub_chat",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return now }}
}

func TestRegistrationFlow(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	store := &memStore{subs: map[int64]Subscriber{}, jobs: []Job{
		{ID: "a", Title: "Backend Developer", Company: "Kaspi.kz", CityID: "almaty", FirstSeenAt: now.Add(-time.Hour)},
		{ID: "b", Title: "Бухгалтер", Company: "Halyk", CityID: "almaty", FirstSeenAt: now.Add(-time.Hour)},
		{ID: "c", Title: "Frontend Developer", Company: "Kolesa", CityID: "astana", FirstSeenAt: now.Add(-time.Hour)},
	}}
	tg := &fakeTelegram{}
	bot := newBot(store, tg, now)
	ctx := context.Background()

	bot.Handle(ctx, update(t, text(42, "/start")))
	if len(tg.sent) != 1 || !strings.Contains(tg.sent[0].text, "Айдос") {
		t.Fatalf("welcome = %+v", tg.sent)
	}
	if got := tg.sent[0].rows[0]; len(got) != 2 || got[0].URL != "https://t.me/jobhub_kz" || got[1].URL != "https://t.me/jobhub_chat" {
		t.Fatalf("channel and group buttons = %+v", got)
	}
	bot.Handle(ctx, update(t, press(42, "cats")))
	bot.Handle(ctx, update(t, press(42, "c:it")))
	if !strings.HasPrefix(tg.edited[len(tg.edited)-1].rows[0][0].Text, "✅") {
		t.Fatal("IT should be ticked")
	}
	bot.Handle(ctx, update(t, press(42, "c:done")))
	bot.Handle(ctx, update(t, press(42, "city:almaty")))
	s := store.subs[42]
	if !slices.Equal(s.Categories, []string{"it"}) || s.CityID != "almaty" {
		t.Fatalf("subscriber = %+v", s)
	}
	last := tg.sent[len(tg.sent)-1].text
	if !strings.Contains(last, "Backend Developer") || strings.Contains(last, "Бухгалтер") || strings.Contains(last, "Frontend") {
		t.Fatalf("latest jobs should be IT in Almaty only: %s", last)
	}
}

func TestNotifySendsOnlyNewMatchingJobs(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	store := &memStore{subs: map[int64]Subscriber{
		1: {ChatID: 1, Language: "ru", Categories: []string{"it"}, Status: "active", LastNotifiedAt: now.Add(-2 * time.Hour)},
		2: {ChatID: 2, Language: "kk", Status: "active", LastNotifiedAt: now.Add(-2 * time.Hour)},
		3: {ChatID: 3, Language: "ru", Status: "active", LastNotifiedAt: now.Add(-2 * time.Hour)},
	}, jobs: []Job{
		{ID: "old", Title: "Old Developer", FirstSeenAt: now.Add(-3 * time.Hour)},
		{ID: "new", Title: "Go Developer <senior>", Company: "Kaspi", FirstSeenAt: now.Add(-time.Hour)},
		{ID: "chef", Title: "Повар", FirstSeenAt: now.Add(-time.Hour)},
	}}
	tg := &fakeTelegram{forbidden: map[int64]bool{3: true}}
	bot := newBot(store, tg, now)
	n, err := bot.Notify(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("Notify = %d, %v", n, err)
	}
	for _, m := range tg.sent {
		if strings.Contains(m.text, "Old Developer") {
			t.Fatal("already-notified job sent again")
		}
		if m.chat == 1 && (strings.Contains(m.text, "Повар") || !strings.Contains(m.text, "Go Developer &lt;senior&gt;")) {
			t.Fatalf("IT subscriber got %s", m.text)
		}
		if m.chat == 2 && !strings.Contains(m.text, "Повар") {
			t.Fatal("all-categories subscriber should get everything")
		}
	}
	if store.subs[3].Status != "stopped" {
		t.Fatal("a person who blocked the bot is stopped")
	}
	if !store.subs[1].LastNotifiedAt.Equal(now) {
		t.Fatal("round time is remembered")
	}
	if n, _ := bot.Notify(context.Background()); n != 0 {
		t.Fatal("second round sends nothing new")
	}
}

func TestStopAndUnknownCommands(t *testing.T) {
	store := &memStore{subs: map[int64]Subscriber{}}
	tg := &fakeTelegram{}
	bot := newBot(store, tg, time.Now())
	ctx := context.Background()
	bot.Handle(ctx, update(t, text(9, "/categories")))
	if !strings.Contains(tg.sent[0].text, "/start") {
		t.Fatal("unregistered person is asked to /start")
	}
	bot.Handle(ctx, update(t, text(9, "/start")))
	bot.Handle(ctx, update(t, text(9, "/stop")))
	if store.subs[9].Status != "stopped" {
		t.Fatal("/stop stops")
	}
	bot.Handle(ctx, update(t, text(9, "hello")))
	if !strings.Contains(tg.sent[len(tg.sent)-1].text, "/categories") {
		t.Fatal("unknown text gets help")
	}
	bot.Handle(ctx, update(t, press(9, "c:it")))
	if len(store.subs[9].Categories) != 0 {
		t.Fatal("stopped person cannot change categories")
	}
}
