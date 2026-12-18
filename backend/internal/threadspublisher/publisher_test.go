package threadspublisher

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var testLinks = Links{SiteURL: "https://jobhub.example", ChannelURL: "https://t.me/jobhub_channel"}

func TestFormatPostHasVacancyAndReplyHasLinks(t *testing.T) {
	v := Vacancy{
		ID: "job-1", Title: "Backend-разработчик (Go)", Company: "Kaspi.kz", Location: "г. Алматы",
		WorkMode: "hybrid", SalaryMin: "800000.00", SalaryCurrency: "KZT", SalaryVisible: true,
		Description: "Требования:\nопыт Go от 3 лет\nPostgreSQL",
	}
	post := FormatPost(v, testLinks)
	if FormatAttachment(v) != "Требования:\nопыт Go от 3 лет\nPostgreSQL" {
		t.Fatalf("attachment = %q", FormatAttachment(v))
	}
	for _, want := range []string{
		"🚀 Backend-разработчик (Go)\n📍 Қала: Алматы\n🏢 Компания: Kaspi.kz\n🕒 Формат: гибрид\n💰 Жалақы: от 800 000 ₸",
		"Негізгі талаптар:\nОпыт Go от 3 лет;\nPostgreSQL.",
		"#JobHubKZ #Вакансия #Алматы\nТЕЛЕГРАМ КАНАЛДА КӨБІРЕК ВАКАНСИЯ\nhttps://t.me/jobhub_channel",
	} {
		if !strings.Contains(post, want) {
			t.Fatalf("post misses %q:\n%s", want, post)
		}
	}
	reply := FormatReply(v, testLinks)
	for _, want := range []string{"Подробнее и отклик: https://jobhub.example/jobs/job-1", "Подпишитесь", "https://t.me/jobhub_channel"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("reply misses %q:\n%s", want, reply)
		}
	}
	if strings.Contains(reply, "Все вакансии") {
		t.Fatalf("reply still lists all vacancies:\n%s", reply)
	}
}

func TestFormatPostOrdersSectionsAsParagraphs(t *testing.T) {
	text := FormatPost(Vacancy{ID: "1", Title: "Кладовщик", Description: "## Условия\n- График 2/2\n## Требования:\n- Знание 1С\n## Обязанности:\n- Приём товара\n- Инвентаризация"}, Links{})
	want := "🚀 Кладовщик\n\nНегізгі талаптар:\nЗнание 1С.\n\nМіндеттері:\nПриём товара;\nИнвентаризация.\n\nКомпания ұсынады:\nГрафик 2/2.\n\n#JobHubKZ #Вакансия"
	if text != want {
		t.Fatalf("got:\n%s\nwant:\n%s", text, want)
	}
}

func TestFormatPostSplitsOneLineDescription(t *testing.T) {
	text := FormatPost(Vacancy{ID: "1", Title: "Оператор", Description: "Мы ждем от тебя Любовь к общению; Грамотная речь; Гибкость. Будет преимуществом Опыт в продажах."}, testLinks)
	for _, want := range []string{"Негізгі талаптар:\nЛюбовь к общению;\nГрамотная речь;\nГибкость.", "Артықшылық болады:\nОпыт в продажах."} {
		if !strings.Contains(text, want) {
			t.Fatalf("post misses %q:\n%s", want, text)
		}
	}
}

func TestFormatPostHidesSalaryWhenNotVisible(t *testing.T) {
	text := FormatPost(Vacancy{ID: "1", Title: "Кассир", SalaryRaw: "300 000", SalaryVisible: false}, testLinks)
	if strings.Contains(text, "💰") {
		t.Fatalf("hidden salary shown:\n%s", text)
	}
}

func TestFormatPostFitsThreadsLimit(t *testing.T) {
	text := FormatPost(Vacancy{
		ID: "job-2", Title: strings.Repeat("Очень длинное название вакансии ", 20),
		Company: strings.Repeat("Компания ", 20), Location: strings.Repeat("Город ", 20),
		SalaryRaw: strings.Repeat("9", 80), SalaryVisible: true, Description: strings.Repeat("Обязанности и требования. ", 100),
	}, testLinks)
	if Length(text) > MaxPostLength || !strings.HasSuffix(text, testLinks.ChannelURL) {
		t.Fatalf("post is %d long, limit %d:\n%s", Length(text), MaxPostLength, text)
	}
}

