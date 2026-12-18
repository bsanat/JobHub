package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"jobhub-ai/backend/internal/candidates"
)

type fakeModel struct {
	answer string
	err    error
	user   string
	pdf    []byte
}

func (f *fakeModel) Answer(_ context.Context, _, user string, pdf []byte, _ map[string]any) (string, error) {
	f.user, f.pdf = user, pdf
	return f.answer, f.err
}

type fakeLimits struct{ used, released int }

func (f *fakeLimits) Take(_ context.Context, _ string, perUser, _ int, _ time.Time) (int, error) {
	if f.used >= perUser {
		return 0, ErrUserLimit
	}
	f.used++
	return perUser - f.used, nil
}

func (f *fakeLimits) Release(context.Context, string, time.Time) error {
	f.released++
	f.used--
	return nil
}

func request() Request {
	return Request{
		Profile: candidates.Profile{FullName: "Айгерим Секретова", Phone: "+77001234567", DesiredPosition: "Data analyst",
			WorkExperience: []candidates.WorkExperience{{Company: "Kaspi", Position: "Analyst"}}},
		Jobs:     []Job{{ID: "a", Title: "Аналитик данных", Company: "Halyk"}, {ID: "b", Title: "Курьер", Company: "Wolt"}},
		Language: "ru",
	}
}

const goodAnswer = `{"summary":"Хороший профиль.","strengths":["SQL"],"missing_skills":["Power BI"],
 "matches":[{"job":1,"reason":"Подходит"},{"job":1,"reason":"дубль"},{"job":9,"reason":"нет такой"}],
 "suggestions":[
  {"field":"about","experience":3,"title":"О себе","reason":"Короче","value":"  Аналитик с опытом в Kaspi.  "},
  {"field":"experience_achievements","experience":0,"title":"Достижения","reason":"Цифры","value":"Сократил отчёт с 2 дней до 2 часов"},
  {"field":"experience_description","experience":5,"title":"Нет записи","reason":"x","value":"y"},
  {"field":"full_name","experience":-1,"title":"Имя","reason":"x","value":"y"},
  {"field":"add_skill","experience":-1,"title":"Навык","reason":"x","value":"` + "Очень длинный навык, который точно не поместится в ограничение в шестьдесят символов" + `"},
  {"field":"desired_position","experience":-1,"title":"Должность","reason":"x","value":""}
 ]}`

func TestReviewKeepsOnlyValidMatchesAndSuggestions(t *testing.T) {
	model, limits := &fakeModel{answer: goodAnswer}, &fakeLimits{}
	s := &Service{Model: model, Limits: limits, PerUser: 3, PerSite: 10}
	got, err := s.Review(context.Background(), "u1", request())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Matches) != 1 || got.Matches[0].Job.ID != "a" {
		t.Fatalf("matches = %+v", got.Matches)
	}
	if len(got.Suggestions) != 2 {
		t.Fatalf("suggestions = %+v", got.Suggestions)
	}
	if a := got.Suggestions[0]; a.Field != FieldAbout || a.Experience != -1 || a.Value != "Аналитик с опытом в Kaspi." {
		t.Fatalf("about suggestion = %+v", a)
	}
	if b := got.Suggestions[1]; b.Field != FieldExperienceAchievements || b.Experience != 0 {
		t.Fatalf("achievements suggestion = %+v", b)
	}
	if got.Remaining != 2 || limits.released != 0 {
		t.Fatalf("remaining = %d, released = %d", got.Remaining, limits.released)
	}
}

func TestPromptLeavesOutContactsAndCarriesInstruction(t *testing.T) {
	model := &fakeModel{answer: goodAnswer}
	req := request()
	req.Instruction = "сделай короче"
	req.ResumePDF = []byte("%PDF-1.4")
	s := &Service{Model: model, Limits: &fakeLimits{}, PerUser: 3, PerSite: 10}
	if _, err := s.Review(context.Background(), "u1", req); err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"Секретова", "+77001234567"} {
		if strings.Contains(model.user, private) {
			t.Fatalf("prompt leaks %q", private)
		}
	}
	for _, want := range []string{"<instruction>\nсделай короче", "[2] Курьер | Wolt", "attached PDF"} {
		if !strings.Contains(model.user, want) {
			t.Fatalf("prompt misses %q:\n%s", want, model.user)
		}
	}
	if string(model.pdf) != "%PDF-1.4" {
		t.Fatal("resume PDF was not passed to the model")
	}
}

func TestFailedCallGivesTheRequestBack(t *testing.T) {
	for _, model := range []*fakeModel{{err: errors.New("network")}, {answer: "not json"}, {err: ErrRefused}} {
		limits := &fakeLimits{}
		s := &Service{Model: model, Limits: limits, PerUser: 3, PerSite: 10}
		if _, err := s.Review(context.Background(), "u1", request()); err == nil {
			t.Fatal("want error")
		}
		if limits.released != 1 || limits.used != 0 {
			t.Fatalf("released = %d, used = %d", limits.released, limits.used)
		}
	}
}

func TestLimitAndConfiguration(t *testing.T) {
	if _, err := (&Service{}).Review(context.Background(), "u1", request()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
	s := &Service{Model: &fakeModel{answer: goodAnswer}, Limits: &fakeLimits{}, PerUser: 1, PerSite: 10}
	if _, err := s.Review(context.Background(), "u1", request()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Review(context.Background(), "u1", request()); !errors.Is(err, ErrUserLimit) {
		t.Fatalf("err = %v", err)
	}
}

func TestDayFollowsAlmatyMidnight(t *testing.T) {
	late := time.Date(2026, 12, 18, 19, 30, 0, 0, time.UTC) // 00:30 on the 19th in Almaty
	if got := day(late).Format("2006-01-02"); got != "2026-12-19" {
		t.Fatalf("day = %s", got)
	}
}

type pickyModel struct{ calls []int }

func (m *pickyModel) Answer(_ context.Context, _, user string, pdf []byte, _ map[string]any) (string, error) {
	m.calls = append(m.calls, len(pdf))
	if len(pdf) > 0 {
		return "", ErrBadFile
	}
	if !strings.Contains(user, "has not uploaded a PDF") {
		return "", errors.New("prompt still mentions the PDF")
	}
	return goodAnswer, nil
}

func TestBrokenPDFFallsBackToProfile(t *testing.T) {
	model := &pickyModel{}
	req := request()
	req.ResumePDF = []byte("%PDF-broken")
	s := &Service{Model: model, Limits: &fakeLimits{}, PerUser: 3, PerSite: 10}
	if _, err := s.Review(context.Background(), "u1", req); err != nil {
		t.Fatal(err)
	}
	if len(model.calls) != 2 || model.calls[0] == 0 || model.calls[1] != 0 {
		t.Fatalf("calls = %v", model.calls)
	}
}
