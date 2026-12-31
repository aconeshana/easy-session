package migration

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/catalog"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func archive(e *Env, r M, restore bool) {
	exe := e.Bin + "/codex"
	if r.B("desktop") || r.B("bundledResume") {
		exe = e.Exe
	}
	c := desktop.Start(exe, e.Home, nil)
	defer c.Close()
	method := "thread/archive"
	if restore {
		method = "thread/unarchive"
	}
	c.Call(method, M{"threadId": CheckID(r.S("id"))})
}
func Organize(e *Env, q M) M {
	row, action := q.Obj("row"), q.S("action")
	Require(!Has(action, "dismiss", "archive"), "请使用原生归档或从废纸篓确认范围")
	adapters.Lookup(row.S("src"))
	uid := catalog.UID(row)
	Require(row.S("id") != "" && row.S("uid") == uid, "记录不匹配")
	if Has(action, "trash", "nativeArchive", "nativeRestore") {
		Require(q.S("confirm") == uid, "需要确认当前会话")
	}
	if row.B("syncCodex") && Has(action, "trash", "restore", "repairArchive", "repairRestore") {
		Require(q.S("confirm") == uid && row.S("src") == "Codex", "需要确认同步范围")
		if Has(action, "repairArchive", "repairRestore") {
			tag := store.Tags(e)[uid]
			Require(tag.N("rev") == row.N("rev"), "本地状态已变化")
			return syncCopies(e, q, []M{row}, action == "repairRestore")
		}
		out := store.Change(e, row, action)
		return out.Merge(syncCopies(e, q, []M{row}, action == "restore"))
	}
	if row.S("src") == "Claude" && Has(action, "trash", "restore", "syncClaude") {
		Require(q.S("confirm") == uid || !row.B("moveClaude") && action == "restore", "请确认当前会话")
		var out M
		store.WithClaude(e, []M{row}, action, func() { out = store.Change(e, row, action) })
		return out
	}
	if !Has(action, "nativeArchive", "nativeRestore") {
		return store.Change(e, row, action)
	}
	restore := action == "nativeRestore"
	id, path := CheckID(row.S("id")), row.S("path")
	base := e.Home + "/.codex/sessions"
	if restore {
		base = e.Home + "/.codex/archived_sessions"
	}
	Require(row.S("src") == "Codex" && Regular(path) && Within(path, base) && strings.HasSuffix(strings.TrimSuffix(path, ".zst"), id+".jsonl"), "请刷新会话位置")
	var owned M
	for _, r := range store.Logs(e) {
		if r.S("id") == id && r.S("target") == "Codex" && r.S("state") == "已回读" {
			owned = r
			break
		}
	}
	Require(owned != nil, "仅管理本应用导入的 Codex 副本")
	var head M
	Must(adapters.Lines(path, func(_ int, m M) bool { head = m; return false }))
	info, err := os.Stat(path)
	Must(err)
	Require(head.S("type") == "session_meta" && head.Obj("payload").S("id") == id && info.ModTime().Unix() == int64(row.N("mtime")), "会话已变化，请刷新")
	archive(e, owned, restore)
	for _, v := range catalog.List(e) {
		if v.S("src") == "Codex" && v.S("id") == id && !Regular(path) && strings.Contains(v.S("path"), "/archived_sessions/") != restore {
			return M{"ok": true}
		}
	}
	panic(Fault("请刷新核对原生状态"))
}
func Source(e *Env, q M) M {
	r := q.Obj("row")
	valid := false
	for _, x := range catalog.List(e) {
		if catalog.UID(x) == catalog.UID(r) && x.S("cwd") == r.S("cwd") && x.S("path") == r.S("path") {
			valid = true
			break
		}
	}
	Require(valid, "请刷新后重试")
	cmd, script := adapters.Command(e, r, q, true)
	if !q.B("launch") {
		return M{"command": cmd}
	}
	Require(q.S("confirm") == cmd, "启动信息已变化，请重新预览")
	dir := e.Root + "/commands"
	Must(os.MkdirAll(dir, 0700))
	path := dir + "/" + ID() + ".command"
	adapters.WriteNew(path, []byte(script), 0700)
	return M{"script": path}
}
func Manage(e *Env, q M) M {
	key := CheckID(q.S("key"))
	unlock := store.Lock(e.Root, key)
	defer unlock()
	r := store.Receipt(e, key)
	dir := store.Folder(e, key)
	ready := Has(r.S("state"), "已回读", "待交接 JSON", "仅交接文本", "已关联 agy 新会话")
	path := r.S("path")
	switch q.S("op") {
	case "appHandoff", "verifyApp":
		return appHandoff(e, r, dir, q.S("op") == "verifyApp")
	case "retrySource":
		Require(r.S("target") == "Codex" && !r.B("desktop"), "请从原始会话重新预览")
		var found []M
		for _, v := range catalog.List(e) {
			if v.S("src") == r.S("src") && v.S("id") == r.S("source") {
				found = append(found, v)
			}
		}
		Require(len(found) == 1, "无法唯一定位原始转录")
		return found[0]
	case "workspace", "verifyDesk":
		Require(r.B("desktop") && r.S("id") != "" && r.S("state") != "已撤回", "没有可核验的桌面线程")
		if q.S("op") == "workspace" {
			Require(ready, "无法打开项目")
			ensure(e, r, false)
			desktop.Open(e, Real(r.S("cwd")))
		} else {
			ensure(e, r, true)
		}
		return r
	case "launchPreview", "terminal":
		Require(ready, "不可启动")
		cmd, script := adapters.Command(e, r, q, false)
		if q.S("op") == "terminal" && q.B("checkLaunch") {
			exe := e.Bin + "/" + adapters.Lookup(r.S("target")).Executable
			if r.S("target") == "Claude" {
				exe = adapters.Launcher(e, q.S("launcher"))
			}
			if r.S("target") == "Codex" && (r.B("desktop") || r.B("bundledResume")) {
				exe = e.Exe
			}
			info, err := os.Stat(exe)
			Require(err == nil && info.Mode().IsRegular() && syscall.Access(exe, 1) == nil, "未找到可执行的目标工具。请检查安装或展开启动选项。")
			Require(Dir(r.S("cwd")), "目标项目目录不可用")
		}
		if q.S("op") == "launchPreview" {
			return r.Merge(M{"command": cmd, "launcher": q.S("launcher"), "tested": q.B("tested")})
		}
		Require(q.S("preview") == "" || q.S("preview") == cmd, "命令已变化，请重新预览")
		tmp := dir + "/" + ID() + ".command"
		dest := dir + "/continue.command"
		adapters.WriteNew(tmp, []byte(script), 0700)
		Must(os.Rename(tmp, dest))
		return M{"script": dest}
	case "undo":
		Require(ready && Regular(path) && Digest(path) == r.S("hash"), "已变化或已撤回，拒绝处理")
		id := CheckID(r.S("id"))
		if r.S("target") == "Codex" {
			Require(Within(path, e.Home+"/.codex/sessions") && strings.HasSuffix(path, id+".jsonl"), "路径不符")
			archive(e, r, false)
		} else {
			Require(r.S("target") == "agy" && Has(path, dir+"/context.txt", dir+"/start.json") || r.S("target") == "Claude" && Within(path, e.Home+"/.claude/projects") && filepath.Base(path) == id+".jsonl", "路径不符")
			dest := dir + "/withdrawn"
			_, err := os.Lstat(dest)
			Require(os.IsNotExist(err), "已撤回")
			Must(os.Rename(path, dest))
		}
		r.Merge(M{"state": "已撤回", "command": ""})
	case "link":
		Require(r.S("target") == "agy" && Has(r.S("state"), "仅交接文本", "待交接 JSON") && Has(path, dir+"/context.txt", dir+"/start.json") && Regular(path) && Digest(path) == r.S("hash"), "交接文本已变化或不可用")
		data, err := os.ReadFile(path)
		Must(err)
		info, err := os.Stat(path)
		Must(err)
		var hits []string
		for _, row := range catalog.List(e) {
			if row.S("src") != "agy" || row.S("cwd") != r.S("cwd") || int64(row.N("mtime")+2) < info.ModTime().Unix() {
				continue
			}
			_ = adapters.Lines(row.S("path"), func(_ int, x M) bool {
				if x.S("type") != "USER_INPUT" {
					return true
				}
				if len(data) > 0 && strings.Contains(x.S("content"), string(data)) {
					hits = append(hits, CheckID(row.S("id")))
				}
				return false
			})
		}
		Require(len(hits) == 1, "未找到唯一匹配。请在同一目录提交完整交接文本。")
		r["agyID"] = hits[0]
		r["state"] = "已关联 agy 新会话"
		r["command"], _ = adapters.Command(e, r, M{}, false)
	default:
		panic(Fault("未知操作"))
	}
	store.Update(e, r)
	return r
}

