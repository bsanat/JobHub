// Package jsonld collects vacancies from company career pages that publish
// schema.org JobPosting markup (the format Google for Jobs reads). It reads a
// listing page, follows links to vacancy pages and keeps each page's
// JobPosting objects. robots.txt is respected.
package jsonld

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"jobhub-ai/backend/internal/jobs"
	"jobhub-ai/backend/internal/locations"
	"jobhub-ai/backend/internal/providers"
	"jobhub-ai/backend/internal/providers/fetch"
)

type Config struct {
	Slug        string   `json:"slug"`
	Company     string   `json:"company"`
	ListingURLs []string `json:"listing_urls"`
	// LinkPattern selects vacancy links on the listing pages, e.g. "/careers/vacancy/".
	LinkPattern string `json:"link_pattern"`
	MaxDetails  int    `json:"max_details"`
	// KazakhstanOnly keeps postings located in Kazakhstan (global employers).
	KazakhstanOnly bool `json:"kazakhstan_only,omitempty"`
	// SitemapURLs list vacancy pages for sites whose listing is rendered by JavaScript.
	SitemapURLs []string `json:"sitemap_urls,omitempty"`
	// DefaultCity is used when a posting names no Kazakhstan city (e.g. "almaty").
	DefaultCity string `json:"default_city,omitempty"`
}

type Client struct {
	cfg     Config
	pattern *regexp.Regexp
	client  *http.Client
}

func NewClient(cfg Config, client *http.Client) (*Client, error) {
	if !regexp.MustCompile(`^[a-z0-9-]{2,40}$`).MatchString(cfg.Slug) || len(cfg.ListingURLs)+len(cfg.SitemapURLs) == 0 || (cfg.DefaultCity != "" && !locations.Valid(cfg.DefaultCity)) {
		return nil, providers.Failure("INVALID_SOURCE_CONFIG")
	}
	if cfg.MaxDetails <= 0 || cfg.MaxDetails > 200 {
		cfg.MaxDetails = 50
	}
	c := &Client{cfg: cfg, client: client}
	if cfg.LinkPattern != "" {
		p, err := regexp.Compile(cfg.LinkPattern)
		if err != nil {
			return nil, providers.Failure("INVALID_SOURCE_CONFIG")
		}
		c.pattern = p
	}
	return c, nil
}

func (c *Client) Source() string { return "careers:" + c.cfg.Slug }

var (
	ldScript   = regexp.MustCompile(`(?is)<script[^>]+type\s*=\s*["']application/ld\+json["'][^>]*>(.*?)</script>`)
	anchor     = regexp.MustCompile(`(?is)<a\s[^>]*href\s*=\s*["']([^"'#]+)["']`)
	sitemapLoc = regexp.MustCompile(`(?is)<loc>\s*([^<\s]+)\s*</loc>`)
)