func TestLengthCountsEmojiBytes(t *testing.T) {
	if got := Length("💼a"); got != 5 {
		t.Fatalf("Length = %d, want 5", got)
	}
	if got := Length("Ая"); got != 2 {
		t.Fatalf("Length = %d, want 2", got)
	}
}

type fakeStore struct {
	queue      []Vacancy
	sent       map[string]string
	failed     map[string]string
	released   []string
	token      string
	refreshed  time.Time
	hasToken   bool
	savedToken string
}

func (s *fakeStore) Claim(context.Context) (*Vacancy, error) {
	if len(s.queue) == 0 {
		return nil, nil
	}
	v := s.queue[0]
	s.queue = s.queue[1:]
	return &v, nil
}
func (s *fakeStore) MarkSent(_ context.Context, id, media string) error {
	s.sent[id] = media
	return nil
}
func (s *fakeStore) MarkFailed(_ context.Context, id, code string) error {
	s.failed[id] = code
	return nil
}
func (s *fakeStore) Release(_ context.Context, id string) error {
	s.released = append(s.released, id)
	return nil
}
func (s *fakeStore) Token(context.Context) (string, time.Time, bool, error) {
	return s.token, s.refreshed, s.hasToken, nil
}
func (s *fakeStore) SaveToken(_ context.Context, token string, _ time.Duration) error {
	s.savedToken, s.token, s.hasToken = token, token, true
	return nil
}

type fakeAPI struct {
	valid      map[string]bool
	createErr  error
	publishErr error
	posts      []Post
	refreshes  int
}

func (a *fakeAPI) Me(_ context.Context, token string) (Profile, error) {
	if !a.valid[token] {
		return Profile{}, ErrTokenInvalid
	}
	return Profile{ID: "42", Username: "jobhub"}, nil
}
func (a *fakeAPI) CreateContainer(_ context.Context, _, _ string, post Post) (string, error) {
	if a.createErr != nil {
		return "", a.createErr
	}
	a.posts = append(a.posts, post)
	return "c1", nil
}
func (a *fakeAPI) Publish(context.Context, string, string, string) (string, error) {
	if a.publishErr != nil {
		return "", a.publishErr
	}
	return "m1", nil
}
func (a *fakeAPI) Refresh(context.Context, string) (string, time.Duration, error) {
	a.refreshes++
	a.valid["fresh"] = true
	return "fresh", 60 * 24 * time.Hour, nil
}

func newTestPublisher(api *fakeAPI, store *fakeStore, env string) *Publisher {
	return &Publisher{
		API: api, Store: store,
		Config: Config{Links: testLinks, TopicTag: "Вакансии", Batch: 2, EnvToken: env},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) },
		Sleep:  func(context.Context, time.Duration) error { return nil },
	}
}

func newFakeStore(jobs ...string) *fakeStore {
	s := &fakeStore{sent: map[string]string{}, failed: map[string]string{}}
	for _, id := range jobs {
		s.queue = append(s.queue, Vacancy{ID: id, Title: "Вакансия " + id})
	}
	return s
}

func TestRunOnceSeedsTokenAndPostsBatch(t *testing.T) {
	api := &fakeAPI{valid: map[string]bool{"env": true}}
	store := newFakeStore("a", "b", "c")
	res, err := newTestPublisher(api, store, "env").RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Sent != 2 || len(store.sent) != 2 || store.savedToken != "env" {
		t.Fatalf("res=%+v sent=%v saved=%q", res, store.sent, store.savedToken)
	}
	if len(api.posts) != 4 || api.posts[0].TopicTag != "Вакансии" || api.posts[1].ReplyTo != "m1" ||
		!strings.Contains(api.posts[1].Text, "https://jobhub.example/jobs/a") {
		t.Fatalf("posts = %+v", api.posts)
	}
}

