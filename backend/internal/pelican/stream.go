package pelican

import (
	"bufio"
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// MaxStreamBytes includes repeated snapshots and SSE framing, not just HTML.
const MaxStreamBytes = 8 * 1024 * 1024

// StreamText accepts only a successfully completed Responses stream. An EOF or
// [DONE] without response.completed must never publish partial artwork.
func StreamText(raw []byte) (string, error) {
	if len(raw) > MaxStreamBytes {
		return "", Failure("response_stream_too_large")
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	var data []string
	parts := map[[2]int]string{}
	completed := false
	var finalText string
	consume := func() error {
		if len(data) == 0 {
			return nil
		}
		payload := strings.Join(data, "\n")
		data = nil
		if payload == "[DONE]" {
			return nil
		}
		var event struct {
			Type         string          `json:"type"`
			Delta        string          `json:"delta"`
			Text         string          `json:"text"`
			OutputIndex  int             `json:"output_index"`
			ContentIndex int             `json:"content_index"`
			Response     json.RawMessage `json:"response"`
		}
		if json.Unmarshal([]byte(payload), &event) != nil {
			return Failure("response_invalid_json")
		}
		switch event.Type {
		case "error", "response.failed", "response.incomplete":
			var failed struct {
				Details struct {
					Reason string `json:"reason"`
				} `json:"incomplete_details"`
			}
			if json.Unmarshal(event.Response, &failed) == nil && failed.Details.Reason == "max_output_tokens" {
				return Failure("output_limit")
			}
			return Failure("response_incomplete")
		case "response.output_text.delta", "response.output_text.done":
			key := [2]int{event.OutputIndex, event.ContentIndex}
			if event.Type == "response.output_text.done" {
				parts[key] = event.Text
			} else {
				parts[key] += event.Delta
			}
			size := 0
			for _, text := range parts {
				size += len(text)
			}
			if size > MaxHTMLBytes {
				return Failure("html_size_invalid")
			}
		case "response.completed":
			if completed {
				return Failure("response_invalid_stream")
			}
			var response struct {
				Status string `json:"status"`
			}
			if json.Unmarshal(event.Response, &response) != nil || response.Status != "completed" {
				return Failure("response_incomplete")
			}
			text, err := ResponseText(event.Response)
			if err != nil && err.Error() != "empty artwork" {
				return Failure("response_incomplete")
			}
			finalText = text
			completed = true
		}
		return nil
	}
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			if err := consume(); err != nil {
				return "", err
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if scanner.Err() != nil {
		return "", Failure("response_stream_too_large")
	}
	if err := consume(); err != nil {
		return "", err
	}
	if !completed {
		return "", Failure("response_incomplete")
	}
	if finalText == "" {
		keys := make([][2]int, 0, len(parts))
		for key := range parts {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i][0] != keys[j][0] {
				return keys[i][0] < keys[j][0]
			}
			return keys[i][1] < keys[j][1]
		})
		for _, key := range keys {
			finalText += parts[key]
		}
	}
	if len(finalText) > MaxHTMLBytes {
		return "", Failure("html_size_invalid")
	}
	if strings.TrimSpace(finalText) == "" {
		return "", Failure("response_empty_artwork")
	}
	return finalText, nil
}
