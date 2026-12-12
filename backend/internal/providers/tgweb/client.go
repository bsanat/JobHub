// Package tgweb collects vacancy posts from public Telegram channels through
// Telegram's own public web preview (https://t.me/s/<channel>). No bot or
// account is needed; only posts that look like vacancies are kept, and every
// item links back to the original post.
package tgweb

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"jobhub-ai/backend/internal/jobs"
	"jobhub-ai/backend/internal/locations"
	"jobhub-ai/backend/internal/providers"
	"jobhub-ai/backend/internal/providers/fetch"
	"jobhub-ai/backend/internal/providers/telegram"
)

var channelPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{4,31}$`)

type Client struct {
	channel, title, baseURL, defaultCity string
	maxPages                             int
	maxAge                               time.Duration
	client                               *http.Client
	now                                  func() time.Time
}

func NewClient(channel, title string, maxPages int, client *http.Client) (*Client, error) {
	if !channelPattern.MatchString(channel) {
		return nil, providers.Failure("INVALID_SOURCE_CONFIG")
	}
	if maxPages <= 0 || maxPages > 10 {
		maxPages = 3
	}
	return &Client{channel: channel, title: title, baseURL: "https://t.me", maxPages: maxPages, maxAge: 45 * 24 * time.Hour, client: client, now: time.Now}, nil
}

func (c *Client) WithBaseURL(u string) *Client { c.baseURL = u; return c }

// WithDefaultCity sets the city for posts that name none (city channels).
func (c *Client) WithDefaultCity(id string) *Client {
	if locations.Valid(id) {
		c.defaultCity = id
	}
	return c
}
func (c *Client) Source() string { return "tgweb:" + strings.ToLower(c.channel) }

type Post struct {
	ID   int64
	Text string
	Date time.Time
}

var (
	postStart = regexp.MustCompile(`data-post="([A-Za-z0-9_]+)/(\d+)"`)
	textBlock = regexp.MustCompile(`(?s)class="tgme_widget_message_text[^"]*"[^>]*>(.*?)</div>`)
	timeAttr  = regexp.MustCompile(`<time[^>]+datetime="([^"]+)"`)
)

// ParsePage extracts posts from one t.me/s page.
func ParsePage(body []byte) []Post {
	page := string(body)
	idx := postStart.FindAllStringSubmatchIndex(page, -1)
	posts := []Post{}
	for i, m := range idx {
		end := len(page)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		chunk := page[m[0]:end]
		id, _ := strconv.ParseInt(page[m[4]:m[5]], 10, 64)
		p := Post{ID: id}
		if t := textBlock.FindStringSubmatch(chunk); t != nil {
			p.Text = fetch.HTMLToText(t[1])
		}
		if t := timeAttr.FindStringSubmatch(chunk); t != nil {
			p.Date, _ = time.Parse(time.RFC3339, t[1])
		}
		if p.ID > 0 && p.Text != "" {
			posts = append(posts, p)
		}
	}
	return posts
}

func (c *Client) Collect(ctx context.Context) (providers.Result, error) {
	budget := &fetch.Budget{Max: c.maxPages}
	result := providers.Result{MaxRequests: c.maxPages}
	before := int64(0)
	cutoff := c.now().Add(-c.maxAge)
	for page := 0; page < c.maxPages; page++ {
		u := c.baseURL + "/s/" + url.PathEscape(c.channel)
		if before > 0 {
			u += "?before=" + strconv.FormatInt(before, 10)
		}
		body, err := fetch.Get(ctx, c.client, budget, u, nil)
		result.Requests, result.ListRequests, result.RequestsUsed = budget.Used, budget.Used, budget.Used
		if err != nil {
			if page == 0 {
				return result, err
			}
			break
		}
		posts := ParsePage(body)
		result.PagesFetched++
		result.Fetched += len(posts)
		if len(posts) == 0 {
			break
		}
		oldest := posts[0]
		for _, p := range posts {
			if p.ID < oldest.ID {
				oldest = p
			}
			if !p.Date.IsZero() && p.Date.Before(cutoff) {
				result.Skipped++
				continue
			}
			item, ok := c.Normalize(p)
			if !ok {
				result.Skipped++
				continue
			}
			result.Items = append(result.Items, item)
		}
		if oldest.ID <= 1 || (!oldest.Date.IsZero() && oldest.Date.Before(cutoff)) {
			break
		}
		before = oldest.ID
	}
	result.RemainingRequests = budget.Remaining()
	return result, nil // A channel feed is never a complete snapshot.
}

