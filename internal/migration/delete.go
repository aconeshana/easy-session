package migration

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"strings"
)

// A distinct, single-ID action, never a side effect of trash or dismiss.
func DeleteCodexArchive(e *Env, q M) (out M) {
	r := q.Obj("row")
	id := CheckID(r.S("id"))
	uid := "Codex/" + id
	Require(q.S("confirm") == "delete-archived/"+id && r.S("src") == "Codex" && r.S("uid") == uid && r.B("native") && r.B("codexVisible") && r["rev"] != nil, "请单独确认删除这条 Codex 归档")
	unlock := store.Lock(e.Root, "codex-sync")
	defer unlock()
	path := r.S("path")
	Require(Regular(path) && Within(path, e.Home+"/.codex/archived_sessions") && strings.HasSuffix(strings.TrimSuffix(filepath.Base(path), ".zst"), id+".jsonl"), "归档文件不匹配")
	var receipt M
	for _, item := range store.Logs(e) {
		if item.S("target") == "Codex" && item.S("id") == id && item.S("state") == "已回读" {
			Require(receipt == nil, "存在多个收据")
			release := store.Lock(e.Root, item.S("key"))
			defer release()
			receipt = store.Receipt(e, item.S("key"))
			Require(receipt.S("id") == id && !receipt.B("pendingSync"), "请先核对同步结果")
		}
	}
	c := desktop.Start(e.Exe, e.Home, nil)
	defer c.Close()
	Require(Real(visibleThreads(c, true)[id]) == Real(path) && visibleThreads(c, false)[id] == "", "已不在当前账号的归档列表")
	t := c.Call("thread/read", M{"threadId": id, "includeTurns": false}).Obj("thread")
	Require(t.S("id") == id && Real(t.S("path")) == Real(path) && t.Obj("status").S("type") != "active", "原生会话已变化或仍在运行")
	tag := store.Tags(e)[uid]
	Require(tag.N("rev") == r.N("rev") && r.S("previewVersion") != "" && recap.Version(r) == r.S("previewVersion"), "记录已变化，请刷新")
	e.Check()
	defer func() {
		if recover() != nil {
			out = M{"uncertain": true}
		}
	}()
	c.Call("thread/delete", M{"threadId": id})
	_, err := os.Lstat(path)
	Require(os.IsNotExist(err) && visibleThreads(c, true)[id] == "" && visibleThreads(c, false)[id] == "", "请核对原生状态")
	if receipt != nil {
		store.Update(e, receipt.Merge(M{"state": "已从 Codex 删除", "listed": false, "nativeArchived": false}))
	}
	return M{"deleted": true, "desktopChanged": t.S("originator") == "codex_work_desktop" || receipt.B("desktop")}
}
