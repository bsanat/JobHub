package assistant

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const claudeModel = "claude-opus-5-5"

// Claude calls the Claude API. Refusals are re-served by a fallback model on
// Anthropic's side ("fallbacks": "default"), so a safety false positive on a
// resume does not end in an error for the user.
type Claude struct {
	client anthropic.Client
}

func NewClaude(apiKey string) *Claude {
	return &Claude{client: anthropic.NewClient(option.WithAPIKey(apiKey))}
}

func (c *Claude) Answer(ctx context.Context, system, user string, resumePDF []byte) (string, error) {
	var blocks []anthropic.BetaContentBlockParamUnion
	if len(resumePDF) > 0 {
		blocks = append(blocks, anthropic.NewBetaDocumentBlock(anthropic.BetaBase64PDFSourceParam{Data: base64.StdEncoding.EncodeToString(resumePDF)}))
	}
	blocks = append(blocks, anthropic.NewBetaTextBlock(user))
	msg, err := c.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     claudeModel,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: system}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(blocks...)},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffortMedium,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: answerSchema},
		},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})
	if err != nil {
		return "", err
	}
	switch msg.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return "", ErrRefused
	case anthropic.BetaStopReasonMaxTokens:
		return "", fmt.Errorf("%w: answer was cut off", ErrBadAnswer)
	}
	for _, block := range msg.Content {
		if text, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			return text.Text, nil
		}
	}
	return "", fmt.Errorf("%w: no text in the answer", ErrBadAnswer)
}
