package dedupe

import (
	"testing"
	"time"
)

var day = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

const kaspiText = "Kaspi.kz ищет Go разработчика в команду платежей. Обязанности: разработка микросервисов на Go, работа с PostgreSQL и Kafka, код ревью. Требования: опыт от 3 лет, знание SQL, понимание распределенных систем. Условия: гибкий график, ДМС, офис в Алматы."

func TestNormalizeCompany(t *testing.T) {
	for in, want := range map[string]string{`ТОО "Kaspi"`: "kaspi", "Kaspi LLP": "kaspi", "АО «Эйр Астана»": "эйр астана", "Air Astana JSC": "air astana", "Kolesa Group": "kolesa"} {
		if got := NormalizeCompany(in); got != want {
			t.Errorf("NormalizeCompany(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeTitle(t *testing.T) {
	if got := NormalizeTitle("Срочно! Бухгалтер (м/ж)"); got != "бухгалтер" {
		t.Fatalf("got %q", got)
	}
}

func TestSameVacancyAcrossSourcesKeepsCompanySite(t *testing.T) {
	matches := Find([]Posting{
		{ID: "tg", Source: "tgweb:jobs_kz", Title: "Go разработчик", Company: "", CityID: "almaty", Description: "🔥 Вакансия! " + kaspiText + " Пишите @hr", FullDescription: true, SeenAt: day.Add(48 * time.Hour)},
		{ID: "hh", Source: "hh", Title: "Go-разработчик", Company: "Kaspi.kz", CityID: "almaty", Description: "Разработка микросервисов на Go", SeenAt: day.Add(24 * time.Hour)},
		{ID: "site", Source: "careers:kaspi", Title: "Go Разработчик", Company: "АО Kaspi.kz", CityID: "almaty", Description: kaspiText, FullDescription: true, SeenAt: day},
	})
	if len(matches) != 2 {
		t.Fatalf("want 2 duplicates, got %+v", matches)
	}
	for _, m := range matches {
		if m.CanonicalID != "site" {
			t.Fatalf("canonical should be the company site copy: %+v", m)
		}
	}
}

func TestDifferentCompaniesOrCitiesStaySeparate(t *testing.T) {
	matches := Find([]Posting{
		{ID: "a", Source: "hh", Title: "Бухгалтер", Company: "Kaspi", CityID: "almaty", SeenAt: day},
		{ID: "b", Source: "hh", Title: "Бухгалтер", Company: "Halyk Bank", CityID: "almaty", SeenAt: day},
		{ID: "c", Source: "careers:kaspi", Title: "Бухгалтер", Company: "Kaspi", CityID: "astana", SeenAt: day},
	})
	if len(matches) != 0 {
		t.Fatalf("unexpected duplicates: %+v", matches)
	}
}

func TestSameTitleDifferentTextIsTwoOpenings(t *testing.T) {
	other := "Менеджер по продажам корпоративным клиентам. Поиск клиентов, переговоры, заключение договоров, ведение CRM, выполнение плана продаж, командировки по регионам Казахстана."
	matches := Find([]Posting{
		{ID: "a", Source: "careers:x", Title: "Менеджер", Company: "X", CityID: "almaty", Description: kaspiText, FullDescription: true, SeenAt: day},
		{ID: "b", Source: "hh", Title: "Менеджер", Company: "X", CityID: "almaty", Description: other, FullDescription: true, SeenAt: day},
	})
	if len(matches) != 0 {
		t.Fatalf("different openings merged: %+v", matches)
	}
}

func TestOldRepostOutsideWindowIsNotMerged(t *testing.T) {
	matches := Find([]Posting{
		{ID: "a", Source: "hh", Title: "Курьер", Company: "Glovo", CityID: "almaty", SeenAt: day},
		{ID: "b", Source: "tgweb:x", Title: "Курьер", Company: "Glovo", CityID: "almaty", SeenAt: day.Add(90 * 24 * time.Hour)},
	})
	if len(matches) != 0 {
		t.Fatalf("got %+v", matches)
	}
}

func TestNativeJobIsNeverHidden(t *testing.T) {
	matches := Find([]Posting{
		{ID: "native", Source: "jobhub", Title: "Дизайнер", Company: "Kolesa", CityID: "almaty", SeenAt: day},
		{ID: "copy", Source: "tgweb:x", Title: "Дизайнер", Company: "Kolesa Group", CityID: "", SeenAt: day},
	})
	if len(matches) != 1 || matches[0].JobID != "copy" || matches[0].CanonicalID != "native" {
		t.Fatalf("got %+v", matches)
	}
}

func TestTextCopyWithDifferentTitleWording(t *testing.T) {
	matches := Find([]Posting{
		{ID: "a", Source: "tgweb:one", Title: "Go разработчик в Kaspi", CityID: "almaty", Description: kaspiText, FullDescription: true, SeenAt: day},
		{ID: "b", Source: "tgweb:two", Title: "Разработчик Go", CityID: "", Description: kaspiText + " #вакансия", FullDescription: true, SeenAt: day},
	})
	if len(matches) != 1 {
		t.Fatalf("copied post not detected: %+v", matches)
	}
}
