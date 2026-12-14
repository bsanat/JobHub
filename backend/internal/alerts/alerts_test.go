package alerts

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"jobhub-ai/backend/internal/growth"
	"jobhub-ai/backend/internal/providers/telegram"
)

type fakeStore struct {
	alerts    []growth.Alert
	jobs      map[string][]growth.AlertJob
	activated map[string]int64
	sent      []string
}

func (f *fakeStore) ActivateTelegram(_ context.Context, code string, chat int64) (growth.Alert, error) {
	if code != "good" {
		return growth.Alert{}, growth.ErrNotFound
	}
	f.activated[code] = chat
	return growth.Alert{Query: "аналитик", CityID: "almaty", Language: "ru"}, nil
}
func (f *fakeStore) UnsubscribeChat(context.Context, int64) (int64, error) { return 1, nil }
func (f *fakeStore) DueAlerts(context.Context, time.Duration, int) ([]growth.Alert, error) {
	return f.alerts, nil
}
func (f *fakeStore) NewJobsFor(_ context.Context, a growth.Alert, _ time.Time, _ int) ([]growth.AlertJob, int, error) {
	return f.jobs[a.ID], len(f.jobs[a.ID]), nil
}
func (f *fakeStore) MarkSent(_ context.Context, id string, _ time.Time) error {
	f.sent = append(f.sent, id)
	return nil
}

type fakeBot struct{ messages map[int64][]string }

func (b *fakeBot) GetUpdates(context.Context, int64) ([]telegram.Update, error) { return nil, nil }
func (b *fakeBot) SendHTMLMessageAndReturnID(_ context.Context, chat int64, text string) (int64, error) {
	b.messages[chat] = append(b.messages[chat], text)
	return 1, nil
}

func newWorker(store *fakeStore, bot *fakeBot, hour int) *Worker {
	return &Worker{Store: store, Bot: bot, BaseURL: "https://jobhub.kz", Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), SendHour: 9,
		Now: func() time.Time { return time.Date(2026, 12, 13, hour-5, 0, 0, 0, time.UTC) }}
}

func TestStartBindsChat(t *testing.T) {
	store, bot := &fakeStore{activated: map[string]int64{}}, &fakeBot{messages: map[int64][]string{}}
	w := newWorker(store, bot, 10)
	w.HandleMessage(context.Background(), telegram.DirectMessage{ChatID: 42, Text: "/start good"})
	w.HandleMessage(context.Background(), telegram.DirectMessage{ChatID: 7, Text: "/start stale"})
	if store.activated["good"] != 42 || !strings.Contains(bot.messages[42][0], "аналитик · Алматы") || !strings.Contains(bot.messages[7][0], "устарела") {
		t.Fatalf("activated=%v messages=%v", store.activated, bot.messages)
	}
}

func TestSendDueOnlyWithNewJobsAndAfterHour(t *testing.T) {
	store := &fakeStore{
		alerts: []growth.Alert{{ID: "a1", Channel: "telegram", TelegramChatID: 42, Query: "аналитик", Language: "ru"}, {ID: "a2", Channel: "telegram", TelegramChatID: 43, Language: "ru"}},
		jobs:   map[string][]growth.AlertJob{"a1": {{ID: "j1", Title: "Аналитик <BI>", Company: "Kaspi.kz", CityID: "almaty"}}},
	}
	bot := &fakeBot{messages: map[int64][]string{}}
	if n, _ := newWorker(store, bot, 8).SendDue(context.Background()); n != 0 || len(store.sent) != 0 {
		t.Fatal("sent before the morning hour")
	}
	n, err := newWorker(store, bot, 9).SendDue(context.Background())
	if err != nil || n != 1 || len(bot.messages[43]) != 0 || len(store.sent) != 2 {
		t.Fatalf("n=%d err=%v messages=%v sent=%v", n, err, bot.messages, store.sent)
	}
	msg := bot.messages[42][0]
	if !strings.Contains(msg, "1 новая вакансия: аналитик") || !strings.Contains(msg, "Аналитик &lt;BI&gt;") || !strings.Contains(msg, "https://jobhub.kz/jobs/j1?utm_source=jobhub_alert") {
		t.Fatal(msg)
	}
}

func TestPlural(t *testing.T) {
	for n, want := range map[int]string{1: "1 вакансия", 3: "3 вакансии", 5: "5 вакансий", 11: "11 вакансий", 22: "22 вакансии"} {
		if got := Plural(n, "вакансия", "вакансии", "вакансий"); got != want {
			t.Errorf("%d: %s", n, got)
		}
	}
}

func TestEmailDigestHasUnsubscribe(t *testing.T) {
	a := growth.Alert{Language: "ru", UnsubscribeToken: "tok"}
	_, body := EmailDigest(a, "все вакансии", []growth.AlertJob{{ID: "j1", Title: "Кассир"}}, 1, func(id, ch string) string { return "u/" + id }, "https://jobhub.kz")
	if !strings.Contains(body, "https://jobhub.kz/alerts/unsubscribe?token=tok") {
		t.Fatal(body)
	}
}