func TestRunOnceRefreshesOldStoredToken(t *testing.T) {
	api := &fakeAPI{valid: map[string]bool{"old": true}}
	store := newFakeStore("a")
	store.token, store.hasToken = "old", true
	store.refreshed = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := newTestPublisher(api, store, "").RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if api.refreshes != 1 || store.savedToken != "fresh" {
		t.Fatalf("refreshes=%d saved=%q", api.refreshes, store.savedToken)
	}
}

func TestRunOnceKeepsRecentToken(t *testing.T) {
	api := &fakeAPI{valid: map[string]bool{"old": true}}
	store := newFakeStore()
	store.token, store.hasToken = "old", true
	store.refreshed = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	if _, err := newTestPublisher(api, store, "").RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if api.refreshes != 0 {
		t.Fatalf("refreshed a one-day-old token")
	}
}

func TestRunOnceFallsBackToNewEnvToken(t *testing.T) {
	api := &fakeAPI{valid: map[string]bool{"new": true}}
	store := newFakeStore("a")
	store.token, store.hasToken = "revoked", true
	store.refreshed = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	if _, err := newTestPublisher(api, store, "new").RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.savedToken != "new" || len(store.sent) != 1 {
		t.Fatalf("saved=%q sent=%v", store.savedToken, store.sent)
	}
}

func TestRunOnceRecordsRefusedPost(t *testing.T) {
	api := &fakeAPI{valid: map[string]bool{"env": true}, createErr: &APIError{Status: 400, Code: 100, Message: "bad text"}}
	store := newFakeStore("a")
	res, err := newTestPublisher(api, store, "env").RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 || store.failed["a"] == "" {
		t.Fatalf("res=%+v failed=%v", res, store.failed)
	}
}

func TestRunOnceKeepsClaimWhenPublishOutcomeUnknown(t *testing.T) {
	api := &fakeAPI{valid: map[string]bool{"env": true}, publishErr: errors.New("threads api request failed")}
	store := newFakeStore("a")
	res, err := newTestPublisher(api, store, "env").RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Unknown != 1 || len(store.failed) != 0 || len(store.released) != 0 {
		t.Fatalf("res=%+v failed=%v released=%v", res, store.failed, store.released)
	}
}

func TestRunOnceStopsOnInvalidToken(t *testing.T) {
	api := &fakeAPI{valid: map[string]bool{}}
	store := newFakeStore("a")
	if _, err := newTestPublisher(api, store, "env").RunOnce(context.Background()); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestClientSendsTextPostAndHidesToken(t *testing.T) {
	var gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotPath, gotBody = r.URL.Path, r.PostForm.Encode()
		if r.URL.Path == "/v1.0/42/threads_publish" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid OAuth access token","code":190}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"c9"}`))
	}))
	defer srv.Close()
	client := &Client{HTTP: srv.Client(), BaseURL: srv.URL}
	id, err := client.CreateContainer(context.Background(), "secret-token", "42", Post{Text: "Привет", Link: "https://jobhub.example/jobs/1", TopicTag: "Вакансии"})
	if err != nil || id != "c9" || gotPath != "/v1.0/42/threads" {
		t.Fatalf("id=%q err=%v path=%q", id, err, gotPath)
	}
	for _, want := range []string{"media_type=TEXT", "link_attachment=", "topic_tag=", "text="} {
		if !strings.Contains(gotBody, want) {
			t.Fatalf("body misses %q: %s", want, gotBody)
		}
	}
	_, err = client.Publish(context.Background(), "secret-token", "42", "c9")
	if !errors.Is(err, ErrTokenInvalid) || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("err = %v", err)
	}
}

func TestClientNetworkErrorHidesToken(t *testing.T) {
	client := &Client{HTTP: &http.Client{Timeout: time.Second}, BaseURL: "http://127.0.0.1:1"}
	_, err := client.Me(context.Background(), "secret-token")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("err = %v", err)
	}
}
