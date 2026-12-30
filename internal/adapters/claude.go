package adapters

import . "github.com/aconeshana/easy-session/internal/core"

func claude(p *Parser, x M) {
	if x.B("isSidechain") || x.B("isCompactSummary") && x.B("isError") {
		return
	}
	k := x.S("type")
	switch {
	case x.B("isCompactSummary") || k == "summary":
		if x.S("summary") != "" {
			p.Add("summary", x.S("summary"))
		} else {
			p.blocks(x.Obj("message"), "summary")
		}
	case Has(k, "user", "assistant") && !x.B("isMeta") && !x.B("isSidechain"):
		p.blocks(x.Obj("message"), k)
	case k == "attachment":
		b := x.Obj("attachment")
		p.Add(k, First(b.S("filePath"), b.S("type"), k))
	default:
		p.unknown[First(k, "invalid")]++
	}
}
