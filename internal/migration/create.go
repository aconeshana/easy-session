package migration

import (
	"encoding/json"
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func Preview(e *Env, row M) (M, *Plan) {
	return preview(row, e, nil)
}

func preview(row M, e *Env, outputs traceOutputs) (M, *Plan) {
	before := recap.Version(row)
	d := adapters.Parse(row)
	Require(before != "" && before == recap.Version(row), "源正在写入，请稍后重试")
	v, _, _ := strings.Cut(before, "-")
	p := Project(e, d, row.S("cwd"))
	p.SourceHash = Digest(row.S("path"))
	Require(before == recap.Version(row), "源已变化，请刷新")
	plans := M{}
	for _, target := range []string{"Codex", "Claude", "agy", "AG App"} {
		plans[target] = describe(d, target)
	}
	tracePreview(row, d, p, outputs)
	preparePairs(row, d, p, outputs)
	Require(before == recap.Version(row), "源已变化，请刷新")
	t := recap.Timeline(d.Events)
	local, payload := recap.Summary(t)
	destinations := M{"Claude": adapters.ClaudeDirectory(e.Home+"/.claude/projects", row.S("cwd")), "Codex": e.Home + "/.codex/sessions", "agy": e.Root, "AG App": e.Root}
	index := map[string]string{
		"Codex":  "/.codex/state_5.sqlite",
		"AG App": "/.gemini/antigravity/conversation_summaries.db",
		"agy":    "/.gemini/antigravity-cli/conversation_summaries.db",
	}[row.S("src")]
	if index != "" && Regular(e.Home+index) {
		index = e.Home + index
	} else {
		index = ""
	}
	valid := Dir(row.S("cwd"))
	if !valid {
		delete(destinations, "Claude")
	}
	return M{"projectAvailable": valid, "sourceIndex": index, "destinationRoots": destinations, "plans": plans, "sourceHash": p.SourceHash, "packet": p.Packet, "timeline": t, "local": local, "payload": payload, "cache": recap.Cached(e, row), "desktop": e.Exe != "", "items": p.Items, "state": d.State, "counts": p.Counts, "warnings": d.Warnings, "version": v, "cwd": row.S("cwd"), "total": len(d.Events)}, p
}
func ensure(e *Env, r M, verify bool) {
	if !r.B("desktop") {
		return
	}
	before := JSON(r)
	desktop.Ensure(e, r, verify)
	if !verify && JSON(r) == before {
		return
	}
	if verify && r.S("hash") == "" {
		r["state"] = "已回读"
		r["command"], _ = adapters.Shell(r.S("cwd"), e.Exe, "resume", r.S("id"))
	}
	store.Update(e, r)
}

// Existing v3 receipts with selected events used insertion-ordered JSON.
// Compare the saved event identities and original text digest before reusing.
func sameSelection(e *Env, r M, p *Plan, base, extra []any) bool {
	if len(p.Selected) == 0 || r.N("eventCount") != len(p.Selected) {
		return false
	}
	path := store.Folder(e, r.S("key")) + "/events.json"
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var raw struct{ Events []json.RawMessage }
	if json.Unmarshal(b, &raw) != nil || len(raw.Events) != len(p.Selected) {
		return false
	}
	seq := []json.RawMessage{}
	for i, a := range raw.Events {
		if Decode(string(a)).N("seq") != p.Selected[i].N("seq") {
			return false
		}
		seq = append(seq, a)
	}
	return Hash(Legacy(append(append(base, seq), extra...))) == r.S("operation")
}
func Create(e *Env, q M) M {
	row := q.Obj("row")
	e.Progress("检查项目与源版本")
	e.Check()
	var outputs traceOutputs
	if nativeTarget(q.S("target")) {
		outputs = traceOutputs{}
	}
	view, p := preview(row, e, outputs)
	Require(q.S("version") == view.S("version"), "源有新消息，请重新预览")
	target, cwd := q.S("target"), row.S("cwd")
	Require(Dir(cwd), "源项目目录不可用，请恢复原目录后重新预览")
	Require(target != row.S("src") && adapters.Lookup(target).CanReceive(), "请选择另一工具")
	Require(q.S("summary") == "" && len(q.Obj("summary")) == 0, "迁移已停用附加转交摘要")
	desk := target == "Codex" && q.B("desktopImport")
	mode := target
	if desk {
		mode = "Codex Desktop"
	}
	original := p.Source
	if _, explicit := q["events"]; nativeTarget(target) && !explicit {
		q["events"] = defaultTraceEvents(p, ids(q["exclude"]))
	}
	retained := selected(p, q)
	Route(p, q, mode)
	p.Source = retained
	Require(q.S("sourceHash") == "" || q.S("sourceHash") == p.SourceHash, "源已变化")
	w := conversionWindow(retained, target)
	if nativeTarget(target) {
		Require(q.S("draft") == "" && !q.B("includeSummary"), "原生转换不接受转交摘要")
	}
	draft, origin, examined := draftFor(e, q, p, w)
	name := Title(row, view)
	args := []any{row.S("src"), row.S("id"), target, cwd, q.S("version"), p.Items, desk}
	var extra []any
	if nativeTarget(target) {
		extra = append(extra, "native-24", name, p.SourceHash)
	}
	if desk {
		extra = append(extra, "paginated", w.Mode)
	}
	base := slices.Clone(args)
	if len(p.Selected) > 0 {
		args = append(args, p.Selected)
	}
	op := Hash(Legacy(append(args, extra...)))
	if draft != "" {
		op = Hash(JSON([]string{op, draft, p.SourceHash}))
		if origin != "target" && origin != "manual" {
			op = Hash(JSON([]string{op, origin}))
		}
	}
	unlock := store.Lock(e.Root, op)
	defer unlock()
	logs := store.Logs(e)
	for _, old := range logs {
		if Has(old.S("state"), "已撤回", "未写入会话") {
			continue
		}
		match := old.S("operation") == op && (old.S("sourceHash") == "" || old.S("sourceHash") == p.SourceHash)
		if !match && !nativeTarget(target) && draft == "" && old.S("manifest") == "" && old.S("version") == q.S("version") && old.S("source") == row.S("id") && old.S("target") == target && old.S("cwd") == cwd {
			match = sameSelection(e, old, p, base, extra)
		}
		if match {
			ensure(e, old, false)
			old["reused"] = true
			return old
		}
	}
	e.Check()
	p.Packet["title"] = name
	Require(strings.HasPrefix(recap.Version(row), view.S("version")+"-"), "源已变化，请刷新")
	key := ID()
	folder := e.Root + "/" + key
	Must(os.Mkdir(folder, 0700))
	r := M{"key": key, "source": row.S("id"), "src": row.S("src"), "target": target, "cwd": cwd, "date": time.Now().Format("2006-01-02 15:04"), "state": "等待写入", "id": "", "command": "", "version": view["version"], "task": view["state"], "counts": p.Counts, "warnings": view["warnings"], "desktop": desk, "operation": op}
	update := func(v M) { store.Update(e, r.Merge(v)) }
	update(M{"suggestedTitle": name, "nativeTitle": false})
	done := false
	defer func() {
		if !done {
			state := "未写入会话"
			if r.S("id") != "" || r.B("submitted") {
				state = "未完成，请核查"
			}
			update(M{"state": state})
		}
	}()
	e.Progress("写入本地 JSON 分片")
	outputs.linkArchive(original, p, &w)
	var bundle M
	if nativeTarget(target) {
		bundle = checkpoint.NativeArchive(e, folder, row, p, w)
		outputs.attach(p, folder)
		if target == "Codex" && e.Exe == "" && w.Mode == "REUSE" {
			bundle["checkpointMode"] = "FULL"
			bundle["compactLocalOnly"] = true
		} else if w.Mode == "REUSE" {
			applyBoundary(p, w)
		}
	} else {
		bundle = checkpoint.Export(e, folder, row, p, w, draft, origin, examined)
	}
	delete(bundle, "indexHint")
	update(bundle)
	Require(Digest(row.S("path")) == p.SourceHash, "源已变化，请刷新")
	if len(p.Selected) > 0 {
		pairs := 0
		for _, v := range p.Special {
			pairs += len(v)
		}
		store.Save(folder+"/events.json", M{"schema": p.Packet["schema"], "events": p.Selected})
		update(M{"eventCount": len(p.Selected), "eventMode": mode, "nativePairs": pairs})
	}
	record := func(id, path string) { update(M{"id": id, "path": path, "state": "待核验"}) }
	cmd := []string{}
	state := "已回读"
	e.Progress("检查工作目录")
	e.Check()
	switch {
	case desk || target == "Codex" && e.Exe != "":
		pid := ""
		if desk {
			pid = desktop.Register(e, Real(cwd), desktop.Remember(logs, cwd))
			update(M{"projectID": pid, "workspaceRequested": true})
		} else {
			r["bundledResume"] = true
		}
		e.Progress("转换原生会话")
		e.Check()
		desktop.Trace(e, Real(cwd), name, pid, p.Items, p, update)
		cmd = []string{e.Exe, "resume", r.S("id")}
	case target == "AG App":
		path := folder + "/start.json"
		Require(Regular(path), "转交文件不可用")
		// No thread ID or command exists before the user sends this in the App.
		update(M{"path": path, "state": appPending, "hash": Digest(path), "handoff": "app", "nativeVerified": false})
		done = true
		return r
	case target == "agy":
		e.Progress("生成 JSON 交接包")
		path := folder + "/start.json"
		record(key, path)
		Require(Regular(path), "检查点写入失败")
		state = "待交接 JSON"
		cmd = []string{e.Bin + "/agy"}
	default:
		e.Progress("创建独立会话")
		e.Check()
		if target == "Claude" {
			adapters.Claude(e.Home+"/.claude/projects", cwd, p, record)
			cmd = []string{e.Bin + "/claude", "--resume", r.S("id")}
		} else {
			adapters.Codex(e, cwd, p, record, name)
			r["bundledResume"] = e.Exe != ""
			cmd = []string{First(e.Exe, e.Bin+"/codex"), "resume", r.S("id")}
		}
		readback(e, p, cwd, target, r.S("path"))
	}
	e.Progress("核验目标副本")
	command, _ := adapters.Shell(cwd, cmd...)
	update(M{"nativeTitle": nativeTarget(target), "hash": Digest(r.S("path")), "state": state, "command": command})
	done = true
	return r
}
func readback(e *Env, p *Plan, cwd, target, path string) {
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	if target == "Claude" {
		Require(adapters.ClaudeTitle(path, id) == p.Packet.S("title"), "标题回读不一致")
	}
	d := adapters.Parse(M{"src": target, "path": path, "id": id})
	if target == "Claude" {
		stamps, _ := p.Packet["traceTimes"].(map[int]M)
		for _, stamp := range stamps {
			if b := stamp.Obj("compactBefore"); b != nil {
				w := conversionWindow(d, target)
				Require(w.Mode == "REUSE" && w.Summary == b.S("summary"), "压缩边界回读不符")
			}
		}
	}
	var back, actual, want []Item
	for _, a := range d.Events {
		if Has(a.Kind, "user", "assistant") {
			back = append(back, Item{a.Kind, First(a.Local, a.Text)})
		}
	}
	expected := slices.Clone(p.Items)
	for i := range expected {
		expected[i][1] = Clean(expected[i][1])
	}
	Require(slices.Equal(back[max(0, len(back)-len(p.Items)):], expected), "回读不一致，已保留收据")
	if len(p.Special) == 0 {
		return
	}
	for i := range p.Items {
		for _, a := range p.Special[i] {
			want = append(want, Item{a.S("nativeID"), First(a.S("displayOutput"), a.S("value"))})
		}
	}
	calls := map[string]bool{}
	for _, event := range d.Events {
		if event.Kind == "call" {
			calls[event.Ref] = true
		}
		if event.Kind == "result" && calls[event.Ref] {
			actual = append(actual, Item{event.Ref, event.Local})
			delete(calls, event.Ref)
		}
	}
	Require(len(actual) == len(want) && len(calls) == 0, "工具配对回读不符")
	for i, b := range want {
		Require((b[0] == "" || b[0] == actual[i][0]) && b[1] == actual[i][1], "工具结果回读不符")
	}
}
