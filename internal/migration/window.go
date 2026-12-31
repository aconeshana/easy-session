package migration

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"

	"strings"
	"syscall"
)

// Selection is applied before estimating the window or sampling evidence.
// Excluding any message invalidates summaries that could echo its contents.
func selected(p *Plan, q M) Doc {
	d := p.Source
	drop := ids(q["exclude"])
	if len(drop) == 0 {
		return d
	}
	d.Events = nil
	d.Boundaries = nil
	omitted := map[int]bool{}
	// A result may follow another message. Apply the same exclusion to both ends.
	for _, x := range exchangesForSelection(p) {
		if x.ResultSeq >= 0 && (drop[x.CallOwner] || drop[x.ResultOwner]) {
			omitted[x.CallSeq] = true
			omitted[x.ResultSeq] = true
		}
	}
	keep := true
	for i, v := range p.Source.Events {
		if n, ok := p.Indices[i]; ok {
			keep = !drop[n]
		}
		if keep && !omitted[i] && v.Kind != "summary" {
			d.Events = append(d.Events, v)
		}
	}
	return d
}

type ownedExchange struct {
	checkpoint.ToolExchange
	CallOwner, ResultOwner int
}

func exchangesForSelection(p *Plan) []ownedExchange {
	owners := make([]int, len(p.Source.Events))
	owner := -1
	for i := range owners {
		if j, ok := p.Indices[i]; ok {
			owner = j
		}
		owners[i] = owner
	}
	xs, _ := checkpoint.Exchange(p.Source)
	out := []ownedExchange{}
	for _, x := range xs {
		if x.ResultSeq >= 0 {
			out = append(out, ownedExchange{x, owners[x.CallSeq], owners[x.ResultSeq]})
		}
	}
	return out
}
func describe(d Doc, target string) M {
	w := conversionWindow(d, target)
	m := w.Public()
	m["native"] = nativeTarget(target)
	if w.Mode == "REVIEW" {
		m["evidence"], m["examined"] = checkpoint.Evidence(d, w, nil)
	}
	return m
}
func Review(e *Env, q M) M {
	row, target := q.Obj("row"), q.S("target")
	Require(target != row.S("src") && Has(target, "Codex", "Claude", "agy", "AG App"), "请先选择目标")
	view, p := Preview(e, row)
	Require(q.S("version") == view.S("version") && p.SourceHash == q.S("sourceHash"), "历史已变化，请重新预览")
	d := selected(p, q)
	if q.S("op") == "window" && !q.B("summaryOptions") {
		return describe(d, target)
	}
	Require(!nativeTarget(target), "原生会话无需转交摘要")
	w := checkpoint.ForMigration(d, target)
	evidence, lines := reviewEvidence(d, w)
	if q.S("op") == "window" {
		choices := M{}
		for _, engine := range []string{"Codex", "Claude", "agy"} {
			choices[engine] = engineReady(e, engine)
		}
		return M{"engines": choices, "evidence": evidence, "examined": lines, "requiresReview": w.Mode == "REVIEW"}
	}
	Require(q.B("confirm") && evidence != "" && evidence == q.S("evidence"), "请核对发送摘录")
	engine := q.S("summaryEngine")
	// Legacy requests without a selector were always target-only.
	if engine == "" && target != "AG App" && w.Mode == "REVIEW" {
		engine = target
	}
	Require(Has(engine, "Codex", "Claude", "agy") && engineReady(e, engine), "摘要工具不可用，请手写或选择其他入口")
	if engine != target || w.Mode != "REVIEW" || q.S("confirmedEngine") != "" {
		Require(q.S("confirmedEngine") == engine, "请明确确认本次使用的摘要工具")
	}
	fields := recap.Generate(e, M{"engine": engine, "checkpoint": true}, evidence)
	draft := JSON(fields)
	Require(len(draft) <= 4096, "摘要过长，请手动修订")
	store.Save(proof(e, p, target, evidence, draft), M{"generated": true, "engine": engine})
	return M{"draft": draft, "engine": engine}
}
func engineReady(e *Env, engine string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	var path string
	switch engine {
	case "Codex":
		path = e.Exe
	case "Claude":
		path = adapters.Launcher(e, "")
	case "agy":
		path = e.Bin + "/agy"
	default:
		return false
	}
	return path != "" && Regular(Real(path)) && syscall.Access(path, 1) == nil
}

// An optional note supplements retained messages. Sampling never changes the active window.
func reviewEvidence(d Doc, w checkpoint.Window) (string, []int) {
	if w.Mode != "REVIEW" {
		for _, event := range d.Events {
			w.Start = max(w.Start, event.Line+1)
		}
	}
	return checkpoint.Evidence(d, w, nil)
}
func proof(e *Env, p *Plan, target, evidence, draft string) string {
	return e.Root + "/reviews/" + Hash(JSON([]string{p.SourceHash, target, evidence, draft})) + ".json"
}

func draftFor(e *Env, q M, p *Plan, w checkpoint.Window) (string, string, []int) {
	if w.Mode != "REVIEW" && !(q.B("includeSummary") && strings.TrimSpace(q.S("draft")) != "") {
		if w.Mode == "REUSE" {
			return "", "source", []int{w.Boundary}
		}
		return "", "full", nil
	}
	draft := strings.TrimSpace(q.S("draft"))
	Require(draft != "" && len(draft) <= 4096 && Clean(draft) == draft, "请先确认摘要或填写安全的交接说明（最多 4096 字节）")
	evidence, lines := reviewEvidence(p.Source, w)
	receipt := store.Read(proof(e, p, w.Target, evidence, draft))
	if receipt.B("generated") {
		if engine := receipt.S("engine"); engine != "" && engine != w.Target {
			return draft, engine, lines
		}
		if w.Target == "AG App" {
			return draft, "agy", lines
		}
		return draft, "target", lines
	}
	return draft, "manual", nil
}
