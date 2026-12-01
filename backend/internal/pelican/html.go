package pelican

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

const MaxHTMLBytes = 256 * 1024

// HTML runs only in an opaque-origin sandbox iframe. Keep inline CSS and JS
// intact so animation is not silently changed into a static SVG thumbnail.
const PreviewCSP = "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"

// ParseHTML extracts a complete HTML document, including Markdown code blocks,
// and verifies it contains SVG. It does not grade the drawing or animation.
func ParseHTML(raw string) (string, error) {
	if len(raw) == 0 || len(raw) > MaxHTMLBytes {
		return "", Failure("html_size_invalid")
	}
	// ASCII tag matching must preserve byte offsets in multilingual responses.
	ascii := []byte(raw)
	for i, b := range ascii {
		if b >= 'A' && b <= 'Z' {
			ascii[i] = b + ('a' - 'A')
		}
	}
	lower := string(ascii)
	start, end := strings.Index(lower, "<html"), strings.LastIndex(lower, "</html>")
	if start < 0 || end < start || start+5 >= len(raw) || !strings.ContainsRune(" \t\r\n>", rune(raw[start+5])) {
		return "", Failure("html_document_incomplete")
	}
	doc, err := html.Parse(strings.NewReader(raw[start : end+7]))
	if err != nil {
		return "", Failure("html_invalid")
	}
	var head *html.Node
	nodes, svgCount := 0, 0
	var walk func(*html.Node, int) bool
	walk = func(n *html.Node, depth int) bool {
		nodes++
		if nodes > 8000 || depth > 80 {
			return false
		}
		if n.Type == html.ElementNode {
			if n.Data == "head" && n.Namespace == "" {
				head = n
			}
			if n.Data == "svg" && n.Namespace == "svg" {
				svgCount++
			}
		}
		for child := n.FirstChild; child != nil; {
			next := child.NextSibling
			remove := false
			if child.Type == html.ElementNode {
				switch child.Data {
				case "base", "link", "iframe", "frame", "frameset", "object", "embed", "portal":
					remove = true
				case "meta":
					for _, a := range child.Attr {
						if strings.EqualFold(a.Key, "http-equiv") {
							remove = true
						}
					}
				case "script":
					for _, a := range child.Attr {
						if strings.EqualFold(a.Key, "src") {
							remove = true
						}
					}
				}
			}
			if remove {
				n.RemoveChild(child)
			} else if !walk(child, depth+1) {
				return false
			}
			child = next
		}
		return true
	}
	if !walk(doc, 0) {
		return "", Failure("html_too_complex")
	}
	if head == nil || svgCount == 0 {
		return "", Failure("html_svg_missing")
	}
	policy := &html.Node{Type: html.ElementNode, Data: "meta", Attr: []html.Attribute{
		{Key: "http-equiv", Val: "Content-Security-Policy"}, {Key: "content", Val: PreviewCSP},
	}}
	head.InsertBefore(policy, head.FirstChild)
	var out bytes.Buffer
	out.WriteString("<!DOCTYPE html>\n")
	if err := html.Render(&out, doc); err != nil {
		return "", Failure("html_invalid")
	}
	if out.Len() > MaxHTMLBytes {
		return "", Failure("html_size_invalid")
	}
	return out.String(), nil
}
