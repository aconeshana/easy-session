package adapters

import (
	"encoding/json"
	. "github.com/aconeshana/easy-session/internal/core"
	"regexp"
	"strings"
)

// Observe only explicit wire markers. Replacement snapshots are not new events.
func (p *Parser) observe(row, x M) {
	p.Lines = p.line
	if x == nil || x.S("type") == "" {
		p.Gaps = append(p.Gaps, p.line)
		return
	}
	src := row.S("src")
	k := x.S("type")
	mark := func(state, summary string) {
		if strings.TrimSpace(summary) == "" && state == "PORTABLE" {
			state = "AMBIGUOUS"
		}
		p.Boundaries = append(p.Boundaries, Boundary{Line: p.line, State: state, Summary: Clean(summary)})
	}
	switch src {
	case "Codex":
		b := x.Obj("payload")
		if k == "session_meta" && b.S("id") != "" && b.S("id") != row.S("id") {
			p.Branch = true
		}
		if k != "compacted" {
			return
		}
		summary := strings.TrimSpace(b.S("message"))
		state := "AMBIGUOUS"
		for _, v := range b.All("replacement_history") {
			if v.S("type") == "compaction" && v.S("encrypted_content") != "" {
				state = "OPAQUE_ONLY"
			}
		}
		if summary != "" {
			state = "PORTABLE"
		}
		if x.B("failed") || b.B("failed") || !Has(b.S("status"), "", "completed", "success") || !Has(x.S("status"), "", "completed", "success") {
			state = "AMBIGUOUS"
			summary = ""
		}
		mark(state, summary)
	case "Claude":
		if x.B("isSidechain") {
			return
		}
		if id := x.S("sessionId"); id != "" && id != row.S("id") {
			p.Branch = true
		}
		if (k == "system" && x.S("subtype") == "compact_boundary") || k == "compact_boundary" {
			mark("AMBIGUOUS", "")
			p.pending = x.S("uuid")
			if x.S("sessionId") == "" || x.B("isError") {
				p.pending = ""
			}
			return
		}
		if x.B("isCompactSummary") || k == "summary" {
			msg := x.Obj("message")
			s := First(x.S("summary"), msg.S("content"))
			if s == "" {
				for _, b := range msg.All("content") {
					if b.S("type") == "text" {
						s += b.S("text") + "\n"
					}
				}
			}
			if p.pending != "" && x.S("parentUuid") == p.pending && x.S("sessionId") == row.S("id") && !x.B("isError") && strings.TrimSpace(s) != "" && len(p.Boundaries) > 0 {
				b := &p.Boundaries[len(p.Boundaries)-1]
				b.Line = p.line
				b.Summary = Clean(s)
				b.State = "PORTABLE"
			} else {
				mark("AMBIGUOUS", "")
			}
			p.pending = ""
			return
		}
		if Has(k, "user", "assistant") {
			p.pending = ""
		}
	case "AG App", "agy":
		if k != "CHECKPOINT" {
			return
		}
		// Bare CHECKPOINT text has no verifiable scope and is never a pruning signal.
		id := First(x.S("conversation_id"), x.S("conversationId"))
		if id != "" && id != row.S("id") {
			p.Branch = true
		}
		// No installed AG transcript version proves the coverage range.
		mark("AMBIGUOUS", "")
	}
}

var sensitiveField = regexp.MustCompile(`(?i)thought|thinking|reasoning|signature|encrypted|opaque|credential|password|api.?key|authorization|secret|token|permissions?|cookie|private.?key|base64`)

func sanitize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if kind, _ := x["type"].(string); sensitiveField.MatchString(kind) {
			return "[已隐藏]"
		}
		for k, b := range x {
			if sensitiveField.MatchString(k) {
				delete(x, k)
			} else {
				x[k] = sanitize(b)
			}
		}
		return x
	case []any:
		for i, b := range x {
			x[i] = sanitize(b)
		}
		return x
	case string:
		if sensitiveField.MatchString(x) && strings.ContainsAny(x, "=:") {
			return "[已隐藏]"
		}
		return Clean(x)
	}
	return v
}
func localBody(s string) string {
	var x any
	if (strings.HasPrefix(strings.TrimSpace(s), "{") || strings.HasPrefix(strings.TrimSpace(s), "[")) && json.Unmarshal([]byte(s), &x) == nil {
		return JSON(sanitize(x))
	}
	if sensitiveField.MatchString(s) && strings.ContainsAny(s, "=:") {
		return "[已隐藏]"
	}
	return Clean(s)
}
