package pelican

import (
	"encoding/json"
	"strings"
	"testing"
)

func streamEvent(v any) string {
	b, _ := json.Marshal(v)
	return "data: " + string(b) + "\n\n"
}

func TestStreamTextAssemblesCompletedHTMLWithoutDuplicates(t *testing.T) {
	text := "<html><body><svg><circle r=\"1\"/></svg></body></html>"
	raw := ": ping\n\nevent: response.output_text.delta\n" + streamEvent(map[string]any{"type": "response.output_text.delta", "delta": text[:20]}) +
		streamEvent(map[string]any{"type": "response.reasoning_summary_text.delta", "delta": "private reasoning"}) +
		streamEvent(map[string]any{"type": "response.output_text.delta", "delta": text[20:]}) +
		streamEvent(map[string]any{"type": "response.output_text.done", "text": text}) +
		streamEvent(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output_text": text}}) + "data: [DONE]\n\n"
	got, err := StreamText([]byte(raw))
	if err != nil || got != text {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestStreamTextRequiresSuccessfulTerminalEvent(t *testing.T) {
	delta := streamEvent(map[string]any{"type": "response.output_text.delta", "delta": "<html><svg/></html>"})
	for _, end := range []string{"", "data: [DONE]\n\n", streamEvent(map[string]any{"type": "response.failed"}), streamEvent(map[string]any{"type": "response.incomplete"}), streamEvent(map[string]any{"type": "error", "error": map[string]string{"message": "secret"}}), streamEvent(map[string]any{"type": "response.completed", "response": map[string]string{"status": "incomplete"}})} {
		if _, err := StreamText([]byte(delta + end)); err == nil {
			t.Fatalf("accepted partial or failed stream %s", end)
		}
	}
}

func TestStreamTextUsesDeltasWhenCompletedPayloadOmitsText(t *testing.T) {
	raw := streamEvent(map[string]any{"type": "response.output_text.delta", "output_index": 1, "delta": "second"}) +
		streamEvent(map[string]any{"type": "response.output_text.delta", "output_index": 0, "delta": "first"}) +
		streamEvent(map[string]any{"type": "response.output_text.done", "output_index": 0, "text": "first"}) +
		streamEvent(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{}}})
	got, err := StreamText([]byte(strings.ReplaceAll(raw, "\n", "\r\n")))
	if err != nil || got != "firstsecond" {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestStreamTextBoundsMemoryAndRejectsInvalidJSON(t *testing.T) {
	for _, raw := range []string{strings.Repeat("x", MaxStreamBytes+1), "data: {broken}\n\n", streamEvent(map[string]any{"type": "response.output_text.delta", "delta": strings.Repeat("x", MaxHTMLBytes+1)})} {
		if _, err := StreamText([]byte(raw)); err == nil {
			t.Fatal("accepted oversized or invalid stream")
		}
	}
}