func (c *Client) Collect(ctx context.Context) (providers.Result, error) {
	budget := &fetch.Budget{Max: (len(c.cfg.ListingURLs)+len(c.cfg.SitemapURLs))*2 + c.cfg.MaxDetails}
	result := providers.Result{MaxRequests: budget.Max, Complete: true}
	robots := map[string]fetch.Robots{}
	allowed := func(u *url.URL) bool {
		r, ok := robots[u.Host]
		if !ok {
			r = fetch.LoadRobots(ctx, c.client, budget, u)
			robots[u.Host] = r
		}
		return r.Allowed(u.EscapedPath())
	}
	seenItem, seenLink := map[string]bool{}, map[string]bool{}
	add := func(page *url.URL, body []byte) {
		for _, p := range ExtractPostings(body) {
			item, ok := c.normalize(p, page)
			if !ok {
				result.Malformed++
				continue
			}
			if !seenItem[item.ExternalID] {
				seenItem[item.ExternalID] = true
				result.Items = append(result.Items, item)
			}
		}
	}
	var details []*url.URL
	var lastErr error
	for _, raw := range c.cfg.ListingURLs {
		listing, err := url.Parse(raw)
		if err != nil || (listing.Scheme != "https" && listing.Scheme != "http") || listing.Host == "" {
			return result, providers.Failure("INVALID_SOURCE_CONFIG")
		}
		if !allowed(listing) {
			result.Skipped++
			continue
		}
		body, err := fetch.Get(ctx, c.client, budget, listing.String(), nil)
		if err != nil {
			lastErr = err
			result.Complete = false
			continue
		}
		result.PagesFetched++
		add(listing, body)
		if c.pattern == nil {
			continue
		}
		for _, m := range anchor.FindAllSubmatch(body, -1) {
			link, err := listing.Parse(html.UnescapeString(string(m[1])))
			if err != nil || link.Host != listing.Host || !c.pattern.MatchString(link.Path) {
				continue
			}
			link.Fragment = ""
			if !seenLink[link.String()] {
				seenLink[link.String()] = true
				details = append(details, link)
			}
		}
	}
	for _, raw := range c.cfg.SitemapURLs {
		sitemap, err := url.Parse(raw)
		if err != nil || (sitemap.Scheme != "https" && sitemap.Scheme != "http") || sitemap.Host == "" || c.pattern == nil {
			return result, providers.Failure("INVALID_SOURCE_CONFIG")
		}
		if !allowed(sitemap) {
			result.Skipped++
			continue
		}
		body, err := fetch.Get(ctx, c.client, budget, sitemap.String(), nil)
		if err != nil {
			lastErr = err
			result.Complete = false
			continue
		}
		result.PagesFetched++
		for _, m := range sitemapLoc.FindAllSubmatch(body, -1) {
			link, err := url.Parse(html.UnescapeString(string(m[1])))
			if err != nil || link.Host != sitemap.Host || !c.pattern.MatchString(link.Path) || seenLink[link.String()] {
				continue
			}
			seenLink[link.String()] = true
			details = append(details, link)
		}
	}
	for _, link := range details {
		if budget.Remaining() == 0 {
			result.Complete = false
			break
		}
		if !allowed(link) {
			result.Skipped++
			continue
		}
		body, err := fetch.Get(ctx, c.client, budget, link.String(), nil)
		result.DetailRequests++
		if err != nil {
			result.DetailUnavailable++
			result.Complete = false
			continue
		}
		add(link, body)
	}
	result.Requests, result.RequestsUsed, result.RemainingRequests = budget.Used, budget.Used, budget.Remaining()
	result.Fetched = len(result.Items) + result.Malformed
	if result.Malformed > 0 {
		result.Complete = false
	}
	if len(result.Items) == 0 && lastErr != nil {
		return result, lastErr
	}
	return result, nil
}

// ExtractPostings returns every JobPosting object in a page's JSON-LD blocks,
// including ones nested in arrays, @graph or ItemList.
func ExtractPostings(page []byte) []map[string]any {
	out := []map[string]any{}
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case []any:
			for _, x := range t {
				walk(x)
			}
		case map[string]any:
			if isType(t["@type"], "JobPosting") {
				out = append(out, t)
				return
			}
			for _, key := range []string{"@graph", "itemListElement", "item", "mainEntity"} {
				if x, ok := t[key]; ok {
					walk(x)
				}
			}
		}
	}
	for _, m := range ldScript.FindAllSubmatch(page, -1) {
		var v any
		if json.Unmarshal([]byte(strings.TrimSpace(html.UnescapeString(string(m[1])))), &v) == nil {
			walk(v)
		}
	}
	return out
}