var (
	strongSignal = regexp.MustCompile(`(?i)(ваканси|требуетс|требуютс|приглашаем на работу|на должность|hiring|бос орын|жұмысқа шақыр|қызметкер қажет)`)
	weakSignal   = regexp.MustCompile(`(?i)(ищем|в команду|we are looking|зарплата|з/п|оклад|жалақы|график работы|обязанности|требования|условия|опыт работы|резюме на|откликнуться)`)
	seekerSignal = regexp.MustCompile(`(?i)(#резюме|#ищу_?работу|^\s*ищу работу|#түйіндеме)`)
	needPhrase   = regexp.MustCompile(`(?i)^(?:срочно\s*)?(?:требуется|требуются|ищем|нужен|нужна|нужны|в поиске|открыта вакансия|вакансия)\s*[:\-–—]?\s*(.+)$`)
	scamSignal   = regexp.MustCompile(`(?i)(без вложений|заработок для всех|пассивн\w* доход|арбитраж\w* крипт|крипт\w* арбитраж|ставк\w* на спорт|казино|р/в неделю|₽|руб\w* в день|от \d+ до \d+ лет[^\n]{0,40}без опыта[^\n]{0,40}удал)`)
	adSignal     = regexp.MustCompile(`(?i)(в одной папке|addlist|подписывайтесь|подпишись на|#реклама|на правах рекламы|розыгрыш|giveaway)`)
	brokenStart  = regexp.MustCompile(`^[а-яёa-z]\s`)
	// "В кофейню «Мята» требуются бариста": the role follows the verb.
	needInside   = regexp.MustCompile(`(?i)(?:требуется|требуются|ищем|ищет|нужен|нужна|нужны|приглашаем|шақырамыз|қажет)(?:\s*[:\-–—]?\s*(.*))$`)
	placeOnly    = regexp.MustCompile(`(?i)^(в|во|на)\s`)
	notTitleLine = regexp.MustCompile(`(?i)^(название компании|компания|адрес|город|график|зарплата|з/п|оклад|контакт|тел|телефон|обращаться|звонить|писать|резюме|требования|обязанности|условия)(\s|:|$)`)
	hashtag      = regexp.MustCompile(`#[\p{L}\d_]+`)
	cityLine     = regexp.MustCompile(`(?i)(город|г\.|📍|локация|адрес|қала)\s*[:\-–—]?\s*([\p{L}\- ]{3,30})`)
)

// Normalize keeps posts that look like vacancies and extracts a title.
func (c *Client) Normalize(p Post) (jobs.ImportedJob, bool) {
	text := strings.TrimSpace(p.Text)
	if len([]rune(text)) < 40 || !looksLikeVacancy(text) || scamSignal.MatchString(text) || adSignal.MatchString(text) || seekerSignal.MatchString(text) {
		return jobs.ImportedJob{}, false
	}
	parsed := telegram.Parse(text)
	title := parsed.Title
	if title == "" {
		title = guessTitle(text)
	}
	title = fetch.Truncate(strings.TrimSpace(title), 160)
	// A title starting with a lone lowercase letter is a cut word ("е каналы…").
	if len([]rune(title)) < 3 || brokenStart.MatchString(title) {
		return jobs.ImportedJob{}, false
	}
	location := parsed.Location
	city := cityID(location)
	if city == "" {
		location, city = findCity(text)
	}
	if city == "" && c.defaultCity != "" {
		city, location = c.defaultCity, locations.Name(c.defaultCity, "ru")
	}
	item := jobs.ImportedJob{
		Source: c.Source(), ExternalID: strings.ToLower(c.channel) + ":" + strconv.FormatInt(p.ID, 10),
		SourceURL: c.baseURL + "/" + c.channel + "/" + strconv.FormatInt(p.ID, 10), UpstreamSourceName: c.title,
		CompanyNameRaw: parsed.Company, Title: title, LocationRaw: location, CanonicalCityID: city,
		Description: fetch.Truncate(text, 20000), DescriptionKind: "full", SalaryRaw: parsed.Salary,
	}
	if !p.Date.IsZero() {
		d := p.Date.UTC()
		item.ExternalPublishedAt, item.ExternalUpdatedAt = &d, &d
		item.ExternalUpdatedRaw = d.Format(time.RFC3339)
	}
	return item, true
}

// looksLikeVacancy needs one strong word ("вакансия", "требуется") or two
// weaker ones, so channel ads and chat invites are skipped.
func looksLikeVacancy(text string) bool {
	return strongSignal.MatchString(text) || len(weakSignal.FindAllString(text, 3)) >= 2
}

