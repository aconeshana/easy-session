package adapters

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"strings"
)

func ag(p *Parser, x M) {
	s := x.S("content")
	switch k := x.S("type"); k {
	case "USER_INPUT":
		s, _, _ = strings.Cut(s, "<ADDITIONAL_METADATA>")
		if _, v, ok := strings.Cut(s, "<USER_REQUEST>"); ok {
			s, _, _ = strings.Cut(v, "</USER_REQUEST>")
			s = strings.TrimSpace(s)
		}
		p.Add("user", s)
	case "PLANNER_RESPONSE":
		p.Add("assistant", s)
		for _, b := range x.All("tool_calls") {
			p.emit("call", value(b["args"]), b.S("id"), b.S("name"), false)
		}
	case "TOOL_RESULT", "GENERIC":
		if x.S("tool_call_id") != "" {
			p.emit("result", s, x.S("tool_call_id"), "", Has(x.S("status"), "ERROR", "FAILED"))
		} else if k == "GENERIC" {
			p.Add("observation", s)
		}
	case "SKILL":
		p.Add("skill", x.S("name"))
	case "CHECKPOINT":
		p.Add("summary", First(x.S("summary"), s))
	default:
		p.unknown[First(k, "invalid")]++
	}
}
