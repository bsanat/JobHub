package threadspublisher

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// MaxPostLength is the Threads limit for a text post. Threads counts an emoji
// by its UTF-8 length, so Length below does the same.
const MaxPostLength = 500

// Vacancy is what a Threads post shows about a job.
type Vacancy struct {
	ID             string
	Title          string
	Company        string
	Location       string
	WorkMode       string
	SalaryRaw      string
	SalaryMin      string
	SalaryMax      string
	SalaryCurrency string
	SalaryPeriod   string
	SalaryVisible  bool
}

// Links are the addresses every post points to.
type Links struct {
	SiteURL    string // https://jobhub-lovat.vercel.app
	ChannelURL string // https://t.me/...
}

// JobURL is the vacancy page on the site.
func (l Links) JobURL(id string) string {
	return strings.TrimRight(l.SiteURL, "/") + "/jobs/" + url.PathEscape(id)
}

// FormatPost builds the post text. The title is cut first when the text is
// over the Threads limit, so the links and the call to subscribe always fit.
func FormatPost(v Vacancy, links Links) string {
	details := []string{}
	if company := clean(v.Company, 80); company != "" {
		details = append(details, "🏢 "+company)
	}
	place := []string{}
	if location := clean(v.Location, 60); location != "" {
		place = append(place, location)
	}
	if mode := workMode(v.WorkMode); mode != "" {
		place = append(place, mode)
	}
	if len(place) > 0 {
		details = append(details, "📍 "+strings.Join(place, " · "))
	}
	if salary := clean(salaryText(v), 60); salary != "" {
		details = append(details, "💰 "+salary)
	}

	tail := []string{"", "Подробнее и отклик: " + links.JobURL(v.ID)}
	if links.ChannelURL != "" {
		tail = append(tail, "", "🔔 Подпишитесь на наш Telegram-канал, чтобы первыми узнавать о подходящих вакансиях: "+links.ChannelURL)
	}
	if links.SiteURL != "" {
		tail = append(tail, "🌐 Все вакансии: "+strings.TrimRight(links.SiteURL, "/"))
	}

	build := func(title string) string {
		lines := append([]string{"💼 " + title}, details...)
		return strings.Join(append(lines, tail...), "\n")
	}
	title := clean(v.Title, 140)
	text := build(title)
	for Length(text) > MaxPostLength && utf8.RuneCountInString(title) > 20 {
		title = clean(title, utf8.RuneCountInString(title)-10)
		text = build(title)
	}
	return text
}

// Length counts a text the way Threads does: one per character, and an emoji
// (or other character outside the basic plane) by its UTF-8 length.
func Length(text string) int {
	n := 0
	for _, r := range text {
		if r > 0xFFFF || (r >= 0x2600 && r <= 0x27BF) || r == 0xFE0F {
			n += utf8.RuneLen(r)
			continue
		}
		n++
	}
	return n
}

func clean(raw string, limit int) string {
	value := []rune(strings.Join(strings.Fields(raw), " "))
	if limit <= 1 || len(value) <= limit {
		return string(value)
	}
	return strings.TrimSpace(string(value[:limit-1])) + "…"
}

func workMode(raw string) string {
	switch strings.TrimSpace(raw) {
	case "remote":
		return "Удалённо"
	case "hybrid":
		return "Гибрид"
	case "on_site":
		return "В офисе"
	}
	return ""
}

func salaryText(v Vacancy) string {
	if !v.SalaryVisible {
		return ""
	}
	if raw := strings.TrimSpace(v.SalaryRaw); raw != "" {
		return raw
	}
	min, max := money(v.SalaryMin), money(v.SalaryMax)
	suffix := ""
	if currency := strings.ToUpper(strings.TrimSpace(v.SalaryCurrency)); currency == "KZT" {
		suffix = " ₸"
	} else if currency != "" {
		suffix = " " + currency
	}
	switch {
	case min != "" && max != "":
		return min + "–" + max + suffix
	case min != "":
		return "от " + min + suffix
	case max != "":
		return "до " + max + suffix
	}
	return ""
}

func money(raw string) string {
	raw = strings.TrimSpace(raw)
	if idx := strings.IndexByte(raw, '.'); idx >= 0 {
		raw = raw[:idx]
	}
	raw = strings.ReplaceAll(raw, " ", "")
	if raw == "" || raw == "0" {
		return ""
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return ""
		}
	}
	parts := []string{}
	for len(raw) > 3 {
		parts = append([]string{raw[len(raw)-3:]}, parts...)
		raw = raw[:len(raw)-3]
	}
	return strings.Join(append([]string{raw}, parts...), " ")
}