func guessTitle(text string) string {
	lines := []string{}
	for _, raw := range strings.Split(text, "\n") {
		if line := cleanLine(raw); line != "" {
			lines = append(lines, line)
		}
		if len(lines) == 6 {
			break
		}
	}
	// 1. "Требуется бухгалтер", "Вакансия: бухгалтер" at the start of a line.
	for i, line := range lines {
		if m := needPhrase.FindStringSubmatch(line); m != nil {
			if t := firstClause(m[1]); len([]rune(t)) >= 3 && !generic(t) {
				return t
			}
			if i+1 < len(lines) && !notTitleLine.MatchString(lines[i+1]) && !generic(lines[i+1]) {
				return firstClause(lines[i+1]) // "Вакансия:" alone; the role is next.
			}
		}
	}
	// 2. "В магазин «X» требуется кассир": the role after the verb, or on
	// the next line when the verb ends the line ("В Спа требуются").
	for i, line := range lines {
		if m := needInside.FindStringSubmatch(line + " "); m != nil {
			if t := firstClause(m[1]); len([]rune(t)) >= 3 && !generic(t) {
				return t
			}
			if i+1 < len(lines) && !notTitleLine.MatchString(lines[i+1]) && !generic(lines[i+1]) {
				return firstClause(lines[i+1])
			}
		}
	}
	// 3. First line that is not a label, a brand in capitals or filler.
	for _, line := range lines {
		if notTitleLine.MatchString(line) || generic(line) || shouting(line) || placeOnly.MatchString(line) {
			continue
		}
		if t := firstClause(line); len([]rune(t)) <= 100 {
			return t
		}
	}
	return ""
}

// shouting is a short all-caps line, usually a brand ("DOS SERVICE").
func shouting(line string) bool {
	letters, upper := 0, 0
	for _, r := range line {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	return letters > 0 && letters <= 25 && upper == letters
}

var sentenceEnd = regexp.MustCompile(`[.!?;]\s|[.!?;]$`)

// firstClause keeps the first sentence and drops a trailing "в <городе>".
func firstClause(s string) string {
	if loc := sentenceEnd.FindStringIndex(s); loc != nil {
		s = s[:loc[0]]
	}
	s = cleanLine(s)
	if i := strings.LastIndex(strings.ToLower(s), " в "); i > 0 && cityID(s[i+len(" в "):]) != "" {
		s = s[:i]
	}
	return s
}

var leadFiller = regexp.MustCompile(`(?i)^((сотрудник|работник|люд|девуш|парн|кыздар|жігіттер)\p{L}*\s*)+`)
var noRole = regexp.MustCompile(`(?i)^(из города|в город|на работу|на постоянную|в команду|в нашу команду|в связи с|тебя|вас|вам|от \d|текст вакансии|описание вакансии)`)

func generic(line string) bool {
	rest := strings.TrimSpace(leadFiller.ReplaceAllString(strings.Trim(line, " !.:"), ""))
	if rest == "" || noRole.MatchString(rest) {
		return true
	}
	switch strings.ToLower(strings.Trim(line, " !.:")) {
	case "вакансия", "вакансии", "срочно", "работа", "бос орын", "hiring", "new job", "внимание", "сотрудники", "сотрудник", "сотрудников", "персонал", "работники", "команду", "в команду", "қызметкерлер", "жұмыс", "вакансия открыта":
		return true
	}
	return false
}

// cleanLine drops hashtags, emoji and decoration around a line.
func cleanLine(s string) string {
	s = hashtag.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) || strings.ContainsRune("-–—()/+.,&:#'\"«»", r) {
			return r
		}
		return -1
	}, s)
	return strings.Trim(strings.Join(strings.Fields(s), " "), " -–—:.,")
}

func findCity(text string) (string, string) {
	if m := cityLine.FindStringSubmatch(text); m != nil {
		if id := cityID(m[2]); id != "" {
			return strings.TrimSpace(m[2]), id
		}
	}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' }) {
		if id := cityID(w); id != "" {
			return w, id
		}
	}
	return "", ""
}

// cityID also accepts common Russian case forms: Астане, Шымкенте, Караганде.
func cityID(word string) string {
	word = strings.TrimSpace(word)
	if id := locations.Normalize(word); id != "" {
		return id
	}
	r := []rune(word)
	if len(r) < 5 {
		return ""
	}
	stem := string(r[:len(r)-1])
	for _, form := range []string{stem + "а", stem, stem + "ы", stem + "ь"} {
		if id := locations.Normalize(form); id != "" {
			return id
		}
	}
	return ""
}
