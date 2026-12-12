// Package lever collects a company's public postings from the Lever job
// board API (api.lever.co/v0/postings/<company>), which companies publish for
// exactly this use.
package lever

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"jobhub-ai/backend/internal/jobs"
	"jobhub-ai/backend/internal/locations"
	"jobhub-ai/backend/internal/providers"
	"jobhub-ai/backend/internal/providers/fetch"
)

type Client struct {
	company, display, baseURL string
	client                    *http.Client
}

func NewClient(company, display string, client *http.Client) *Client {
	return &Client{company: company, display: display, baseURL: "https://api.lever.co", client: client}
}

func (c *Client) WithBaseURL(u string) *Client { c.baseURL = u; return c }
func (c *Client) Source() string               { return "lever:" + c.company }

type posting struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	HostedURL  string `json:"hostedUrl"`
	CreatedAt  int64  `json:"createdAt"`
	Categories struct {
		Location   string `json:"location"`
		Commitment string `json:"commitment"`
		Team       string `json:"team"`
	} `json:"categories"`
	DescriptionPlain string `json:"descriptionPlain"`
	AdditionalPlain  string `json:"additionalPlain"`
	Lists            []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	WorkplaceType string `json:"workplaceType"`
}

func (c *Client) Collect(ctx context.Context) (providers.Result, error) {
	budget := &fetch.Budget{Max: 1}
	body, err := fetch.Get(ctx, c.client, budget, c.baseURL+"/v0/postings/"+url.PathEscape(c.company)+"?mode=json", nil)
	result := providers.Result{Requests: budget.Used, ListRequests: budget.Used, RequestsUsed: budget.Used, MaxRequests: 1}
	if err != nil {
		return result, err
	}
	var postings []posting
	if json.Unmarshal(body, &postings) != nil {
		return result, providers.Failure("PROVIDER_RESPONSE_INVALID")
	}
	result.PagesFetched, result.Fetched = 1, len(postings)
	for _, p := range postings {
		if p.ID == "" || strings.TrimSpace(p.Text) == "" || p.HostedURL == "" {
			result.Malformed++
			continue
		}
		parts := []string{strings.TrimSpace(p.DescriptionPlain)}
		for _, l := range p.Lists {
			parts = append(parts, l.Text+"\n"+fetch.HTMLToText(l.Content))
		}
		parts = append(parts, strings.TrimSpace(p.AdditionalPlain))
		item := jobs.ImportedJob{
			Source: c.Source(), ExternalID: p.ID, SourceURL: p.HostedURL, UpstreamSourceName: c.display,
			CompanyNameRaw: c.display, Title: strings.TrimSpace(p.Text), LocationRaw: p.Categories.Location,
			CanonicalCityID: locations.Normalize(p.Categories.Location), Description: strings.TrimSpace(strings.Join(parts, "\n\n")),
			DescriptionKind: "full", EmploymentTypeRaw: p.Categories.Commitment, Category: p.Categories.Team,
			WorkMode: map[string]string{"remote": "remote", "hybrid": "hybrid", "on-site": "on_site", "onsite": "on_site"}[strings.ToLower(p.WorkplaceType)],
		}
		if p.CreatedAt > 0 {
			t := time.UnixMilli(p.CreatedAt).UTC()
			item.ExternalPublishedAt, item.ExternalUpdatedAt = &t, &t
		}
		result.Items = append(result.Items, item)
	}
	result.Complete = result.Malformed == 0 // The board lists every open posting.
	return result, nil
}
