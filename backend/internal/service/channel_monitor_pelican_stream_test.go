//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pelican"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestPelicanStreamingGatewayCollectsCompleteHTML(t *testing.T) {
	art := `<html><body><svg><circle r="2"/></svg></body></html>`
	encode := func(v any) string {
		b, err := json.Marshal(v)
		require.NoError(t, err)
		return "data: " + string(b) + "\n\n"
	}
	stream := encode(map[string]any{"type": "response.output_text.delta", "delta": art}) +
		encode(map[string]any{"type": "response.completed", "response": map[string]any{"id": "resp_pelican", "status": "completed", "model": pelican.Model, "output": []any{map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": art}}}}, "usage": map[string]int{"input_tokens": 5, "output_tokens": 20}}}) + "data: [DONE]\n\n"
	for _, truncated := range []bool{false, true} {
		t.Run(map[bool]string{false: "complete", true: "truncated"}[truncated], func(t *testing.T) {
			payload := stream
			if truncated {
				payload = encode(map[string]any{"type": "response.output_text.delta", "delta": art})
			}
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(payload))}}
			gateway := newOpenAIImageGenerationControlTestService(upstream)
			account := newOpenAIImageGenerationControlTestAccount()
			account.Extra = map[string]any{"openai_passthrough": true}
			s := &ChannelMonitorIntelligence{accountTest: &AccountTestService{openaiGatewayService: gateway}}
			effort := "medium"
			if truncated {
				effort = "high"
			}
			text, err := s.pelicanAccountRequest(context.Background(), account, &APIKey{ID: 1}, "gpt-6.3-astra", "Draw a cycling pelican as an HTML document", effort)
			require.Equal(t, "Draw a cycling pelican as an HTML document", gjson.GetBytes(upstream.lastBody, "input").String())
			require.Equal(t, "gpt-6.3-astra", gjson.GetBytes(upstream.lastBody, "model").String())
			require.True(t, gjson.GetBytes(upstream.lastBody, "stream").Bool())
			require.Equal(t, effort, gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
			if truncated {
				require.Error(t, err)
				require.Empty(t, text)
			} else {
				require.NoError(t, err)
				require.Equal(t, art, text)
			}
		})
	}
}