func (c *Client) normalize(p map[string]any, page *url.URL) (jobs.ImportedJob, bool) {
	title := strings.TrimSpace(html.UnescapeString(str(p["title"])))
	if title == "" {
		return jobs.ImportedJob{}, false
	}
	link := page.String()
	if u, err := page.Parse(str(p["url"])); err == nil && str(p["url"]) != "" && (u.Scheme == "https" || u.Scheme == "http") {
		link = u.String()
	}
	id := identifier(p["identifier"])
	if id == "" {
		sum := sha1.Sum([]byte(link + "|" + title))
		id = hex.EncodeToString(sum[:10])
	}
	company := c.cfg.Company
	if org, ok := p["hiringOrganization"].(map[string]any); ok && str(org["name"]) != "" {
		company = str(org["name"])
	}
	location := jobLocation(p["jobLocation"])
	if locations.Normalize(location) == "" && c.cfg.DefaultCity != "" {
		location = locations.Name(c.cfg.DefaultCity, "ru")
	}
	item := jobs.ImportedJob{
		Source: c.Source(), ExternalID: fetch.Truncate(id, 200), SourceURL: link, UpstreamSourceName: c.cfg.Company,
		CompanyNameRaw: company, Title: fetch.Truncate(title, 300), LocationRaw: location, CanonicalCityID: locations.Normalize(location),
		Description: fetch.Truncate(fetch.HTMLToText(str(p["description"])), 20000), DescriptionKind: "full",
		SalaryRaw: salary(p["baseSalary"]),
	}
	types := strings.ToUpper(strings.Join(strs(p["employmentType"]), ","))
	for key, value := range map[string]string{"INTERN": "internship", "TEMPORARY": "temporary", "CONTRACTOR": "contract", "PART_TIME": "part_time", "FULL_TIME": "full_time"} {
		if strings.Contains(types, key) && item.EmploymentType == "" {
			// Keep the raw value only when it is a schema.org type, not template noise like " Array ".
			item.EmploymentType, item.EmploymentTypeRaw = value, types
		}
	}
	if strings.EqualFold(str(p["jobLocationType"]), "TELECOMMUTE") {
		item.WorkMode = "remote"
	}
	if t := date(str(p["datePosted"])); t != nil {
		item.ExternalPublishedAt, item.ExternalUpdatedAt = t, t
		item.ExternalUpdatedRaw = str(p["datePosted"])
	}
	item.ExternalExpiresAt = date(str(p["validThrough"]))
	if len([]rune(item.Description)) < 40 {
		item.DescriptionKind = "snippet"
	}
	return item, true
}

func isType(v any, want string) bool {
	for _, s := range strs(v) {
		if strings.EqualFold(strings.TrimPrefix(s, "schema:"), want) {
			return true
		}
	}
	return false
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func strs(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		out := []string{}
		for _, x := range t {
			if s := str(x); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func identifier(v any) string {
	if m, ok := v.(map[string]any); ok {
		return str(m["value"])
	}
	return str(v)
}

// jobLocation returns the posting's city, preferring a Kazakhstan city when a
// vacancy lists several (Москва, Алматы → Алматы).
func jobLocation(v any) string {
	all := localities(v)
	for _, l := range all {
		if locations.Normalize(l) != "" {
			return l
		}
	}
	if len(all) > 0 {
		return all[0]
	}
	return ""
}

func localities(v any) []string {
	switch t := v.(type) {
	case []any:
		out := []string{}
		for _, x := range t {
			out = append(out, localities(x)...)
		}
		return out
	case map[string]any:
		if a, ok := t["address"].(map[string]any); ok {
			if s := str(a["addressLocality"]); s != "" {
				return []string{s}
			}
			if s := str(a["addressRegion"]); s != "" {
				return []string{s}
			}
			return nil
		}
		if s := str(t["address"]); s != "" {
			return []string{s}
		}
	}
	return nil
}

func salary(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	cur := str(m["currency"])
	if cur == "KZT" {
		cur = "₸"
	}
	val, _ := m["value"].(map[string]any)
	if val == nil {
		return ""
	}
	lo, hi, one := str(val["minValue"]), str(val["maxValue"]), str(val["value"])
	switch {
	case lo != "" && hi != "":
		return lo + "–" + hi + " " + cur
	case lo != "":
		return "от " + lo + " " + cur
	case one != "":
		return one + " " + cur
	}
	return ""
}

func date(s string) *time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05.999999", "2006-01-02"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			utc := t.UTC()
			return &utc
		}
	}
	return nil
}
