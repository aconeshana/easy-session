package migration

import (
	"github.com/aconeshana/easy-session/internal/catalog"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"testing"
)

type archivePage func(string, M) M

func (f archivePage) Call(m string, q M) M { return f(m, q) }
func TestInteractiveArchiveScope(t *testing.T) {
	c := archivePage(func(m string, q M) M {
		if m != "thread/list" || !q.B("archived") || !q.B("currentAccountOnly") || !q.B("useStateDbOnly") || q["sourceKinds"] != nil || q["modelProviders"] != nil {
			t.Fatal(q)
		}
		if q["cursor"] == nil {
			return M{"data": []M{{"id": "first", "path": "A"}}, "nextCursor": "n"}
		}
		return M{"data": []M{{"id": "last", "path": "B"}}}
	})
	v := visibleThreads(c, true)
	if len(v) != 2 || v["last"] != "B" {
		t.Fatal(v)
	}
}
func TestNativeArchiveUserFlow(t *testing.T) {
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
	pid := c.Call("project/create", M{"name": "Demo", "roots": []M{{"path": cwd}}, "idempotencyKey": ID()}).Obj("project").S("id")
	c.Close()
	for _, owned := range []bool{false, true} {
		p := outputFixture(t, cwd)
		r := M{"key": ID(), "state": "已回读", "target": "Codex", "cwd": cwd, "projectID": pid, "desktop": true, "workspaceRequested": true}
		desktop.Trace(e, cwd, "Demo", pid, Markdown(p.Items, "AG App"), p, func(m M) { r.Merge(m) })
		if owned {
			Must(os.MkdirAll(e.Root+"/"+r.S("key"), 0700))
			store.Update(e, r)
		}
		for _, restore := range []bool{false, true} {
			lib := catalog.Library(e)
			MarkNative(e, lib)
			var row M
			for _, v := range lib.All("rows") {
				if v.S("id") == r.S("id") {
					row = v
				}
			}
			if !row.B("codexVisible") || row.B("native") != restore || row.S("bucket") != "active" {
				t.Fatalf("state owned=%t restore=%t visible=%t archived=%t", owned, restore, row.B("codexVisible"), row.B("native"))
			}
			row["confirm"] = row.S("uid")
			action := "codexArchive"
			if restore {
				action = "codexRestore"
			}
			res := NativeOrganize(e, M{"rows": []M{row}, "action": action, "confirm": action, "count": 1})
			if res.N("changed") != 1 || len(store.Tags(e)) > 0 {
				t.Fatal(res)
			}
			t.Log("owned", owned, action, "no local archive")
		}
	}
}

func TestArchivePreservesHiddenAndUnavailable(t *testing.T) {
	rows := []M{}
	official := map[string]string{"missing": "/missing"}
	for _, bucket := range []string{"active", "trash", "dismissed"} {
		rows = append(rows, M{"id": bucket, "src": "Codex", "bucket": bucket, "native": true})
		official[bucket] = "/missing"
	}
	lib := M{"rows": rows}
	mergeArchive(lib, official)
	if len(lib.All("rows")) != 4 {
		t.Fatal("lost archived threads")
	}
	for _, r := range lib.All("rows") {
		if !r.B("codexVisible") || !r.B("indexOnly") {
			t.Fatal("missing file became actionable")
		}
	}
}
