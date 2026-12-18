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
	Description    string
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

// FormatPost builds the post in the channel's style: a title line, the city,
// company, format and salary, then requirements, duties and what the company
// offers as short paragraphs, hashtags and the Telegram channel link. It
// always fits the Threads limit. The whole description goes in the text
// attachment (FormatAttachment), the vacancy link in a reply (FormatReply).
func FormatPost(v Vacancy, links Links) string {
	lines := []string{"🚀 " + clean(v.Title, 140)}
	city := cityName(v.Location)
	if city != "" {
		lines = append(lines, "📍 Қала: "+clean(city, 60))
	}
	if company := clean(v.Company, 80); company != "" {
		lines = append(lines, "🏢 Компания: "+company)
	}
	if mode := workModeKK(v.WorkMode); mode != "" {
		lines = append(lines, "🕒 Формат: "+mode)
	}
	if salary := clean(salaryText(v), 60); salary != "" {
		lines = append(lines, "💰 Жалақы: "+salary)
	}
	footer := "\n\n" + hashtags(city)
	if links.ChannelURL != "" {
		footer += "\nТЕЛЕГРАМ КАНАЛДА КӨБІРЕК ВАКАНСИЯ\n" + links.ChannelURL
	}
	return fitSections(strings.Join(lines, "\n"), parseSections(v.Description), MaxPostLength-Length(footer)) + footer
}

func cityName(location string) string {
	city := strings.TrimSpace(location)
	for _, prefix := range []string{"г. ", "г.", "Г. ", "Г."} {
		city = strings.TrimPrefix(city, prefix)
	}
	if i := strings.IndexAny(city, ",("); i > 0 {
		city = city[:i]
	}
	return strings.TrimSpace(city)
}

func workModeKK(raw string) string {
	switch strings.TrimSpace(raw) {
	case "remote":
		return "қашықтан"
	case "hybrid":
		return "гибрид"
	case "on_site":
		return "кеңседе"
	}
	return ""
}

// hashtags marks the post as a Kazakhstan vacancy and adds the city.
func hashtags(city string) string {
	tags := []string{"#JobHubKZ", "#Вакансия"}
	if tag := strings.Join(strings.FieldsFunc(city, func(r rune) bool { return r == ' ' || r == '-' }), ""); tag != "" && len([]rune(tag)) <= 30 {
		tags = append(tags, "#"+tag)
	}
	return strings.Join(tags, " ")
}

// MaxAttachmentLength is the Threads limit for a text attachment.
const MaxAttachmentLength = 10000

// FormatAttachment is the full description, line breaks kept.
func FormatAttachment(v Vacancy) string {
	lines := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(v.Description, "\r", ""), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	text := strings.Join(lines, "\n")
	if r := []rune(text); len(r) > MaxAttachmentLength-100 {
		text = string(r[:MaxAttachmentLength-100]) + "…"
	}
	return text
}

// FormatReply is the comment under the post with the links.
func FormatReply(v Vacancy, links Links) string {
	lines := []string{"Подробнее и отклик: " + links.JobURL(v.ID)}
	if links.ChannelURL != "" {
		lines = append(lines, "", "🔔 Подпишитесь на наш Telegram-канал, чтобы первыми узнавать о подходящих вакансиях: "+links.ChannelURL)
	}
	if links.SiteURL != "" {
		lines = append(lines, "🌐 Все вакансии: "+strings.TrimRight(links.SiteURL, "/"))
	}
	return strings.Join(lines, "\n")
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

var requirementMarkers = []string{
	"требования:", "## требования", "требования к кандидату", "квалификационные требования",
	"мы ждем от тебя", "мы ждём от тебя", "мы ждем от вас", "мы ждём от вас", "что мы ждем", "что мы ждём",
	"важно, чтобы у вас были", "мы ожидаем", "ожидаем от вас", "наши ожидания",
	"талаптар:", "requirements:", "qualifications:",
}

// Page text that some company sites add after the vacancy itself.
var tailMarkers = []string{"поделиться скопировать ссылку", "этапы отбора"}
