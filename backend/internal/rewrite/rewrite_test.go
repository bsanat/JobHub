package rewrite

import (
	"context"
	"strings"
	"testing"
)

type fakeModel string

func (f fakeModel) Answer(context.Context, string, string, []byte, map[string]any) (string, error) {
	return string(f), nil
}

func TestEdit(t *testing.T) {
	jobs := []Job{
		{ID: "1", Title: "второго инженера для задачи", Description: "Ищем второго инженера данных в Acme. Опыт от 3 лет, Python. Оплата 500 000 тг. Пишите hr@acme.kz"},
		{ID: "2", Title: "Юрист", Description: "Нужен юрист. Опыт от 2 лет."},
		{ID: "3", Title: "Механик " + strings.Repeat("цеха ", 20), TitleOnly: true},
		{ID: "4", Title: "Повар", Description: "Нужен повар."},
	}
	edited, errs, err := Edit(t.Context(), fakeModel(`{"jobs":[
		{"n":2,"title":"Юрист","language":"ru","intro":"Нужен юрист.","requirements":["Опыт от 5 лет"]},
		{"n":1,"title":"инженер данных.","company":"Acme","language":"ru","intro":"Ищем инженера.","requirements":["• Опыт от 3 лет;","Python"],"conditions":["500000 тг"],"skills":["python","Go"]},
		{"n":3,"title":"Механик цеха","intro":"лишнее"},
		{"n":4,"title":"`+strings.Repeat("Повар ", 20)+`","intro":"Нужен повар"}]}`), jobs, "")
	if err != nil {
		t.Fatal(err)
	}
	if errs[0] != nil {
		t.Fatal(errs[0])
	}
	want := "Ищем инженера.\n\n## Требования\n\n- Опыт от 3 лет\n- Python\n\n## Условия\n\n- 500000 тг\n\n## Как откликнуться\n\n- hr@acme.kz"
	if e := edited[0]; e.Title != "Инженер данных" || e.Company != "Acme" || e.Description != want || strings.Join(e.Skills, ",") != "python" {
		t.Fatalf("edited = %+v", e)
	}
	if errs[1] == nil || !strings.Contains(errs[1].Error(), "5") {
		t.Fatalf("invented number passed: %v", errs[1])
	}
	if errs[2] != nil || edited[2].Title != "Механик цеха" || edited[2].Description != "" {
		t.Fatalf("title only = %+v, %v", edited[2], errs[2])
	}
	if errs[3] == nil {
		t.Fatal("long title passed")
	}
}

func TestSameFacts(t *testing.T) {
	source := "Пишите @hr_acme или https://acme.kz/jobs, 1 200 000 тг"
	for text, ok := range map[string]bool{
		"@hr_acme, https://acme.kz/jobs, 1200000": true,
		"@other_one":       false,
		"https://evil.com": false,
		"x@y.kz":           false,
		"от 1 200 000":     true,
		"от 2 лет":         false, // only a part of 1 200 000
	} {
		if err := sameFacts(source, text); (err == nil) != ok {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestBatches(t *testing.T) {
	long := strings.Repeat("я", batchChars-10)
	got := Batches([]Job{{Description: long}, {Description: long}, {}, {}, {}, {}})
	if len(got) != 3 || len(got[0]) != 1 || len(got[1]) != 4 || len(got[2]) != 1 {
		t.Fatalf("batches = %v", len(got))
	}
}

func TestKeepContacts(t *testing.T) {
	got := keepContacts([]string{"hr@acme.kz", "87011234567"}, "Engineerhr@acme.kz, b@acme.kz, +7 (701) 123-45-67, 8 702 765 43 21")
	if strings.Join(got, "|") != "hr@acme.kz|87011234567|b@acme.kz|8 702 765 43 21" {
		t.Fatalf("contacts = %q", got)
	}
}

func TestCapital(t *testing.T) {
	for in, want := range map[string]string{"iOS Developer": "iOS Developer", "инженер": "Инженер", "https://a.kz": "https://a.kz"} {
		if got := capital(in); got != want {
			t.Errorf("%q = %q", in, got)
		}
	}
}

func TestCheckRefusesWeakAnswers(t *testing.T) {
	english := Job{Title: "iOS Developer", Description: "We are hiring an iOS Developer with Swift."}
	if _, err := check(english, answer{Title: "iOS Developer", Language: "en", Intro: "Компания ищет разработчика"}); err == nil {
		t.Error("intro in another language passed")
	}
	long := Job{Title: "Повар", Description: strings.Repeat("Готовить супы и вторые блюда. ", 40)}
	if _, err := check(long, answer{Title: "Повар", Language: "ru", Intro: "Нужен повар"}); err == nil {
		t.Error("lost text passed")
	}
}
