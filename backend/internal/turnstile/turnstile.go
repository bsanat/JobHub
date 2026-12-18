// Package turnstile checks Cloudflare Turnstile tokens, the captcha on login
// and registration. Without a secret key it is off and lets everyone through.
package turnstile

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const verifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

type Client struct {
	SiteKey string
	secret  string
	url     string
	http    *http.Client
}

// FromEnv reads TURNSTILE_SITE_KEY and TURNSTILE_SECRET_KEY; nil when either is missing.
func FromEnv() *Client {
	site, secret := strings.TrimSpace(os.Getenv("TURNSTILE_SITE_KEY")), strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY"))
	if site == "" || secret == "" {
		return nil
	}
	return New(site, secret, verifyURL)
}

func New(siteKey, secret, endpoint string) *Client {
	return &Client{SiteKey: siteKey, secret: secret, url: endpoint, http: &http.Client{Timeout: 8 * time.Second}}
}

// Verify asks Cloudflare whether the token came from a solved widget on this site.
func (c *Client) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 2048 {
		return false, nil
	}
	form := url.Values{"secret": {c.secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.http.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<16)).Decode(&out); err != nil {
		return false, err
	}
	return out.Success, nil
}
