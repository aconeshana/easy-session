package migration

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"
	"maps"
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
	w := checkpoint.ForMigration(d, target)
	m := w.Public()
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

func restrict(p *Plan, w checkpoint.Window, draft, hint string) {
	var items []Item
	special := map[int][]M{}
	times, _ := p.Packet["traceTimes"].(map[int]M)
	retainedTimes := map[int]M{}
	prefix := hint
	if draft != "" {
		prefix += "\n\n历史交接 · " + draft
	}
	if w.Summary != "" && (draft == "" || w.Mode != "REVIEW") {
		prefix += "\n\n历史摘要 · " + w.Summary
	}
	if w.Mode == "FULL" {
		items = p.Items
		special = p.Special
		retainedTimes = times
	} else {
		for i, item := range p.Items {
			if p.ActiveLines[i] < w.Start {
				continue
			}
			retainedTimes[len(items)] = times[i]
			if len(p.Special[i]) > 0 {
				special[len(items)] = p.Special[i]
			}
			items = append(items, item)
		}
	}
	if len(items) == 0 || items[0][0] != "user" {
		items = append([]Item{{"user", prefix}}, items...)
		moved := map[int][]M{}
		for i, list := range special {
			if len(list) > 0 {
				moved[i+1] = list
			}
		}
		special = moved
		shifted := map[int]M{}
		for idx, stamp := range retainedTimes {
			shifted[idx+1] = stamp
		}
		retainedTimes = shifted
	} else {
		items[0][1] = prefix + "\n\n" + visibleText(items[0][1])
	}
	if len(JSON(items))+len(JSON(special)) > w.Limit+8192 {
		Require(w.Mode == "REVIEW", "投影超出上限，请减少事件选择")
		items = []Item{{"user", prefix + "\n最新一轮超出窗口，请按需查看 recent/index.json 的最后一轮及其完整分片。"}}
		special = map[int][]M{}
		p.Counts["整轮引用"] = 1
	}
	p.Packet["traceTimes"] = retainedTimes
	p.Items, p.Special = items, special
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

// Reserve the whole active conversation before admitting tool pairs.
// Keep the newest contiguous suffix and never trim native display items.
func fitDesktopTools(p *Plan, w checkpoint.Window) {
	if len(p.Special) == 0 {
		return
	}
	stamps := p.Packet["traceTimes"].(map[int]M)
	split := 0
	remaining := w.Limit
	for i := 0; i <= len(p.Items); i++ {
		if b := stamps[i].Obj("compactBefore"); b != nil {
			split = i
			remaining = w.Limit - len(JSON(b)) - 256
		}
	}
	for _, item := range p.Items[split:] {
		remaining -= len(JSON(visibleText(item[1]))) + 144
	}
	for i := len(p.Items) - 1; i >= split; i-- {
		batch := p.Special[i]
		for j := len(batch) - 1; j >= 0; j-- {
			v := batch[j]
			// Covers both response envelopes, call IDs and redacted result.
			remaining -= 512 + len(JSON(JSON(v.Obj("action")))) + len(v.S("value")) + len(v.S("name"))
			if remaining < 0 {
				batch[j] = maps.Clone(v)
				batch[j]["historyOnly"] = true
				p.Counts["仅历史工具"] = p.Counts.N("仅历史工具") + 1
			}
		}
	}
}

// Preserve the user-visible stream independently of the model's window.
// There is no synthetic user turn. The replacement is serialized between
// existing items and only carries an explicit plaintext summary and index.
func restrictDesktop(p *Plan, w checkpoint.Window, draft, hint string) {
	if w.Mode == "FULL" {
		// Display metadata and output bodies are not model history.
		tools := p.Special
		p.Special = nil
		restrict(p, w, draft, hint)
		p.Special = tools
		fitDesktopTools(p, w)
		return
	}
	summary := draft
	if w.Mode == "REUSE" {
		summary = w.Summary
		if draft != "" {
			summary += "\n\n补充说明 · " + draft
		}
	}
	Require(strings.TrimSpace(summary) != "", "缺少可用的明文摘要")
	old, _ := p.Packet["traceTimes"].(map[int]M)
	stamps := map[int]M{}
	var items []Item
	tools := map[int][]M{}
	split := 0
	for i, x := range p.Items {
		// The verified source summary is represented by the boundary itself.
		if w.State == "PORTABLE" && p.ActiveLines[i] == w.Boundary && strings.HasPrefix(x[1], Mark+`{"summary":`) && len(p.Special[i]) == 0 {
			continue
		}
		n := len(items)
		items = append(items, x)
		stamps[n] = M{}.Merge(old[i])
		if len(p.Special[i]) > 0 {
			tools[n] = p.Special[i]
		}
		if p.ActiveLines[i] < w.Start {
			split = n + 1
		}
	}
	Require(len(items) > 0, "没有可保留的可见消息")
	cost := len(JSON(summary)) + len(hint) + 256
	for i := split; i < len(items); i++ {
		cost += len(JSON(visibleText(items[i][1]))) + 144
	}
	if cost > w.Limit {
		Require(w.Mode == "REVIEW", "摘要及尾部超出安全窗口，请减少所选事件")
		p.Counts["整轮引用"] = 1
		split = len(items)
		hint += "\n最新一轮超出窗口，完整记录见 recent/index.json 及其分片。"
	}
	if stamps[split] == nil {
		stamps[split] = M{}
	}
	stamps[split]["compactBefore"] = M{"summary": summary, "hint": hint}
	p.Packet["traceTimes"] = stamps
	p.Items, p.Special = items, tools
	fitDesktopTools(p, w)
}