// Confirm the exact ordered selection before any local changes or sync attempts.
func BatchOrganize(e *Env, q M) M {
	action := q.S("action")
	rows := q.All("rows")
	Require(Has(action, "trash", "dismiss") && q.S("confirm") == action && len(rows) > 0 && len(rows) == q.N("count"), "请重新确认批量范围")
	seen := map[string]bool{}
	for _, r := range rows {
		adapters.Lookup(r.S("src"))
		uid := catalog.UID(r)
		Require(r.S("id") != "" && r.S("uid") == uid && r.S("confirm") == uid && !seen[uid] && r["rev"] != nil, "会话清单已变化，请刷新")
		seen[uid] = true
	}
	if q["projectSrc"] != nil || q["projectCWD"] != nil || q["projectPaths"] != nil {
		src := q.S("projectSrc")
		paths, ok := q["projectPaths"].([]any)
		if q["projectPaths"] == nil {
			paths = []any{q["projectCWD"]}
		} else {
			Require(ok && q["projectCWD"] == nil, "项目范围无效")
		}
		Require(src != "" && len(paths) > 0 && len(paths) <= len(rows), "项目范围无效")
		dirs := map[string]bool{}
		for _, v := range paths {
			path, _ := v.(string)
			_, duplicate := dirs[path]
			Require((filepath.IsAbs(path) || strings.HasPrefix(path, "native:") || strings.HasPrefix(path, "multi:")) && !duplicate, "目录范围无效")
			dirs[path] = false
		}
		count := 0
		for _, v := range catalog.Library(e).All("rows") {
			path := catalog.ScopeKey(v)
			if _, ok := dirs[path]; ok && v.S("src") == src && !v.B("native") && !v.B("archiveGroup") && !v.B("outside") && v.S("bucket") == "active" {
				Require(seen[v.S("uid")], "项目会话已变化，请重新确认")
				dirs[path] = true
				count++
			}
		}
		for _, found := range dirs {
			Require(found, "项目会话已变化，请重新确认")
		}
		Require(count == len(rows), "项目范围已变化，请刷新")
	}
	if action == "dismiss" {
		Require(q.B("localOnly"), "仅清空本地范围")
	}
	store.WithClaude(e, rows, action, func() { store.Batch(e, rows, action) })
	if action == "dismiss" {
		return M{"changed": len(rows)}
	}
	return M{"changed": len(rows)}.Merge(syncCopies(e, q, rows, false))
}
