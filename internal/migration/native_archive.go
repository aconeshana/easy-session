package migration

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"
)

// Deliberately omit modelProviders and sourceKinds: [] would include other
// providers and authors that are not part of the default interactive list.
func visibleThreads(c desktop.RPC, archived bool) map[string]string {
	q := M{"currentAccountOnly": true, "useStateDbOnly": true, "archived": archived, "limit": 100}
	ids := map[string]string{}
	cursors := map[string]bool{}
	for {
		page := c.Call("thread/list", q)
		switch page["data"].(type) {
		case []any, []M:
		default:
			panic(Fault("Codex 列表不可用"))
		}
		for _, t := range page.All("data") {
			if id := t.S("id"); id != "" {
				ids[id] = First(t.S("path"), "missing")
			}
		}
		if page["nextCursor"] == nil {
			return ids
		}
		cursor := page.S("nextCursor")
		Require(cursor != "" && !cursors[cursor], "Codex 分页不完整")
		cursors[cursor] = true
		q["cursor"] = cursor
	}
}

func MarkNative(e *Env, lib M) {
	lib["indexUnavailable"] = true
	defer func() {
		if recover() != nil {
			lib["indexUnavailable"] = true
		}
	}()
	c := desktop.Start(e.Exe, e.Home, nil)
	defer c.Close()
	archived := visibleThreads(c, true)
	mergeArchive(lib, archived)
	active := visibleThreads(c, false)
	for _, r := range lib.All("rows") {
		if r.S("src") != "Codex" || r.B("native") {
			continue
		}
		p := active[r.S("id")]
		r["codexVisible"] = p != "" && (p == r.S("path") || Regular(p) && Real(p) == Real(r.S("path")))
	}
	lib["indexUnavailable"] = false
}

// Vendor mutations are not a distributed transaction. Validate the entire
// snapshot first, then report each outcome. Never substitute a local tag.
func NativeOrganize(e *Env, q M) M {
	rows := q.All("rows")
	action := q.S("action")
	restore := action == "codexRestore"
	Require((restore || action == "codexArchive") && q.S("confirm") == action && len(rows) > 0 && len(rows) == q.N("count"), "请确认 Codex 操作")
	tags := store.Tags(e)
	owners := map[string]bool{}
	for _, r := range store.Logs(e) {
		if r.S("target") == "Codex" && r.S("state") == "已回读" {
			owners[r.S("id")] = true
		}
	}
	c := desktop.Start(e.Exe, e.Home, nil)
	defer c.Close()
	listed := visibleThreads(c, restore)
	seen := map[string]bool{}
	folder := "sessions"
	if restore {
		folder = "archived_sessions"
	}
	for _, row := range rows {
		id := CheckID(row.S("id"))
		uid := "Codex/" + id
		tag := tags[uid]
		Require(row.S("src") == "Codex" && row.S("uid") == uid && row.S("confirm") == uid && !seen[id] && row["rev"] != nil && tag.N("rev") == row.N("rev") && (Has(tag.S("bucket"), "", "active") || (restore && q.B("restoreLocal") && row.S("bucket") == tag.S("bucket"))), "归档范围已变化")
		seen[id] = true
		p := listed[id]
		Require(Regular(p) && Within(p, e.Home+"/.codex/"+folder) && Real(p) == Real(row.S("path")) && row.S("previewVersion") != "" && recap.Version(row) == row.S("previewVersion"), "会话已变化或不在当前 Codex 列表")
	}
	results := []M{}
	changed := 0
	for _, row := range rows {
		var out M
		if owners[row.S("id")] {
			out = syncOne(e, row, restore, q.B("removeEmpty"))
		} else {
			out = changeOriginal(e, c, row, restore)
		}
		if out.B("ok") && restore && q.B("restoreLocal") && !Has(row.S("bucket"), "", "active") {
			func() {
				defer func() {
					if recover() != nil {
						out["ok"] = false
						out["nativeVerified"] = true
						out["reason"] = "Codex 已恢复，请刷新后恢复本地显示"
					}
				}()
				store.Change(e, row, "restore")
			}()
		}
		if out.B("ok") {
			changed++
		}
		results = append(results, out)
	}
	return M{"changed": changed, "syncResults": results}
}
func changeOriginal(e *Env, c desktop.RPC, row M, restore bool) (out M) {
	out = M{"uid": row.S("uid"), "ok": false, "reason": "请刷新核对 Codex 状态"}
	defer func() {
		if recover() != nil {
			out["ok"] = false
		}
	}()
	id := row.S("id")
	desktopOrigin := false
	read := func() string {
		t := c.Call("thread/read", M{"threadId": id, "includeTurns": false}).Obj("thread")
		Require(t.S("id") == id && Regular(t.S("path")), "无法核对原生会话")
		desktopOrigin = Has(t.S("originator"), "codex_work_desktop")
		return t.S("path")
	}
	Require(Real(read()) == Real(row.S("path")) && recap.Version(row) == row.S("previewVersion"), "会话已变化")
	method, base := "thread/archive", "archived_sessions"
	if restore {
		method, base = "thread/unarchive", "sessions"
	}
	c.Call(method, M{"threadId": id})
	path := read()
	Require(Within(path, e.Home+"/.codex/"+base) && Real(visibleThreads(c, !restore)[id]) == Real(path), "归档状态未确认")
	out["nativeChanged"] = true
	out["desktopChanged"] = desktopOrigin
	out["ok"] = true
	return
}

// Even an unavailable transcript counts in the native archive. Never enable
// mutation or history preview for a missing or conflicting file.
func mergeArchive(lib M, archived map[string]string) {
	rows := lib.All("rows")
	seen := map[string]bool{}
	for _, r := range rows {
		if r.S("src") != "Codex" {
			continue
		}
		id := r.S("id")
		p, listed := archived[id]
		if r.B("native") {
			r["codexVisible"] = listed
		}
		if !listed {
			continue
		}
		seen[id] = true
		if !r.B("native") || !Regular(p) || Real(p) != Real(r.S("path")) {
			r["native"] = true
			r["codexVisible"] = true
			r["indexOnly"] = true
		}
	}
	for id := range archived {
		if !seen[id] {
			rows = append(rows, M{"src": "Codex", "uid": "Codex/" + id, "id": id, "title": id, "native": true, "codexVisible": true, "indexOnly": true, "bucket": "active"})
		}
	}
	lib["rows"] = rows
}
