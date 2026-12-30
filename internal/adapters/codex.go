package adapters

import . "github.com/aconeshana/easy-session/internal/core"

func codex(p *Parser, x M) {
	b := x.Obj("payload")
	switch x.S("type") {
	case "compacted":
		p.Add("summary", First(b.S("message"), "[已压缩]"))
		return
	case "response_item":
	default:
		p.unknown[First(x.S("type"), "invalid")]++
		return
	}
	switch b.S("type") {
	case "message":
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
		p.emit("result", b.S("output"), b.S("call_id"), "", Has(b.S("status"), "failed", "error"))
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
