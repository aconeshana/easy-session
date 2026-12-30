package adapters

import (
	"encoding/json"
	"sort"
	"strings"

	. "github.com/aconeshana/easy-session/internal/core"
)

type codexHeader struct {
	Type, Timestamp string
	Payload         struct {
		Type, Role string
		Item       struct{ Type string }
	}
}

func (h codexHeader) input() bool {
	b := h.Payload
	return h.Type == "response_item" && b.Type == "message" && b.Role == "user" ||
		h.Type == "event_msg" && (b.Type == "user_message" || b.Type == "item_completed" && b.Item.Type == "UserMessage")
}

// History reads only the fields needed by the collapsed timeline. It does
// not construct a migration document or sanitize tool payloads. A detail
// query uses source line boundaries from that same immutable snapshot.
func History(row M, start, end int, check func()) []Event {
	src, path := row.S("src"), row.S("path")
	Require(Regular(path), "转录不可用")
	a := Lookup(src)
	var streams inputStreams
	streams.completed.turns = []Event{}
	streams.events.turns = []Event{}
	streams.messages.turns = []Event{}
	p := Parser{history: true, detail: start > 0, counts: map[string]int{}, unknown: map[string]int{}}
	p.State = M{}
	err := scanLines(path, func(n int, line []byte) bool {
		if n%256 == 0 {
			check()
		}
		if end > 0 && n >= end {
			return false
		}
		if n < start {
			return true
		}
		var x M
		if src == "Codex" {
			// Skip replacement snapshots, reasoning and tool result bodies without
			// decoding nested maps or base64 attachments in those records.
			var h codexHeader
			Require(json.Unmarshal(line, &h) == nil, "无法读取完整转录")
			b := h.Payload
			switch h.Type {
			case "event_msg":
				if !h.input() {
					return true
				}
			case "response_item":
				switch b.Type {
				case "function_call_output", "custom_tool_call_output":
					p.Events = append(p.Events, Event{Line: n, Time: h.Timestamp, Kind: "result"})
					return true
				case "message":
					if b.Role != "user" && b.Role != "assistant" {
						return true
					}
					if b.Role == "assistant" && !p.detail {
						p.Events = append(p.Events, Event{Line: n, Time: h.Timestamp, Kind: "assistant"})
						return true
					}
				case "function_call", "custom_tool_call":
				default:
					return true
				}
			case "compacted":
				// Read a portable summary, never its replacement_history.
				if p.detail {
					var c struct {
						Failed  bool
						Status  string
						Payload struct {
							Failed          bool
							Status, Message string
						}
					}
					if json.Unmarshal(line, &c) == nil && !c.Failed && !c.Payload.Failed && Has(c.Status, "", "completed", "success") && Has(c.Payload.Status, "", "completed", "success") && c.Payload.Message != "" {
						p.line, p.stamp = n, h.Timestamp
						p.Add("summary", c.Payload.Message)
					}
				}
				return true
			default:
				return true
			}
		}
		Require(json.Unmarshal(line, &x) == nil && x != nil, "无法读取完整转录")
		streams.record(src, x, n)
		p.line = n
		p.stamp = First(x.S("timestamp"), x.S("created_at"))
		if src == "Codex" && (x.S("type") == "event_msg" || x.Obj("payload").S("role") == "user") {
			return true
		}
		a.Parse(&p, x)
		return true
	})
	Require(err == nil, "无法读取完整转录")
	turns := streams.selected().turns
	if p.detail {
		Require(len(turns) > 0 && turns[0].Line == start, "源已变化，请刷新")
		turns = turns[:1]
	}
	for i := range turns {
		text := Clean(turns[i].Text)
		if short := Cut(text, 1024); !p.detail && len(short) < len(text) {
			text = short + "…"
		}
		turns[i].Text = text
	}
	events := append(p.Events, turns...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].Line < events[j].Line })
	return events
}

func (p *Parser) historyEvent(k, s, ref, name string) {
	switch k {
	case "assistant", "summary", "call", "result", "attachment", "observation":
	default:
		return
	}
	e := Event{Kind: k, Line: p.line, Time: p.stamp, Ref: ref}
	if p.detail {
		e.Name = Cut(Clean(name), 100)
		if k == "assistant" || k == "summary" || k == "attachment" {
			e.Text = Cut(Clean(s), 16000)
		}
		if k == "call" {
			e.Text = Cut(localBody(s), 4096)
		}
	}
	if k == "assistant" && strings.TrimSpace(s) == "" {
		return
	}
	p.Events = append(p.Events, e)
}
