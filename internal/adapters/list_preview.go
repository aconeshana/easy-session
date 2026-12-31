package adapters

import (
	"bytes"
	"encoding/json"
	"strings"

	. "github.com/aconeshana/easy-session/internal/core"
)

// The list retains only the last input. History also records line anchors.
// Identical prompts with distinct identities are separate turns.
type inputs struct {
	turns []Event
	line  int
	stamp string
	seen  map[string]bool
	count int
	last  string
}

func (in *inputs) add(id, text string, attachment bool) {
	text = strings.TrimSpace(text)
	if text == "" && !attachment {
		return
	}
	if id != "" {
		if in.seen == nil {
			in.seen = make(map[string]bool)
		}
		if in.seen[id] {
			return
		}
		in.seen[id] = true
	}
	in.count++
	in.last = text
	if in.turns != nil {
		in.turns = append(in.turns, Event{Kind: "user", Line: in.line, Time: in.stamp, Text: text})
	}
}

func visibleText(s string) string {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{
		"# AGENTS.md instructions", "<environment_context>", "<permissions instructions>",
		"<skills_instructions>", "<turn_aborted>", "<system-reminder>", "<developer_message>",
		"<local-command-", "<command-name>", "<task-notification>", "<teammate-message",
		"[Request interrupted by user", "This session is being continued from a previous conversation",
		"Another language model started to solve this problem",
	} {
		if strings.HasPrefix(s, prefix) {
			return ""
		}
	}
	return s
}

func (in *inputs) message(id string, m M) {
	if s, ok := m["content"].(string); ok {
		in.add(id, visibleText(s), false)
		return
	}
	var parts []string
	var attachment bool
	for _, b := range m.All("content") {
		switch b.S("type") {
		case "text", "input_text":
			if s := visibleText(b.S("text")); s != "" {
				parts = append(parts, s)
			}
		case "local_image", "image", "document", "input_image", "file", "input_file":
			attachment = true
		case "tool_result", "tool_use":
			return
		}
	}
	in.add(id, strings.Join(parts, "\n"), attachment)
}

// ListPreview uses a single authoritative stream per transcript. Modern
// rollouts mirror event_msg.user_message in response_item and may replay
// retained history on compaction. Older exports only have response items.
func ListPreview(row M) M {
	var streams inputStreams
	src, path := row.S("src"), row.S("path")
	if !Regular(path) {
		return nil
	}
	valid := true
	var activity bool
	err := scanLines(path, func(_ int, line []byte) bool {
		if Has(src, "AG App", "agy") && !activity && (bytes.Contains(line, []byte("PLANNER_RESPONSE")) || bytes.Contains(line, []byte("GENERIC")) || bytes.Contains(line, []byte("TOOL_RESULT"))) {
			var kind struct{ Type string }
			activity = json.Unmarshal(line, &kind) == nil && Has(kind.Type, "PLANNER_RESPONSE", "GENERIC", "TOOL_RESULT")
		}
		// Validate unrelated records without allocating their potentially
		// large tool outputs. Escaped JSON labels need a full decode.
		if !bytes.Contains(line, []byte(`"user"`)) && !bytes.Contains(line, []byte(`"user_message"`)) &&
			!bytes.Contains(line, []byte(`"UserMessage"`)) && !bytes.Contains(line, []byte(`"USER_INPUT"`)) && !bytes.Contains(line, []byte(`\u`)) {
			valid = json.Valid(line)
			return valid
		}
		// Large Codex snapshots often contain historical user labels.
		// Avoid materializing their nested replacement history.
		if src == "Codex" && len(line) > 128<<10 {
			var h codexHeader
			valid = json.Unmarshal(line, &h) == nil
			if !valid || !h.input() {
				return valid
			}
		}
		var x M
		if json.Unmarshal(line, &x) != nil || x == nil {
			valid = false
			return false
		}
		streams.record(src, x, 0)
		return true
	})
	if err != nil || !valid {
		return nil
	}
	messages := streams.selected()
	if messages.count == 0 {
		if activity {
			return M{"turns": 0, "readOnly": true}
		}
		return nil
	}
	return M{"turns": messages.count, "lastInput": Clean(messages.last)}
}

type inputStreams struct{ completed, events, messages inputs }

func (s *inputStreams) selected() *inputs {
	if s.completed.count > 0 && s.completed.count >= s.events.count {
		return &s.completed
	}
	if s.events.count > 0 {
		return &s.events
	}
	return &s.messages
}

func (s *inputStreams) record(src string, x M, line int) {
	completed, events, messages := &s.completed, &s.events, &s.messages
	if line > 0 {
		for _, stream := range []*inputs{completed, events, messages} {
			stream.line = line
			stream.stamp = First(x.S("timestamp"), x.S("created_at"))
		}
	}
	k := x.S("type")
	switch src {
	case "Codex":
		if x.Obj("metadata")["retained_source"] != nil {
			break
		}
		b := x.Obj("payload")
		if k == "event_msg" && b.S("type") == "item_completed" && b.Obj("item").S("type") == "UserMessage" {
			item := b.Obj("item")
			completed.message(item.S("id"), item)
		} else if k == "event_msg" && b.S("type") == "user_message" {
			var media bool
			for _, key := range []string{"images", "local_images", "local_audio"} {
				if a, ok := b[key].([]any); ok && len(a) > 0 {
					media = true
				}
			}
			events.add(First(b.S("message_id"), b.S("id")), visibleText(b.S("message")), media)
		} else if k == "response_item" && b.S("type") == "message" && b.S("role") == "user" {
			if x.Obj("metadata").B("client_authored") || !skillEnvelope(b) {
				messages.message(b.S("id"), b)
			}
		}
	case "Claude":
		if k != "user" || x.B("isSidechain") || x.B("isMeta") || x.B("isSynthetic") || x.B("isCompactSummary") || x.B("isVisibleInTranscriptOnly") ||
			x["toolUseResult"] != nil || x.S("sourceToolAssistantUUID") != "" || !Has(x.Obj("origin").S("kind"), "", "human") {
			break
		}
		m := x.Obj("message")
		if Has(m.S("role"), "", "user") {
			messages.message(First(x.S("uuid"), m.S("id")), m)
		}
	case "AG App", "agy":
		if k != "USER_INPUT" || !Has(x.S("source"), "", "USER_EXPLICIT") {
			break
		}
		s, _, _ := strings.Cut(x.S("content"), "<ADDITIONAL_METADATA>")
		if _, body, ok := strings.Cut(s, "<USER_REQUEST>"); ok {
			s, _, _ = strings.Cut(body, "</USER_REQUEST>")
		}
		id := x.S("id")
		if x["step_index"] != nil {
			id = JSON(x["step_index"])
		}
		messages.add(id, visibleText(s), false)
	}
}
