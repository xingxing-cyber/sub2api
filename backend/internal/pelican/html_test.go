package pelican

import (
	"strings"
	"testing"
)

func TestHTMLPreservesCSSAndJavaScriptAnimation(t *testing.T) {
	raw := "这里是文件：\n```html\n" + `<!DOCTYPE html><html lang="zh-CN"><head><style>.wheel{animation:spin 2s linear infinite}@keyframes spin{to{transform:rotate(360deg)}}</style></head><body><svg viewBox="0 0 400 300"><circle class="wheel" r="20"/></svg><script>document.querySelector('.wheel').setAttribute('data-animated','yes')</script></body></html>` + "\n```\n保存即可运行"
	clean, err := ParseHTML(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"@keyframes", "<script>", "data-animated", "viewBox", "Content-Security-Policy", "default-src"} {
		if !strings.Contains(clean, want) {
			t.Fatalf("lost %s", want)
		}
	}
	if strings.Contains(clean, "保存即可运行") {
		t.Fatal("included explanatory text")
	}
}

func TestHTMLRejectsMissingOrTruncatedDocuments(t *testing.T) {
	for _, raw := range []string{validArt, `<html><body>` + validArt, `<html><body>No SVG</body></html>`, strings.Repeat("x", MaxHTMLBytes+1)} {
		if _, err := ParseHTML(raw); err == nil {
			t.Fatal("accepted invalid document")
		}
	}
}

func TestHTMLDropsEmbeddedPagesAndOverridingMetadata(t *testing.T) {
	raw := `<html><head><meta http-equiv="refresh" content="0;url=https://example.com"><base href="https://example.com"><link rel="stylesheet" href="https://example.com/a.css"></head><body><svg><circle r="1"/></svg><script src="https://example.com/a.js"></script><iframe src="https://example.com"></iframe><object data="https://example.com"></object><script>window.animationRuns=true</script></body></html>`
	clean, err := ParseHTML(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"example.com", "<iframe", "<object", "<base", "<link", "http-equiv=\"refresh\""} {
		if strings.Contains(clean, forbidden) {
			t.Fatalf("did not remove %s", forbidden)
		}
	}
	if !strings.Contains(clean, "window.animationRuns=true") {
		t.Fatal("lost inline animation")
	}
}
