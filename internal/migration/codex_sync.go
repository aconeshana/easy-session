package migration

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"
	"path/filepath"
	"strings"
)

// Local changes are committed atomically first. Native operations are
// independent, recoverable attempts, with per-ID results and receipt state.
func syncCopies(e *Env, q M, rows []M, restore bool) M {
	results := []M{}
	for _, row := range rows {
		if row.S("src") != "Codex" || !row.B("syncCodex") {
			continue
		}
		results = append(results, syncOne(e, row, restore, q.B("removeEmpty")))
	}
	return M{"syncResults": results}
}
func syncOne(e *Env, row M, restore, remove bool) (result M) {
	result = M{"uid": row.S("uid"), "ok": false}
	defer func() {
		if x := recover(); x != nil {
			result["reason"] = "请刷新后重试"
			if f, ok := x.(Fault); ok {
				result["reason"] = f.Error()
			}
		}
	}()
	id := CheckID(row.S("id"))
	Require(row.S("uid") == "Codex/"+id && row.S("src") == "Codex", "会话标识不符")
	unlock := store.Lock(e.Root, "codex-sync")
	defer unlock()
	logs := store.Logs(e)
	var receipt M
	for _, item := range logs {
		if item.S("target") == "Codex" && item.S("state") == "已回读" && item.S("id") == id {
			Require(receipt == nil, "多个收据，未同步")
			receipt = item
		}
	}
	Require(receipt != nil, "仅支持本应用导入的副本")
	release := store.Lock(e.Root, receipt.S("key"))
	defer release()
	r := store.Receipt(e, receipt.S("key"))
	Require(r.S("id") == id && r.S("target") == "Codex" && r.S("state") == "已回读", "导入状态已变化")
	save := func(change M) { store.Update(e, r.Merge(change)) }
	save(M{"pendingSync": true, "syncRestore": restore})
	cwd, pid := r.S("cwd"), r.S("projectID")
	path := row.S("path")
	root := e.Home + "/.codex/"
	active := Within(path, root+"sessions")
	Require(Regular(path) && (active || Within(path, root+"archived_sessions")) && strings.HasSuffix(strings.TrimSuffix(filepath.Base(path), ".zst"), id+".jsonl") && row.S("previewVersion") != "" && recap.Version(row) == row.S("previewVersion"), "会话文件已变化，请刷新")
	var head M
	Must(adapters.Lines(path, func(_ int, m M) bool { head = m; return false }))
	Require(head.S("type") == "session_meta" && head.Obj("payload").S("id") == id, "原生会话不匹配")
	exe := e.Exe
	if exe == "" && !r.B("desktop") {
		exe = e.Bin + "/codex"
	}
	c := desktop.Start(exe, e.Home, nil)
	defer c.Close()
	t := c.Call("thread/read", M{"threadId": id, "includeTurns": false}).Obj("thread")
	Require(t.S("id") == id && t.S("path") != "" && Real(t.S("path")) == Real(path) && recap.Version(row) == row.S("previewVersion"), "请刷新核对 Codex 会话")
	if r.B("desktop") {
		Require(Dir(cwd) && Real(t.S("cwd")) == Real(cwd) && Has(t.S("projectId"), pid, "", r.S("restoringProject")), "项目已变化，未操作")
	}
	if active != restore {
		method := "thread/archive"
		if restore {
			method = "thread/unarchive"
		}
		c.Call(method, M{"threadId": id})
	}
	after := c.Call("thread/read", M{"threadId": id, "includeTurns": false}).Obj("thread")
	base := "archived_sessions"
	if restore {
		base = "sessions"
	}
	Require(after.S("id") == id && Regular(after.S("path")) && Within(after.S("path"), root+base), "请核对 Codex 归档状态")
	if !restore {
		r["listed"] = false
	}
	save(M{"nativeArchived": !restore, "path": after.S("path")})
	result["nativeVerified"] = true
	result["nativeChanged"] = active != restore
	if restore && r.B("desktop") && pid != "" {
		var removed M
		for _, v := range logs {
			if v.S("removedProject") == pid && v.S("cwd") == cwd {
				removed = v
				break
			}
		}
		target := desktop.RestoreMembership(c, r, removed, save)
		save(M{"projectID": target, "listed": true, "restoringProject": ""})
		result["project"] = "restored"
	} else if remove && !restore && r.B("desktop") && pid != "" {
		owned := map[string]bool{}
		for _, v := range logs {
			if v.S("target") == "Codex" && v.S("state") == "已回读" && v.S("projectID") == pid && v.S("cwd") == cwd {
				owned[v.S("id")] = true
			}
		}
		status := desktop.RemoveEmpty(c, r, owned, save)
		result["project"] = status
		if status == "removed" {
			result["desktopListed"] = desktop.LegacyRoot(e, pid, cwd)
			save(M{"removedProject": pid, "removingProject": ""})
		}
	}
	save(M{"pendingSync": false})
	result["desktopChanged"] = r.B("desktop") && (active != restore || result.S("project") == "removed")
	result["ok"] = true
	return
}

// CheckArchive is an independent read of persisted Codex state. Do not open
// the working directory or thread: those actions may re-register the project.
func CheckArchive(e *Env, id string) M {
	CheckID(id)
	var receipt M
	for _, r := range store.Logs(e) {
		if r.S("target") == "Codex" && r.S("state") == "已回读" && r.S("id") == id {
			Require(receipt == nil, "多个收据，无法核对")
			receipt = r
		}
	}
	Require(receipt != nil, "未找到已回读的副本")
	exe := e.Exe
	if exe == "" && !receipt.B("desktop") {
		exe = e.Bin + "/codex"
	}
	c := desktop.Start(exe, e.Home, nil)
	defer c.Close()
	t := c.Call("thread/read", M{"threadId": id, "includeTurns": false}).Obj("thread")
	path := t.S("path")
	Require(t.S("id") == id && Regular(path), "未找到原生会话")
	base := e.Home + "/.codex/"
	archived := Within(path, base+"archived_sessions")
	Require(archived || Within(path, base+"sessions"), "无法核对原生位置")
	out := M{"archived": archived}
	pid, cwd := receipt.S("projectID"), receipt.S("cwd")
	if receipt.B("desktop") && pid != "" && Dir(cwd) && Real(t.S("cwd")) == Real(cwd) {
		ids := desktop.Candidates(c, cwd)
		switch {
		case len(ids) == 0 && t.S("projectId") == "":
			out["desktopListed"] = desktop.LegacyRoot(e, pid, cwd)
			out["project"] = "absent"
		case len(ids) == 1 && ids[0] == pid:
			out["project"] = "present"
		default:
			out["project"] = "unknown"
		}
	}
	return out
}
