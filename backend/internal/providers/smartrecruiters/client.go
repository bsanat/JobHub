// Package smartrecruiters collects a company's public postings from the
// SmartRecruiters Posting API (api.smartrecruiters.com/v1/companies/<id>/postings).
package smartrecruiters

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

type Client struct {
	company, display, baseURL, country string
	maxPages                           int
	client                             *http.Client
}

func NewClient(company, display string, client *http.Client) *Client {
	return &Client{company: company, display: display, baseURL: "https://api.smartrecruiters.com", maxPages: 5, client: client}
}

func (c *Client) WithBaseURL(u string) *Client { c.baseURL = u; return c }

// WithCountry asks the API for one country only (ISO code such as "kz").
func (c *Client) WithCountry(code string) *Client { c.country = strings.ToLower(code); return c }
func (c *Client) Source() string                  { return "smartrecruiters:" + c.company }

type page struct {
	TotalFound int `json:"totalFound"`
	Content    []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		ReleasedDate string `json:"releasedDate"`
		Location     struct {
			City    string `json:"city"`
			Country string `json:"country"`
			Remote  bool   `json:"remote"`
			Hybrid  bool   `json:"hybrid"`
		} `json:"location"`
		Company struct {
			Name       string `json:"name"`
			Identifier string `json:"identifier"`
		} `json:"company"`
		TypeOfEmployment struct {
			Label string `json:"label"`
		} `json:"typeOfEmployment"`
		Function struct {
			Label string `json:"label"`
		} `json:"function"`
	} `json:"content"`
}

func (c *Client) Collect(ctx context.Context) (providers.Result, error) {
	budget := &fetch.Budget{Max: c.maxPages}
	result := providers.Result{MaxRequests: c.maxPages, Complete: true}
	for offset := 0; ; offset += 100 {
		body, err := fetch.Get(ctx, c.client, budget, c.baseURL+"/v1/companies/"+url.PathEscape(c.company)+"/postings?limit=100&offset="+strconv.Itoa(offset)+c.countryParam(), map[string]string{"Accept": "application/json"})
		result.Requests, result.ListRequests, result.RequestsUsed = budget.Used, budget.Used, budget.Used
		if err != nil {
			result.Complete = false
			if len(result.Items) == 0 {
				return result, err
			}
			break
		}
		var pg page
		if json.Unmarshal(body, &pg) != nil {
			return result, providers.Failure("PROVIDER_RESPONSE_INVALID")
		}
		result.PagesFetched++
		result.Fetched += len(pg.Content)
		for _, p := range pg.Content {
			if p.ID == "" || strings.TrimSpace(p.Name) == "" {
				result.Malformed++
				result.Complete = false
				continue
			}
			company := p.Company.Name
			if company == "" {
				company = c.display
			}
			item := jobs.ImportedJob{
				Source: c.Source(), ExternalID: p.ID, SourceURL: "https://jobs.smartrecruiters.com/" + url.PathEscape(c.company) + "/" + url.PathEscape(p.ID),
				UpstreamSourceName: c.display, CompanyNameRaw: company, Title: strings.TrimSpace(p.Name),
				LocationRaw: p.Location.City, CanonicalCityID: locations.Normalize(p.Location.City),
				DescriptionKind: "snippet", Description: strings.TrimSpace(p.Function.Label), EmploymentTypeRaw: p.TypeOfEmployment.Label, Category: p.Function.Label,
			}
			if p.Location.Remote {
				item.WorkMode = "remote"
			} else if p.Location.Hybrid {
				item.WorkMode = "hybrid"
			}
			if t, err := time.Parse(time.RFC3339, p.ReleasedDate); err == nil {
				utc := t.UTC()
				item.ExternalPublishedAt, item.ExternalUpdatedAt = &utc, &utc
			}
			result.Items = append(result.Items, item)
		}
		if offset+100 >= pg.TotalFound || len(pg.Content) == 0 {
			break
		}
		if budget.Remaining() == 0 {
			result.Complete = false
			break
		}
	}
	result.RemainingRequests = budget.Remaining()
	return result, nil
}

func (c *Client) countryParam() string {
	if c.country == "" {
		return ""
	}
	return "&country=" + url.QueryEscape(c.country)
}
