package assistant

import (
	"errors"
	"strings"
	"testing"

	"jobhub-ai/backend/internal/candidates"
)

const goodResumeAnswer = `{
 "verdict": "Резюме перечисляет обязанности без результатов.",
 "score": 140,
 "parts": [
  {"section": "Контакты", "text": "Тел: +7 700 000 00 00, email: asan@example.com", "status": "remove", "issue": "", "fix": ""},
  {"section": "Контакты", "text": "asan@mail.kz", "status": "ok", "issue": "", "fix": ""},
  {"section": "Опыт", "text": "Делал отчёты", "status": "weak", "issue": "Нет результата", "fix": "Готовил еженедельные отчёты для отдела продаж"},
  {"section": "Личное", "text": "Женат, двое детей", "status": "remove", "issue": "Не нужно работодателю", "fix": "лишнее"},
  {"section": "Навыки", "text": "SQL, Excel", "status": "ok", "issue": "x", "fix": "y"},
  {"section": "Опыт", "text": "Пусто", "status": "weak", "issue": "Нет", "fix": ""},
  {"section": "Опыт", "text": "Что-то", "status": "great", "issue": "", "fix": ""}
 ],
 "resume": {"headline": "Аналитик данных", "summary": "Аналитик с опытом.",
  "experience": [{"position": "Аналитик", "company": "ТОО Ромашка", "period": "2022 — н.в.", "bullets": ["Сократил время на [X]%"]}, {"position": "", "company": "", "period": "", "bullets": []}],
  "education": [{"institution": "КазНУ", "degree": "Бакалавр", "period": "2018"}],
  "skills": ["SQL"], "languages": ["Русский"], "extra": ["GitHub: github.com/asan", "Курс Power BI, Coursera"]}
}`

func TestParseResumeCheckKeepsValidParts(t *testing.T) {
	got, err := parseResumeCheck(goodResumeAnswer)
	if err != nil {
		t.Fatal(err)
	}
	if got.Score != 100 || len(got.Parts) != 3 || len(got.Resume.Experience) != 1 {
		t.Fatalf("score=%d parts=%d jobs=%d", got.Score, len(got.Parts), len(got.Resume.Experience))
	}
	if len(got.Resume.Extra) != 1 || got.Resume.Extra[0] != "Курс Power BI, Coursera" {
		t.Fatalf("extra = %v", got.Resume.Extra)
	}
	if got.Parts[0].Section == "Контакты" {
		t.Fatalf("contact line kept: %+v", got.Parts[0])
	}
	if got.Parts[1].Fix != "" || got.Parts[2].Issue != "" || got.Parts[2].Fix != "" {
		t.Fatalf("remove/ok parts kept extra text: %+v", got.Parts)
	}
}

func TestParseResumeCheckRejectsEmptyAnswer(t *testing.T) {
	if _, err := parseResumeCheck(`{"verdict":"","score":5,"parts":[],"resume":{}}`); !errors.Is(err, ErrBadAnswer) {
		t.Fatalf("err = %v", err)
	}
	if _, err := parseResumeCheck(`{"verdict":"ok","score":5,"parts":[],"resume":{"summary":""}}`); !errors.Is(err, ErrBadAnswer) {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckResumeNeedsPDFAndUsesLimit(t *testing.T) {
	model := &fakeModel{answer: goodResumeAnswer}
	limits := &fakeLimits{}
	s := &Service{Model: model, Limits: limits, PerUser: 5, PerSite: 100}
	if _, err := s.CheckResume(t.Context(), "u", ResumeRequest{}); !errors.Is(err, ErrNoResume) || limits.used != 0 {
		t.Fatalf("err = %v used = %d", err, limits.used)
	}
	req := ResumeRequest{ResumePDF: []byte("%PDF"), Language: "kk", Instruction: "қысқарт",
		Profile: candidates.Profile{FullName: "Асан Асанов", Phone: "+77001234567", DesiredPosition: "Аналитик"}}
	got, err := s.CheckResume(t.Context(), "u", req)
	if err != nil || got.Remaining != 4 {
		t.Fatalf("remaining = %d err = %v", got.Remaining, err)
	}
	if strings.Contains(model.user, "Асанов") || strings.Contains(model.user, "+7700") || !strings.Contains(model.user, "қысқарт") || !strings.Contains(model.user, "Language: kk") {
		t.Fatalf("prompt = %s", model.user)
	}
	if string(model.pdf) != "%PDF" {
		t.Fatalf("pdf not sent")
	}
}

func TestCheckResumeReleasesLimitOnBadAnswer(t *testing.T) {
	limits := &fakeLimits{}
	s := &Service{Model: &fakeModel{answer: "not json"}, Limits: limits, PerUser: 5, PerSite: 100}
	if _, err := s.CheckResume(t.Context(), "u", ResumeRequest{ResumePDF: []byte("%PDF")}); !errors.Is(err, ErrBadAnswer) || limits.released != 1 {
		t.Fatalf("err = %v released = %d", err, limits.released)
	}
}
