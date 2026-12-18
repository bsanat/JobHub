package threadspublisher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultGraphURL = "https://graph.threads.net"

// ErrTokenInvalid means Threads rejected the access token (expired, revoked or
// the tester invite was removed).
var ErrTokenInvalid = errors.New("threads access token is invalid")

// APIError is an error answer from the Threads API. Such an answer means the
// request was refused, so nothing was posted.
type APIError struct {
	Status  int
	Code    int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("threads api %d (code %d): %s", e.Status, e.Code, e.Message)
}

// Client calls the official Threads Graph API.
type Client struct {
	HTTP    *http.Client
	BaseURL string
}

func NewClient() *Client {
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second}, BaseURL: defaultGraphURL}
}

type Profile struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

// Me returns the account the token belongs to.
func (c *Client) Me(ctx context.Context, token string) (Profile, error) {
	var out Profile
	err := c.call(ctx, http.MethodGet, "/v1.0/me", url.Values{"fields": {"id,username"}, "access_token": {token}}, &out)
	if err == nil && out.ID == "" {
		err = errors.New("threads api returned no account id")
	}
	return out, err
}

// Post is one text post with an optional link preview and topic.
type Post struct {
	Text     string
	Link     string
	TopicTag string
	// Attachment is a long text (up to 10 000 characters) shown under the post.
	Attachment string
	// ReplyTo makes the post a reply (comment) to this post id.
	ReplyTo string
}

// CreateContainer prepares a text post. Nothing is visible until Publish.
func (c *Client) CreateContainer(ctx context.Context, token, userID string, post Post) (string, error) {
	form := url.Values{"media_type": {"TEXT"}, "text": {post.Text}, "access_token": {token}}
	if post.Link != "" {
		form.Set("link_attachment", post.Link)
	}
	if post.TopicTag != "" {
		form.Set("topic_tag", post.TopicTag)
	}
	if post.Attachment != "" {
		raw, _ := json.Marshal(map[string]string{"plaintext": post.Attachment})
		form.Set("text_attachment", string(raw))
	}
	if post.ReplyTo != "" {
		form.Set("reply_to_id", post.ReplyTo)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, http.MethodPost, "/v1.0/"+url.PathEscape(userID)+"/threads", form, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("threads api returned no container id")
	}
	return out.ID, nil
}

// Publish makes a prepared container public and returns the post id.
func (c *Client) Publish(ctx context.Context, token, userID, containerID string) (string, error) {
	form := url.Values{"creation_id": {containerID}, "access_token": {token}}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, http.MethodPost, "/v1.0/"+url.PathEscape(userID)+"/threads_publish", form, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("threads api returned no post id")
	}
	return out.ID, nil
}

// Refresh exchanges a long-lived token (at least a day old) for a new one
// valid for another 60 days.
func (c *Client) Refresh(ctx context.Context, token string) (string, time.Duration, error) {
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	err := c.call(ctx, http.MethodGet, "/refresh_access_token", url.Values{"grant_type": {"th_refresh_token"}, "access_token": {token}}, &out)
	if err != nil {
		return "", 0, err
	}
	if out.AccessToken == "" {
		return "", 0, errors.New("threads api returned no refreshed token")
	}
	return out.AccessToken, time.Duration(out.ExpiresIn) * time.Second, nil
}

func (c *Client) call(ctx context.Context, method, path string, values url.Values, out any) error {
	endpoint := strings.TrimRight(c.BaseURL, "/") + path
	var body io.Reader
	if method == http.MethodGet {
		endpoint += "?" + values.Encode()
	} else {
		body = strings.NewReader(values.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// Never wrap the request error: its URL carries the access token.
		return errors.New("threads api request failed")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return errors.New("threads api response could not be read")
	}
	if resp.StatusCode >= 300 {
		var envelope struct {
			Error struct {
				Message string `json:"message"`
				Code    int    `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &envelope)
		apiErr := &APIError{Status: resp.StatusCode, Code: envelope.Error.Code, Message: envelope.Error.Message}
		if apiErr.Message == "" {
			apiErr.Message = http.StatusText(resp.StatusCode)
		}
		if envelope.Error.Code == 190 {
			return fmt.Errorf("%w: %s", ErrTokenInvalid, apiErr.Message)
		}
		return apiErr
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("threads api returned invalid JSON")
	}
	return nil
}
