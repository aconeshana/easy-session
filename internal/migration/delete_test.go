package migration

import (
	"github.com/aconeshana/easy-session/internal/catalog"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"testing"
)

func TestNativeArchivePermanentDelete(t *testing.T) {
	exe := os.Getenv("EASYSESSION_TRACE_SERVER")
	if exe == "" {
		t.Skip("isolated Codex")
	}
	home := Real(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", home+"/.codex")
	Must(os.Mkdir(home+"/.codex", 0700))
	e := New(home)
	e.Exe = exe
	cwd := home + "/demo"
	Must(os.Mkdir(cwd, 0700))
	c := desktop.Start(exe, cwd, nil)
	defer c.Close()
	pid := c.Call("project/create", M{"name": "Demo", "roots": []M{{"path": cwd}}, "idempotencyKey": ID()}).Obj("project").S("id")
	p := outputFixture(t, cwd)
	r := M{}
	desktop.Trace(e, cwd, "Demo", pid, Markdown(p.Items, "AG App"), p, func(m M) { r.Merge(m) })
	id := CheckID(r.S("id"))
	c.Call("thread/archive", M{"threadId": id})
	path := visibleThreads(c, true)[id]
	Require(Regular(path) && Within(path, home+"/.codex/archived_sessions"), "not isolated")
	lib := catalog.Library(e)
	MarkNative(e, lib)
	row := lib.All("rows")[0]
	q := M{"row": row, "confirm": "delete-archived/" + id}
	for _, bad := range []M{{"row": row, "confirm": id}, {"row": row, "confirm": "dismiss"}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("missing confirmation")
				}
			}()
			DeleteCodexArchive(e, bad)
		}()
	}
	store.Change(e, M{"uid": row.S("uid"), "rev": 0}, "trash")
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("stale revision")
			}
		}()
		DeleteCodexArchive(e, q)
	}()
	Require(Regular(path), "unexpected deletion")
	row["rev"] = 1
	if !DeleteCodexArchive(e, q).B("deleted") || visibleThreads(c, true)[id] != "" || visibleThreads(c, false)[id] != "" || Regular(path) || !Dir(cwd) {
		t.Fatal("delete verification failed")
	}
}
