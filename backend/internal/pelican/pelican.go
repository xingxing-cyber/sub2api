// Package pelican implements a bounded visual probe without grading artwork.
package pelican

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	Model          = "gpt-6.2-sol"
	AstraModel     = "gpt-6.2-astra"
	Interval       = time.Hour
	HistoryLimit   = 5
	AttemptTimeout = 12 * time.Minute
	RoundTimeout   = 25 * time.Minute
	MaxSVGBytes    = 64 * 1024
	PromptVersion  = 3
	Prompt         = `创建一个完整、可独立运行的 HTML，用 SVG、CSS 和 JavaScript
绘制一只鹈鹕骑自行车的精致 2D 动画。

采用复古海岸明信片风格，配色柔和、构图协调。鹈鹕是画面主体，
具有清晰的长喙、喉囊和羽毛层次，戴骑行帽、系红围巾。
自行车结构合理，包含辐条、链条、脚踏、挡泥板、车灯和邮袋。

实现自然的骑行动作：双腿交替踩踏，脚始终贴合踏板，
车轮旋转与道路移动协调，身体轻微起伏，围巾随风摆动。

背景包含海湾、灯塔、帆船、云和海鸟，通过不同移动速度形成景深。
加入细腻的渐变、阴影和纸张质感，但避免装饰抢过主体。

提供暂停/继续和速度调节，适配不同屏幕。
所有资源内嵌，不依赖外部库。认真处理造型、比例和动画细节。`
)

func Models() []string { return []string{Model, AstraModel} }

// Model IDs may include provider prefixes, but not patterns or whitespace.
var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/+@-]{0,127}$`)

func SupportsModel(model string) bool { return modelID.MatchString(model) }

var ErrAccountBusy = errors.New("account concurrency full")
var ErrSkipped = errors.New("account temporarily unavailable")

// Failure stores a bounded diagnostic category, never an upstream URL, token
// or raw error body. It is for administrator logs and is not public artwork.
type Failure string

func (f Failure) Error() string { return string(f) }

func failureCode(err error) string {
	var failure Failure
	if errors.As(err, &failure) {
		return string(failure)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request_timeout"
	}
	return "upstream_request_failed"
}

type Attempt struct {
	AccountID  int64  `json:"account_id,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}

type Result struct {
	Status    string
	SVG       string
	HTML      string
	LatencyMs int
	Attempts  []Attempt
}

// Each distinct candidate is tried at most once. Infrastructure skips/timeouts
// at the round boundary must never be reported as all candidates failing.
func Run(ctx context.Context, candidates []int64, probe func(context.Context, int64) (string, error)) Result {
	return RunWithTimeout(ctx, candidates, AttemptTimeout, probe)
}

func RunWithTimeout(ctx context.Context, candidates []int64, timeout time.Duration, probe func(context.Context, int64) (string, error)) Result {
	ids := make([]int64, 0, len(candidates))
	seen := map[int64]bool{}
	for _, id := range candidates {
		if id > 0 && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	r := Result{Status: "unavailable", Attempts: []Attempt{}}
	if len(ids) == 0 {
		return r
	}
	skipped := false
	for _, id := range ids {
		if ctx.Err() != nil {
			r.Status = "incomplete"
			return r
		}
		attemptCtx, cancel := context.WithTimeout(ctx, timeout)
		start := time.Now()
		raw, err := probe(attemptCtx, id)
		if attemptCtx.Err() != nil {
			err = attemptCtx.Err()
		}
		cancel()
		a := Attempt{AccountID: id, DurationMs: time.Since(start).Milliseconds()}
		if ctx.Err() != nil {
			a.Error = "interrupted"
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				a.Error = "round_timeout"
			}
			r.Attempts = append(r.Attempts, a)
			r.Status = "incomplete"
			return r
		}
		if errors.Is(err, ErrSkipped) || errors.Is(err, ErrAccountBusy) {
			skipped = true
			a.Error = "account_unavailable"
			if errors.Is(err, ErrAccountBusy) {
				a.Error = "account_busy"
			}
			r.Attempts = append(r.Attempts, a)
			continue
		}
		clean := ""
		if err == nil {
			clean, err = ParseHTML(raw)
		}
		if err != nil {
			a.Error = failureCode(err)
			r.Attempts = append(r.Attempts, a)
			continue
		}
		r.Attempts = append(r.Attempts, a)
		r.Status = "success"
		r.HTML = clean
		r.LatencyMs = int(time.Since(start).Milliseconds())
		return r
	}
	r.Status = "failed"
	if skipped {
		r.Status = "incomplete"
	}
	return r
}

