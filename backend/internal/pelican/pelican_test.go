package pelican

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const validArt = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><circle cx="80" cy="180" r="40" fill="#abc"><animateTransform attributeName="transform" type="rotate" from="0 80 180" to="360 80 180" dur="2s" repeatCount="indefinite"/></circle></svg>`
const validHTML = `<!DOCTYPE html><html><head><title>鹈鹕</title></head><body>` + validArt + `</body></html>`

func TestValidateSVG(t *testing.T) {
	for _, raw := range []string{validArt, "```svg\n" + validArt + "\n```"} {
		out, err := ValidateSVG(raw)
		if err != nil || !strings.Contains(out, "animateTransform") {
			t.Fatalf("valid art rejected: %v", err)
		}
	}
	bad := []string{
		`<svg><script>alert(1)</script><circle r="2"/></svg>`,
		`<svg onload="alert(1)"><circle r="2"/></svg>`,
		`<svg><foreignObject><div>bad</div></foreignObject></svg>`,
		`<svg><image href="https://example.com"/></svg>`,
		`<svg><use href="https://example.com#x"/></svg>`,
		`<svg><use href="#x"><animate attributeName="href" to="javascript:alert(1)"/></use></svg>`,
		`<svg><circle fill="url(//example.com)"/></svg>`,
		`<svg><style>circle{fill:red}</style><circle r="1"/></svg>`,
		`<!DOCTYPE svg [<!ENTITY test SYSTEM "file:///secret">]><svg><text>&test;</text></svg>`,
		`<svg><g/></svg>`,
		`<svg viewBox="0 0 -10 10"><circle r="1"/></svg>`,
		`<svg><circle><animate attributeName="r" begin="click" to="10"/></circle></svg>`,
		validArt + validArt,
	}
	for _, raw := range bad {
		if _, err := ValidateSVG(raw); err == nil {
			t.Errorf("accepted unsafe SVG: %s", raw)
		}
	}
}

func TestSVGAccessibleMetadataIsNotATechnicalFailure(t *testing.T) {
	raw := `<svg xmlns="http://www.w3.org/2000/svg" role="img" aria-labelledby="title desc" aria-label="鹈鹕骑车" viewBox="0 0 620 380"><title id="title">Pelican</title><desc id="desc">Cycling</desc><circle r="10"><animateTransform attributeName="transform" type="rotate" from="0" to="360" dur="2s" repeatCount="indefinite"/></circle></svg>`
	clean, err := ValidateSVG(raw)
	if err != nil {
		t.Fatalf("safe accessibility metadata rejected: %v", err)
	}
	if !strings.Contains(clean, `role="img"`) || !strings.Contains(clean, `aria-labelledby="title desc"`) {
		t.Fatal("lost accessible metadata")
	}
}

func TestDiagnosticCodesDoNotLeakUpstreamSecrets(t *testing.T) {
	r := Run(context.Background(), []int64{1}, func(context.Context, int64) (string, error) {
		return "", errors.New("secret-token-at-upstream.example")
	})
	if len(r.Attempts) != 1 || r.Attempts[0].Error != "upstream_request_failed" {
		t.Fatalf("unsafe failure %+v", r)
	}
	r = Run(context.Background(), []int64{1}, func(context.Context, int64) (string, error) { return `<html><body>No artwork</body></html>`, nil })
	if r.Attempts[0].Error != "html_svg_missing" {
		t.Fatalf("missing SVG failure %+v", r)
	}
}

func TestRunStopsAtFirstRenderableArtworkWithoutJudgingQuality(t *testing.T) {
	seen := map[int64]int{}
	calls := 0
	r := Run(context.Background(), []int64{1, 2, 2, 3}, func(_ context.Context, id int64) (string, error) {
		seen[id]++
		calls++
		if calls == 1 {
			return "", errors.New("upstream failed")
		}
		return validHTML, nil
	})
	if r.Status != "success" || calls != 2 || len(r.Attempts) != 2 {
		t.Fatalf("unexpected round %+v", r)
	}
	if r.HTML == "" || r.SVG != "" {
		t.Fatal("HTML must be preserved, not reduced to SVG")
	}
	for _, n := range seen {
		if n != 1 {
			t.Fatal("account repeated")
		}
	}
}

func TestRunAllFailedAndIncomplete(t *testing.T) {
	r := Run(context.Background(), []int64{1, 2}, func(context.Context, int64) (string, error) { return "broken", nil })
	if r.Status != "failed" || len(r.Attempts) != 2 {
		t.Fatalf("unexpected result %+v", r)
	}
	r = Run(context.Background(), []int64{1}, func(context.Context, int64) (string, error) { return "", ErrSkipped })
	if r.Status != "incomplete" {
		t.Fatalf("skipped != failed: %+v", r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r = Run(ctx, []int64{1}, func(context.Context, int64) (string, error) { t.Fatal("canceled round probed"); return "", nil })
	if r.Status != "incomplete" {
		t.Fatal(r.Status)
	}
	r = Run(context.Background(), nil, nil)
	if r.Status != "unavailable" {
		t.Fatal(r.Status)
	}
}

func TestRunPassesBoundedContext(t *testing.T) {
	Run(context.Background(), []int64{1}, func(ctx context.Context, _ int64) (string, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > AttemptTimeout {
			t.Fatal("unbounded probe")
		}
		return validHTML, nil
	})
}

func TestRunRejectsCompletedArtworkReturnedAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	result := Run(ctx, []int64{1, 2}, func(context.Context, int64) (string, error) {
		calls++
		cancel()
		// A transport can finish draining a valid response after cancellation.
		return validHTML, nil
	})
	if result.Status != "incomplete" || result.HTML != "" || calls != 1 {
		t.Fatalf("published late artwork or continued canceled round: %+v calls=%d", result, calls)
	}
}

func TestResponseTextRejectsErrorsAndUsesAssistantOnly(t *testing.T) {
	text, err := ResponseText([]byte(`{"status":"completed","output":[{"type":"reasoning","content":[{"type":"output_text","text":"secret"}]},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"svg"}]}]}`))
	if err != nil || text != "svg" {
		t.Fatal(text, err)
	}
	if _, err := ResponseText([]byte(`{"status":"incomplete","output_text":"svg"}`)); err == nil {
		t.Fatal("accepted truncated response")
	}
}

func TestPelicanDeadlineAndRetry(t *testing.T) {
	calls := 0
	result := RunWithTimeout(context.Background(), []int64{863, 876}, 10*time.Millisecond, func(ctx context.Context, id int64) (string, error) {
		calls++
		if calls == 1 {
			<-ctx.Done()
			return validHTML, nil
		}
		return validHTML, nil
	})
	if result.Status != "success" || len(result.Attempts) != 2 || result.Attempts[0].Error != "request_timeout" || result.Attempts[0].AccountID == result.Attempts[1].AccountID {
		t.Fatalf("timeout did not switch account: %+v", result)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	result = Run(ctx, []int64{1, 2}, func(ctx context.Context, id int64) (string, error) { <-ctx.Done(); return validHTML, nil })
	if result.Status != "incomplete" || len(result.Attempts) != 1 || result.Attempts[0].Error != "round_timeout" || result.HTML != "" {
		t.Fatalf("missing final attempt: %+v", result)
	}
	result = Run(context.Background(), []int64{3}, func(context.Context, int64) (string, error) { return "", ErrAccountBusy })
	if result.Status != "incomplete" || len(result.Attempts) != 1 || result.Attempts[0].Error != "account_busy" {
		t.Fatalf("missing busy reason: %+v", result)
	}
	_, err := StreamText([]byte(`data: {"type":"response.incomplete","response":{"incomplete_details":{"reason":"max_output_tokens"}}}`))
	if err != Failure("output_limit") {
		t.Fatalf("expected output limit, got %v", err)
	}
}
