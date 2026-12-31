package adapters

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	. "github.com/aconeshana/easy-session/internal/core"
)

// Only explicitly visible assistant text. Never stringify provider objects.
func assistantText(src string, x M) string {
	var m M
	switch src {
	case "AG App", "agy":
		if x.S("type") != "PLANNER_RESPONSE" {
			return ""
		}
		body, _, _ := strings.Cut(x.S("content"), "<ADDITIONAL_METADATA>")
		return visibleText(body)
	case "Claude":
		if x.S("type") != "assistant" || x.B("isMeta") || x.B("isSidechain") || x.B("isSynthetic") || x.B("isCompactSummary") || x.B("isApiErrorMessage") {
			return ""
		}
		m = x.Obj("message")
		if !Has(m.S("role"), "", "assistant") {
			return ""
		}
	case "Codex":
		m = x.Obj("payload")
		if x.S("type") != "response_item" || m.S("type") != "message" || m.S("role") != "assistant" || x.Obj("metadata")["retained_source"] != nil {
			return ""
		}
	default:
		return ""
	}
	if content := m.S("content"); content != "" {
		return visibleText(content)
	}
	var parts []string
	for _, b := range m.All("content") {
		if Has(b.S("type"), "text", "output_text") {
			parts = append(parts, visibleText(b.S("text")))
		}
	}
	return strings.Join(parts, "\n")
}

func excerpt(body, needle string) string {
	if body == "" || needle == "" || !strings.Contains(strings.ToLower(body), needle) {
		return ""
	}
	body = Clean(body)
	folded := strings.ToLower(body)
	pos := strings.Index(folded, needle)
	if pos < 0 {
		return ""
	}
	offset := utf8.RuneCountInString(folded[:pos])
	r := []rune(body)
	start := max(0, offset-24)
	end := min(len(r), start+128)
	s := strings.Join(strings.Fields(string(r[start:end])), " ")
	if start > 0 {
		s = "…" + s
	}
	if end < len(r) {
		s += "…"
	}
	return s
}

// Keep at most one excerpt for each candidate user stream. Decide which
// stream is authoritative only after reading the transcript.
func SearchChat(row M, needle string, check func()) (string, bool) {
	src, path := row.S("src"), row.S("path")
	if !Regular(path) || needle == "" {
		return "", false
	}
	var streams inputStreams
	hits := map[*inputs]string{}
	reply := ""
	valid := true
	err := scanLines(path, func(n int, line []byte) bool {
		if n%128 == 1 {
			check()
		}
		var h codexHeader
		var kind struct{ Type string }
		if src != "Codex" {
			if json.Unmarshal(line, &kind) != nil {
				valid = false
				return false
			}
			h.Type = kind.Type
		} else if json.Unmarshal(line, &h) != nil {
			valid = false
			return false
		}
		switch src {
		case "Codex":
			if !h.input() && !(h.Type == "response_item" && h.Payload.Type == "message" && h.Payload.Role == "assistant") {
				return true
			}
		case "Claude":
			if !Has(h.Type, "user", "assistant") {
				return true
			}
		case "AG App", "agy":
			if !Has(h.Type, "USER_INPUT", "PLANNER_RESPONSE") {
				return true
			}
		default:
			valid = false
			return false
		}
		var x M
		if json.Unmarshal(line, &x) != nil {
			valid = false
			return false
		}
		if hit := excerpt(assistantText(src, x), needle); hit != "" {
			reply = "助手 · " + hit
			return false
		}
		streams.record(src, x, 0)
		for _, in := range []*inputs{&streams.completed, &streams.events, &streams.messages} {
			if in.last != "" && hits[in] == "" {
				if hit := excerpt(in.last, needle); hit != "" {
					hits[in] = "用户 · " + hit
				}
			}
			in.last = ""
		}
		return true
	})
	if err != nil || !valid {
		return "", false
	}
	return First(reply, hits[streams.selected()]), true
}

// Unanchored events are read-only. Omit system messages, tool arguments,
// tool output and provider-only fields. Keep counts even when text is absent.
func Unanchored(row M, check func()) M {
	src := row.S("src")
	var replies, calls, results, other int
	entries := []M{}
	add := func(line int, role, text string) {
		if len(entries) < 100 && text != "" {
			safe := Clean(text)
			short := Cut(safe, 800)
			if len(short) < len(safe) {
				short += "…"
			}
			entries = append(entries, M{"line": line, "role": role, "text": short})
		}
	}
	err := Lines(row.S("path"), func(n int, x M) bool {
		if n%128 == 1 {
			check()
		}
		body := assistantText(src, x)
		if body != "" || Has(src, "agy", "AG App") && x.S("type") == "PLANNER_RESPONSE" {
			replies++
			add(n, "助手", body)
		}
		call := func(name string) { calls++; add(n, "工具", First(name, "未命名")) }
		switch src {
		case "agy", "AG App":
			switch x.S("type") {
			case "PLANNER_RESPONSE":
				for _, b := range x.All("tool_calls") {
					call(b.S("name"))
				}
			case "GENERIC", "TOOL_RESULT":
				if x.S("tool_call_id") != "" {
					results++
				} else {
					other++
				}
			}
		case "Claude":
			if !x.B("isMeta") && !x.B("isSidechain") && Has(x.S("type"), "user", "assistant") {
				for _, b := range x.Obj("message").All("content") {
					switch b.S("type") {
					case "tool_use":
						call(b.S("name"))
					case "tool_result":
						results++
					}
				}
			}
		case "Codex":
			if x.S("type") == "response_item" {
				b := x.Obj("payload")
				switch b.S("type") {
				case "function_call", "custom_tool_call":
					call(b.S("name"))
				case "function_call_output", "custom_tool_call_output":
					results++
				}
			}
		}
		return true
	})
	Require(err == nil, "无法读取历史记录")
	return M{"replies": replies, "calls": calls, "results": results, "other": other, "entries": entries}
}
