package assistant

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultGeminiModel follows Google's newest Flash model. When Google answers
// that it is overloaded, the request goes to the fallback models in turn.
const DefaultGeminiModel = "gemini-flash-lite-latest"

var geminiFallbacks = []string{"gemini-3.5-flash", "gemini-flash-latest"}

// errOverloaded marks a temporary refusal worth retrying on another model.
var errOverloaded = errors.New("gemini model is overloaded")

// ErrQuota means the key has used up its requests for now.
var ErrQuota = errors.New("gemini quota exceeded")

const geminiURL = "https://generativelanguage.googleapis.com/v1beta/models/"

// Gemini calls the Gemini API (Google AI Studio key) and asks for JSON that
// follows answerSchema.
type Gemini struct {
	Key   string
	Model string
	// Fallbacks are tried in order when Model is overloaded.
	Fallbacks []string
	// ThinkingLevel limits how long the model reasons before answering
	// ("minimal", "low", "medium", "high"); empty leaves the model default.
	ThinkingLevel string
	// RetryDelay is the pause before retrying a busy first model; negative
	// turns the retry off.
	RetryDelay time.Duration
	Client     *http.Client
	URL        string // tests point it at a fake server
}

func NewGemini(key, model string) *Gemini {
	if model == "" {
		model = DefaultGeminiModel
	}
	return &Gemini{Key: key, Model: model, Fallbacks: geminiFallbacks, Client: &http.Client{Timeout: 140 * time.Second}, URL: geminiURL, ThinkingLevel: "low"}
}

func (g *Gemini) Answer(ctx context.Context, system, user string, resumePDF []byte, schema map[string]any) (string, error) {
	if len(resumePDF) == 0 {
		return g.AnswerFiles(ctx, system, user, nil, schema)
	}
	return g.AnswerFiles(ctx, system, user, [][]byte{resumePDF}, schema)
}

func (g *Gemini) AnswerFiles(ctx context.Context, system, user string, pdfs [][]byte, schema map[string]any) (string, error) {
	var err error
	models := append([]string{g.Model}, g.Fallbacks...)
	for i, model := range models {
		var text string
		text, err = g.answer(ctx, model, system, user, pdfs, schema)
		if errors.Is(err, errOverloaded) && i == 0 && g.RetryDelay >= 0 {
			// Busy spells on the fast model are short; one retry usually beats
			// falling back to a slower model.
			delay := g.RetryDelay
			if delay == 0 {
				delay = 2 * time.Second
			}
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(delay):
			}
			text, err = g.answer(ctx, model, system, user, pdfs, schema)
		}
		if !errors.Is(err, errOverloaded) {
			return text, err
		}
	}
	return "", err
}

type geminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *geminiInlineData `json:"inline_data,omitempty"`
}

type geminiInlineData struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

func (g *Gemini) answer(ctx context.Context, model, system, user string, pdfs [][]byte, schema map[string]any) (string, error) {
	var parts []geminiPart
	for i, pdf := range pdfs {
		if len(pdfs) > 1 {
			parts = append(parts, geminiPart{Text: fmt.Sprintf("Attached PDF %d:", i+1)})
		}
		parts = append(parts, geminiPart{InlineData: &geminiInlineData{MimeType: "application/pdf", Data: base64.StdEncoding.EncodeToString(pdf)}})
	}
	parts = append(parts, geminiPart{Text: user})
	body, err := json.Marshal(map[string]any{
		"system_instruction": geminiContent{Parts: []geminiPart{{Text: system}}},
		"contents":           []geminiContent{{Role: "user", Parts: parts}},
		"generationConfig":   g.generationConfig(schema),
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.URL+model+":generateContent", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.Key)
	resp, err := g.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	var out struct {
		Candidates []struct {
			Content      geminiContent `json:"content"`
			FinishReason string        `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("gemini: HTTP %d: %w", resp.StatusCode, err)
	}
	if resp.StatusCode == http.StatusBadRequest && len(pdfs) > 0 && strings.Contains(out.Error.Message, "media data") {
		return "", fmt.Errorf("%w: %s", ErrBadFile, out.Error.Message)
	}
	// Overloaded, or a model Google has retired for this key: try the next one.
	if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusInternalServerError || resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("%w: %s: HTTP %d %s", errOverloaded, model, resp.StatusCode, out.Error.Message)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return "", fmt.Errorf("%w: HTTP 429 %s", ErrQuota, out.Error.Message)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gemini: HTTP %d %s: %s", resp.StatusCode, out.Error.Status, out.Error.Message)
	}
	if out.PromptFeedback.BlockReason != "" {
		return "", ErrRefused
	}
	if len(out.Candidates) == 0 {
		return "", fmt.Errorf("%w: no candidates", ErrBadAnswer)
	}
	c := out.Candidates[0]
	switch c.FinishReason {
	case "SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII", "RECITATION":
		return "", ErrRefused
	case "MAX_TOKENS":
		return "", fmt.Errorf("%w: answer was cut off", ErrBadAnswer)
	}
	var text strings.Builder
	for _, p := range c.Content.Parts {
		text.WriteString(p.Text)
	}
	if text.Len() == 0 {
		return "", fmt.Errorf("%w: empty answer (%s)", ErrBadAnswer, c.FinishReason)
	}
	return text.String(), nil
}

func (g *Gemini) generationConfig(schema map[string]any) map[string]any {
	cfg := map[string]any{
		"responseMimeType":   "application/json",
		"responseJsonSchema": schema,
		"maxOutputTokens":    16000,
	}
	if g.ThinkingLevel != "" {
		cfg["thinkingConfig"] = map[string]any{"thinkingLevel": g.ThinkingLevel}
	}
	return cfg
}
