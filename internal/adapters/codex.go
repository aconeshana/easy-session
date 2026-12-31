package adapters

import (
	"strings"

	. "github.com/aconeshana/easy-session/internal/core"
)

func codex(p *Parser, x M) {
	if x.Obj("metadata")["retained_source"] != nil {
		return
	}
	b := x.Obj("payload")
	switch x.S("type") {
	case "compacted":
		if s := b.S("message"); s != "" && p.Boundaries[len(p.Boundaries)-1].State == "PORTABLE" {
			p.Add("summary", s)
		}
		return
	case "response_item":
	default:
		p.unknown[First(x.S("type"), "invalid")]++
		return
	}
	switch b.S("type") {
	case "message":
		if b.S("role") == "user" && !x.Obj("metadata").B("client_authored") && skillEnvelope(b) {
			s := b.S("content")
			if parts := b.All("content"); len(parts) > 0 {
				s = parts[0].S("text")
			}
			_, rest, _ := strings.Cut(s, "<name>")
			name, _, _ := strings.Cut(rest, "</name>")
			p.Add("skill", strings.TrimSpace(name))
			return
		}
		if Has(b.S("role"), "assistant", "user") {
			p.blocks(b, b.S("role"))
		} else {
			p.unknown["message"]++
		}
	case "function_call", "custom_tool_call":
		args := b["arguments"]
		if args == nil {
			args = b["input"]
		}
		p.emit("call", value(args), b.S("call_id"), b.S("name"), false)
	case "function_call_output", "custom_tool_call_output":
		p.emit("result", value(b["output"]), b.S("call_id"), "", Has(b.S("status"), "failed", "error"))
	case "reasoning":
		for _, s := range b.All("summary") {
			if s.S("type") == "summary_text" {
				p.Add("visible", s.S("text"))
			}
		}
	case "skill":
		p.Add("skill", b.S("name"))
	default:
		p.unknown[b.S("type")]++
	}
}

// A generated skill is a complete envelope with a name and a SKILL.md
// path. A quoted tag, a command invoking a skill, or a mixed message is
// ordinary input. Explicit user events remain authoritative for history.
func skillEnvelope(b M) bool {
	s := b.S("content")
	if blocks := b.All("content"); len(blocks) > 0 {
		if len(blocks) != 1 || !Has(blocks[0].S("type"), "input_text", "text") {
			return false
		}
		s = blocks[0].S("text")
	}
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "<skill>") || !strings.HasSuffix(s, "</skill>") {
		return false
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "<skill>"))
	name, rest, ok := strings.Cut(s, "</name>")
	if !ok || !strings.HasPrefix(name, "<name>") || strings.TrimSpace(name[6:]) == "" {
		return false
	}
	path, _, ok := strings.Cut(strings.TrimSpace(rest), "</path>")
	return ok && strings.HasPrefix(path, "<path>") && strings.HasSuffix(path, "SKILL.md")
}
