// Package hh collects vacancies in Kazakhstan from the HeadHunter public API
// (api.hh.ru, area 40). It returns search snippets and links to hh.kz; the
// full text stays on hh.kz.
package hh

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"jobhub-ai/backend/internal/jobs"
	"jobhub-ai/backend/internal/locations"
	"jobhub-ai/backend/internal/providers"
	"jobhub-ai/backend/internal/providers/fetch"
)

const Source = "hh"

// KazakhstanArea is hh's region id for the whole country.
const KazakhstanArea = "40"

type Config struct {
	BaseURL     string   // default https://api.hh.ru
	Queries     []string // empty query = newest vacancies
	Areas       []string // default Kazakhstan
	PerPage     int      // ≤100
	MaxPages    int      // per query and area
	MaxRequests int
	// UserAgent is sent as HH-User-Agent; hh asks for "App/1.0 (contact)".
	UserAgent string
	// AccessToken is an optional application token from dev.hh.ru.
	AccessToken string
	PeriodDays  int
}

type Client struct {
	cfg    Config
	client *http.Client
}

func NewClient(cfg Config, client *http.Client) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.hh.ru"
	}
	if len(cfg.Areas) == 0 {
		cfg.Areas = []string{KazakhstanArea}
	}
	if len(cfg.Queries) == 0 {
		cfg.Queries = []string{""}
	}
	if cfg.PerPage <= 0 || cfg.PerPage > 100 {
		cfg.PerPage = 100
	}
	if cfg.MaxPages <= 0 {
		cfg.MaxPages = 5
	}
	if cfg.MaxRequests <= 0 {
		cfg.MaxRequests = 40
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = fetch.UserAgent
	}
	if cfg.PeriodDays <= 0 {
		cfg.PeriodDays = 30
	}
	return &Client{cfg: cfg, client: client}
}

func (c *Client) Source() string { return Source }

type page struct {
	Items []vacancy `json:"items"`
	Pages int       `json:"pages"`
	Page  int       `json:"page"`
}

type named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type vacancy struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	AlternateURL string `json:"alternate_url"`
	PublishedAt  string `json:"published_at"`
	Archived     bool   `json:"archived"`
	Area         named  `json:"area"`
	Employer     struct {
		Name string `json:"name"`
	} `json:"employer"`
	Salary *struct {
		From     *float64 `json:"from"`
		To       *float64 `json:"to"`
		Currency string   `json:"currency"`
		Gross    *bool    `json:"gross"`
	} `json:"salary"`
	Snippet struct {
		Requirement    string `json:"requirement"`
		Responsibility string `json:"responsibility"`
	} `json:"snippet"`
	Schedule   *named `json:"schedule"`
	Employment *named `json:"employment"`
	Address    *struct {
		City string `json:"city"`
	} `json:"address"`
	ProfessionalRoles []named `json:"professional_roles"`
}

func (c *Client) Collect(ctx context.Context) (providers.Result, error) {
	budget := &fetch.Budget{Max: c.cfg.MaxRequests}
	result := providers.Result{MaxRequests: c.cfg.MaxRequests}
	headers := map[string]string{"HH-User-Agent": c.cfg.UserAgent, "Accept": "application/json"}
	if c.cfg.AccessToken != "" {
		headers["Authorization"] = "Bearer " + c.cfg.AccessToken
	}
	seen := map[string]bool{}
	var lastErr error
	for _, area := range c.cfg.Areas {
		for _, query := range c.cfg.Queries {
			for p := 0; p < c.cfg.MaxPages; p++ {
				q := url.Values{"area": {area}, "per_page": {strconv.Itoa(c.cfg.PerPage)}, "page": {strconv.Itoa(p)}, "order_by": {"publication_time"}, "period": {strconv.Itoa(c.cfg.PeriodDays)}}
				if query != "" {
					q.Set("text", query)
				}
				body, err := fetch.Get(ctx, c.client, budget, c.cfg.BaseURL+"/vacancies?"+q.Encode(), headers)
				result.Requests, result.ListRequests, result.RequestsUsed = budget.Used, budget.Used, budget.Used
				if err != nil {
					lastErr = err
					break
				}
				var pg page
				if json.Unmarshal(body, &pg) != nil {
					result.Malformed++
					break
				}
				result.PagesFetched++
				result.Fetched += len(pg.Items)
				for _, v := range pg.Items {
					if seen[v.ID] {
						continue
					}
					item, ok := Normalize(v)
					if !ok {
						result.Malformed++
						continue
					}
					seen[v.ID] = true
					result.Items = append(result.Items, item)
				}
				if p+1 >= pg.Pages {
					break
				}
			}
		}
	}
	result.RemainingRequests = budget.Remaining()
	if len(result.Items) == 0 && lastErr != nil {
		return result, lastErr
	}
	return result, nil // Search results are never a complete snapshot.
}

// Normalize converts one hh search item. Archived items are skipped.
func Normalize(v vacancy) (jobs.ImportedJob, bool) {
	if v.ID == "" || strings.TrimSpace(v.Name) == "" || v.Archived {
		return jobs.ImportedJob{}, false
	}
	link := v.AlternateURL
	if link == "" {
		link = "https://hh.kz/vacancy/" + v.ID
	}
	location := v.Area.Name
	if v.Address != nil && v.Address.City != "" {
		location = v.Address.City
	}
	parts := []string{}
	if t := fetch.HTMLToText(v.Snippet.Responsibility); t != "" {
		parts = append(parts, t)
	}
	if t := fetch.HTMLToText(v.Snippet.Requirement); t != "" {
		parts = append(parts, t)
	}
	item := jobs.ImportedJob{
		Source: Source, ExternalID: v.ID, SourceURL: link, UpstreamSourceName: "hh.kz",
		CompanyNameRaw: strings.TrimSpace(v.Employer.Name), Title: strings.TrimSpace(v.Name),
		LocationRaw: location, CanonicalCityID: locations.Normalize(location),
		Description: strings.Join(parts, "\n\n"), DescriptionKind: "snippet",
		SalaryRaw: salaryText(v),
	}
	if len(v.ProfessionalRoles) > 0 {
		item.Category = v.ProfessionalRoles[0].Name
	}
	if v.Employment != nil {
		item.EmploymentTypeRaw = v.Employment.Name
		item.EmploymentType = map[string]string{"full": "full_time", "part": "part_time", "project": "contract", "probation": "internship", "volunteer": ""}[v.Employment.ID]
	}
	if v.Schedule != nil {
		item.WorkMode = map[string]string{"remote": "remote", "fullDay": "on_site", "shift": "on_site", "flexible": "", "flyInFlyOut": "on_site"}[v.Schedule.ID]
	}
	if t, err := time.Parse("2006-01-02T15:04:05-0700", v.PublishedAt); err == nil {
		utc := t.UTC()
		item.ExternalPublishedAt, item.ExternalUpdatedAt = &utc, &utc
		item.ExternalUpdatedRaw = v.PublishedAt
	}
	return item, true
}

func salaryText(v vacancy) string {
	if v.Salary == nil || (v.Salary.From == nil && v.Salary.To == nil) {
		return ""
	}
	n := func(f *float64) string { return strconv.FormatFloat(*f, 'f', 0, 64) }
	cur := v.Salary.Currency
	if cur == "KZT" {
		cur = "₸"
	}
	switch {
	case v.Salary.From != nil && v.Salary.To != nil:
		return n(v.Salary.From) + "–" + n(v.Salary.To) + " " + cur
	case v.Salary.From != nil:
		return "от " + n(v.Salary.From) + " " + cur
	default:
		return "до " + n(v.Salary.To) + " " + cur
	}
}