func svgFailureCode(err error) string {
	message := err.Error()
	for _, pair := range [][2]string{
		{"unsupported SVG attribute", "svg_unsupported_attribute"},
		{"unsupported SVG element", "svg_unsupported_element"},
		{"SVG size invalid", "svg_size_invalid"},
		{"SVG too large", "svg_size_invalid"},
		{"external SVG", "svg_external_reference"},
		{"foreign SVG", "svg_foreign_namespace"},
		{"unsafe SVG animation", "svg_unsafe_animation"},
		{"event-based animation", "svg_event_animation"},
		{"invalid viewBox", "svg_invalid_viewbox"},
		{"empty SVG", "svg_empty"},
		{"XML directives", "svg_xml_directive"},
	} {
		if strings.HasPrefix(message, pair[0]) {
			return pair[1]
		}
	}
	return "svg_invalid_xml"
}

// ResponseText accepts only a completed assistant response, not reasoning text.
func ResponseText(raw []byte) (string, error) {
	var v struct {
		Status     string          `json:"status"`
		Error      json.RawMessage `json:"error"`
		OutputText string          `json:"output_text"`
		Output     []struct {
			Type    string `json:"type"`
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	if v.Status != "" && v.Status != "completed" || len(v.Error) > 0 && string(v.Error) != "null" {
		return "", errors.New("response incomplete")
	}
	if v.OutputText != "" {
		return v.OutputText, nil
	}
	var out strings.Builder
	for _, item := range v.Output {
		if item.Type == "message" && item.Role == "assistant" {
			for _, part := range item.Content {
				if part.Type == "output_text" {
					out.WriteString(part.Text)
				}
			}
		}
	}
	if out.Len() == 0 {
		return "", errors.New("empty artwork")
	}
	return out.String(), nil
}

var tags = strings.Fields("svg g path rect circle ellipse line polyline polygon text tspan defs linearGradient radialGradient stop clipPath mask pattern use title desc animate animateTransform animateMotion mpath")
var attributes = strings.Fields("id role aria-label aria-labelledby aria-describedby aria-hidden focusable x y x1 x2 y1 y2 cx cy r rx ry d points width height viewBox preserveAspectRatio fill fill-opacity fill-rule stroke stroke-width stroke-opacity stroke-linecap stroke-linejoin stroke-dasharray stroke-dashoffset stroke-miterlimit opacity transform font-size font-family font-weight text-anchor dominant-baseline letter-spacing offset stop-color stop-opacity gradientUnits gradientTransform spreadMethod clip-path clip-rule mask maskUnits maskContentUnits patternUnits patternContentUnits patternTransform href attributeName attributeType type from to by values keyTimes keySplines keyPoints calcMode dur begin end repeatCount repeatDur additive accumulate restart rotate path xmlns")

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// ValidateSVG rebuilds a small allowlisted document. No scripts, CSS, foreign
// content, network references, event handlers, entities or SVG link navigation.
// Artwork is later displayed as an image, never injected into the application DOM.
func ValidateSVG(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") {
		p := strings.IndexByte(raw, '\n')
		if p >= 0 && strings.HasSuffix(raw, "```") {
			raw = strings.TrimSpace(raw[p+1 : len(raw)-3])
		}
	}
	if len(raw) == 0 || len(raw) > MaxSVGBytes {
		return "", errors.New("SVG size invalid")
	}
	d := xml.NewDecoder(strings.NewReader(raw))
	var out strings.Builder
	e := xml.NewEncoder(&out)
	depth, nodes, shapes := 0, 0, 0
	rootSeen := false
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		switch v := t.(type) {
		case xml.StartElement:
			nodes++
			depth++
			if nodes > 3000 || depth > 40 || !contains(tags, v.Name.Local) {
				return "", errors.New("unsupported SVG element")
			}
			if v.Name.Space != "" && v.Name.Space != "http://www.w3.org/2000/svg" {
				return "", errors.New("foreign SVG namespace")
			}
			if depth == 1 {
				if rootSeen || v.Name.Local != "svg" {
					return "", errors.New("expected single SVG root")
				}
				rootSeen = true
			}
			if contains(strings.Fields("path rect circle ellipse line polyline polygon text use"), v.Name.Local) {
				shapes++
			}
			clean := xml.StartElement{Name: xml.Name{Local: v.Name.Local}}
			if depth == 1 {
				clean.Attr = append(clean.Attr, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: "http://www.w3.org/2000/svg"})
			}
			for _, a := range v.Attr {
				if a.Name.Local == "xmlns" || a.Name.Space == "xmlns" {
					continue
				}
				if a.Name.Space != "" && !(a.Name.Space == "http://www.w3.org/1999/xlink" && a.Name.Local == "href") {
					return "", errors.New("foreign SVG attribute")
				}
				if !contains(attributes, a.Name.Local) {
					return "", fmt.Errorf("unsupported SVG attribute %s", a.Name.Local)
				}
				value := strings.TrimSpace(a.Value)
				lower := strings.ToLower(value)
				if strings.ContainsAny(value, "\\\x00") || strings.Contains(lower, "javascript:") || strings.Contains(lower, "data:") || strings.Contains(lower, "http:") || strings.Contains(lower, "https:") {
					return "", errors.New("external SVG reference")
				}
				if a.Name.Local == "href" && (!strings.HasPrefix(value, "#") || len(value) < 2) {
					return "", errors.New("external SVG href")
				}
				if strings.Contains(lower, "url") && !(strings.HasPrefix(lower, "url(#") && strings.HasSuffix(lower, ")") && strings.Count(lower, "url") == 1) {
					return "", errors.New("external SVG paint")
				}
				if a.Name.Local == "attributeName" && (!contains(attributes, value) || contains(strings.Fields("href id attributeName begin end"), value)) {
					return "", errors.New("unsafe SVG animation")
				}
				if a.Name.Local == "begin" || a.Name.Local == "end" {
					if value != "indefinite" {
						if _, err := time.ParseDuration(value); err != nil && value != "0" {
							return "", errors.New("event-based animation disallowed")
						}
					}
				}
				if a.Name.Local == "viewBox" {
					parts := strings.Fields(strings.ReplaceAll(value, ",", " "))
					if len(parts) != 4 {
						return "", errors.New("invalid viewBox")
					}
					for i, p := range parts {
						n, err := strconv.ParseFloat(p, 64)
						if err != nil || math.IsInf(n, 0) || math.IsNaN(n) || math.Abs(n) > 100000 || (i >= 2 && n <= 0) {
							return "", errors.New("invalid viewBox")
						}
					}
				}
				clean.Attr = append(clean.Attr, xml.Attr{Name: xml.Name{Local: a.Name.Local}, Value: value})
			}
			if err := e.EncodeToken(clean); err != nil {
				return "", err
			}
		case xml.EndElement:
			depth--
			if err := e.EncodeToken(xml.EndElement{Name: xml.Name{Local: v.Name.Local}}); err != nil {
				return "", err
			}
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(v)) != "" {
				return "", errors.New("text outside SVG")
			}
			if depth > 0 {
				if err := e.EncodeToken(v); err != nil {
					return "", err
				}
			}
		case xml.Comment:
		default:
			return "", errors.New("XML directives disallowed")
		}
	}
	if !rootSeen || depth != 0 || shapes == 0 {
		return "", errors.New("empty SVG")
	}
	if err := e.Flush(); err != nil {
		return "", err
	}
	if out.Len() > MaxSVGBytes {
		return "", errors.New("SVG too large")
	}
	return out.String(), nil
}
