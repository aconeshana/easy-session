package migration

import (
	"github.com/aconeshana/easy-session/internal/catalog"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"testing"
)

func TestNativeArchiveLifecycle(t *testing.T) {
	exe := os.Getenv("EASYSESSION_TRACE_SERVER")
	if exe == "" {
		t.Skip("opt-in isolated Codex app-server")
	}
	home := Real(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", home+"/.codex")
	Must(os.Mkdir(home+"/.codex", 0700))
	e := New(home)
	e.Exe = exe
	project := func(cwd string) string {
		Must(os.MkdirAll(cwd, 0700))
		Must(os.WriteFile(cwd+"/keep", []byte("untouched"), 0600))
		c := desktop.Start(exe, cwd, nil)
		defer c.Close()
		return c.Call("project/create", M{"name": "demo", "roots": []M{{"path": cwd}}, "idempotencyKey": ID()}).Obj("project").S("id")
	}
	cwd, other := home+"/A/demo", home+"/B/demo"
	pid, otherID := project(cwd), project(other)
	add := func() string {
		p := outputFixture(t, cwd)
		r := M{"id": "", "target": "Codex", "state": "已回读", "key": ID(), "desktop": true, "projectID": pid, "cwd": cwd, "workspaceRequested": true}
		desktop.Trace(e, cwd, "Demo", pid, Markdown(p.Items, "AG App"), p, func(change M) { r.Merge(change) })
		Must(os.MkdirAll(e.Root+"/"+r.S("key"), 0700))
		store.Update(e, r)
		return r.S("id")
	}
	a, b := add(), add()
	row := func(id string) M {
		for _, v := range catalog.Library(e).All("rows") {
			if v.S("id") == id {
				return v.Merge(M{"syncCodex": true})
			}
		}
		t.Fatal("missing")
		return nil
	}
	act := func(id, action string, remove bool) M {
		r := row(id)
		var res M
		if action == "trash" && id == a {
			r["confirm"] = r["uid"]
			res = BatchOrganize(e, M{"rows": []M{r}, "action": action, "confirm": action, "count": 1, "removeEmpty": remove})
		} else {
			res = Organize(e, M{"row": r, "action": action, "confirm": r["uid"], "removeEmpty": remove})
		}
		out := res.All("syncResults")[0]
		t.Log(action, remove, out.B("ok"), out.S("project"), out.S("reason"))
		if !out.B("ok") {
			t.Fatal(action)
		}
		return out
	}
	check := func(n int) {
		c := desktop.Start(exe, cwd, nil)
		defer c.Close()
		ids := desktop.Candidates(c, other)
		if len(desktop.Candidates(c, cwd)) != n || len(ids) != 1 || ids[0] != otherID {
			t.Fatal("wrong projects", n)
		}
		for _, d := range []string{cwd, other} {
			s, err := os.ReadFile(d + "/keep")
			Must(err)
			if string(s) != "untouched" {
				t.Fatal("marker")
			}
		}
	}
	if !act(a, "trash", true).B("desktopChanged") {
		t.Fatal("missing change")
	}
	check(1)
	if !act(b, "trash", false).B("desktopChanged") {
		t.Fatal("missing change")
	}
	check(1)
	if s := CheckArchive(e, b); !s.B("archived") || s.S("project") != "present" {
		t.Fatal(s)
	}
	act(b, "repairArchive", true)
	check(0)
	act(b, "repairArchive", true)
	check(0)
	if s := CheckArchive(e, b); !s.B("archived") || s.S("project") != "absent" {
		t.Fatal(s)
	}
	act(a, "restore", true)
	check(1)
	act(b, "restore", true)
	if s := CheckArchive(e, b); s.B("archived") || s.S("project") != "present" {
		t.Fatal(s)
	}
	check(1)
	c := desktop.Start(exe, cwd, nil)
	defer c.Close()
	restored := desktop.Candidates(c, cwd)[0]
	for _, id := range []string{a, b} {
		if !desktop.Listed(c, id, restored) || row(id).S("bucket") != "active" || row(id).B("native") {
			t.Fatal("missing restore")
		}
		if len(c.Call("thread/read", M{"threadId": id, "includeTurns": true}).Obj("thread").All("turns")) != 1 {
			t.Fatal("missing history")
		}
	}
}

func TestArchiveUnavailableServer(t *testing.T) {
	home := Real(t.TempDir())
	e := New(home)
	e.Exe = home + "/missing"
	id, key := ID(), ID()
	dir := home + "/.codex/sessions"
	Must(os.MkdirAll(dir, 0700))
	Must(os.MkdirAll(e.Root+"/"+key, 0700))
	path := dir + "/rollout-" + id + ".jsonl"
	head := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"" + id + "\",\"cwd\":\"" + home + "\"}}\n"
	Must(os.WriteFile(path, []byte(head), 0600))
	store.Update(e, M{"target": "Codex", "state": "已回读", "key": key, "id": id, "desktop": true, "cwd": home})
	row := func() M { return catalog.Library(e).All("rows")[0].Merge(M{"syncCodex": true}) }
	before := row().N("rev")
	for _, a := range []string{"trash", "repairArchive"} {
		r := row()
		res := Organize(e, M{"row": r, "action": a, "confirm": r["uid"], "removeEmpty": true}).All("syncResults")[0]
		next := row()
		b, err := os.ReadFile(path)
		Must(err)
		if res.B("ok") || res.B("nativeVerified") || next.N("rev") != before+1 || next.S("bucket") != "trash" || !next.B("pendingSync") || next.B("native") || string(b) != head {
			t.Fatal(a, res)
		}
	}
}

func TestLocalAGVisibilityDoesNotSuggestDesktopRefresh(t *testing.T) {
	home := Real(t.TempDir())
	e := New(home)
	Must(os.MkdirAll(e.Root, 0700))
	id := ID()
	uid := "AG App/" + id
	path := home + "/synthetic.jsonl"
	Must(os.WriteFile(path, []byte("{\"type\":\"USER_INPUT\"}\n"), 0600))
	before := Digest(path)
	row := M{"src": "AG App", "id": id, "uid": uid, "rev": 0, "path": path}
	for _, action := range []string{"trash", "restore"} {
		result := Organize(e, M{"action": action, "confirm": uid, "row": row})
		tag := store.Tags(e)[uid]
		if len(result.All("syncResults")) != 0 || (tag.S("bucket") == "trash") != (action == "trash") || Digest(path) != before {
			t.Fatal(action)
		}
		row["rev"] = tag.N("rev")
	}
}
