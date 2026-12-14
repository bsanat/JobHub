package tgweb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const page = `<div class="tgme_widget_message js-widget_message" data-post="kz_jobs/120">
<div class="tgme_widget_message_text js-message_text" dir="auto">🔥 <b>Вакансия:</b><br/>Бухгалтер (м/ж)<br/><br/>Компания: ТОО Kaspi<br/>📍 Алматы<br/>Зарплата: 450 000 ₸<br/>Обязанности: ведение учёта, отчётность.<br/><a href="https://t.me/hr">@hr</a> #вакансия</div>
<time datetime="2026-12-10T09:00:00+00:00" class="time">09:00</time></div>
<div class="tgme_widget_message js-widget_message" data-post="kz_jobs/121">
<div class="tgme_widget_message_text js-message_text" dir="auto">Требуется курьер в Астане. Оплата ежедневно, график работы 5/2, свой транспорт приветствуется.</div>
<time datetime="2026-12-11T09:00:00+00:00" class="time">09:00</time></div>
<div class="tgme_widget_message js-widget_message" data-post="kz_jobs/122">
<div class="tgme_widget_message_text js-message_text" dir="auto">#резюме Ищу работу бухгалтером, опыт 5 лет, зарплата от 300 000.</div>
<time datetime="2026-12-11T10:00:00+00:00" class="time">10:00</time></div>
<div class="tgme_widget_message js-widget_message" data-post="kz_jobs/123">
<div class="tgme_widget_message_text js-message_text" dir="auto">Поздравляем всех с праздником! Хороших выходных.</div>
<time datetime="2026-12-12T10:00:00+00:00" class="time">10:00</time></div>`

func TestGuessTitle(t *testing.T) {
	for text, want := range map[string]string{
		"DOS SERVICE\nТребуется автомеханик с опытом.\nЗарплата: 300 000":             "автомеханик с опытом",
		"Название компании: квест «Kill House»\nВакансия: актёр\nЗ/п 10 000 за смену": "актёр",
		"В лаунж-бар «Мята» требуются официанты. График 2/2":                          "официанты",
		"СОТРУДНИКИ\nВ продуктовый магазин нужен кассир":                              "кассир",
	} {
		if got := guessTitle(text); got != want {
			t.Errorf("guessTitle(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestScamPostsAreSkipped(t *testing.T) {
	c, _ := NewClient("kz_jobs", "", 1, nil)
	if _, ok := c.Normalize(Post{ID: 2, Text: "Работа в Астане: всё в одной папке! Вакансии, подработка, зарплата выше рынка — подпишись на все каналы сразу"}); ok {
		t.Fatal("channel promo kept")
	}
	if _, ok := c.Normalize(Post{ID: 1, Text: "ВНИМАНИЕ! ЗАРАБОТОК ДЛЯ ВСЕХ! Требуются люди, без вложений, от 50 000 р/в неделю, пишите в лс"}); ok {
		t.Fatal("scam post kept")
	}
}

func TestCollectKeepsOnlyVacancies(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/s/kz_jobs" {
			t.Errorf("path %s", r.URL.Path)
		}
		if calls == 1 {
			_, _ = w.Write([]byte(page))
		}
	}))
	defer srv.Close()
	c, err := NewClient("kz_jobs", "KZ Jobs", 2, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	c.WithBaseURL(srv.URL).now = func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	res, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 || res.Skipped != 2 {
		t.Fatalf("items=%d skipped=%d %+v", len(res.Items), res.Skipped, res.Items)
	}
	a, b := res.Items[0], res.Items[1]
	if a.Title != "Бухгалтер (м/ж)" || a.CompanyNameRaw != "ТОО Kaspi" || a.CanonicalCityID != "almaty" || a.SalaryRaw != "450 000 ₸" || a.ExternalID != "kz_jobs:120" || !strings.HasSuffix(a.SourceURL, "/kz_jobs/120") {
		t.Fatalf("first: %+v", a)
	}
	if b.Title != "курьер" || b.CanonicalCityID != "astana" {
		t.Fatalf("second: %+v", b)
	}
}
