package transport

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"testing"
)

func TestLocalBatch(t *testing.T) {
	e := setup(t)
	file := source(e, "Claude")
	before := Digest(file.S("path"))
	makeRow := func(src string) M {
		uid := src + "/" + file.S("id")
		return M{"id": file["id"], "src": src, "uid": uid, "rev": 0, "confirm": uid}
	}
	a, b, c, d := makeRow("Claude"), makeRow("Codex"), makeRow("AG App"), makeRow("agy")
	batch := func(action string, rows ...M) M {
		return M{"op": "batchOrganize", "rows": rows, "action": action, "confirm": action, "count": len(rows)}
	}
	for _, q := range []M{batch("trash"), batch("nativeArchive", a), batch("delete", b), batch("archive", b, b), batch("trash", a).Merge(M{"confirm": "archive"}), batch("archive", a, b).Merge(M{"count": 1}), batch("trash", a, makeRow("agy").Merge(M{"confirm": ""}))} {
		run(t, e, q, true)
	}
	if len(store.Tags(e)) != 0 {
		t.Fatal("invalid request changed state")
	}
	store.Change(e, makeRow("Codex"), "star")
	run(t, e, batch("trash", a, b), true)
	if len(store.Tags(e)) != 1 {
		t.Fatal("partial write")
	}
	b["rev"] = 1
	run(t, e, batch("archive", a, b, c), true)
	// Build 30 tags must still be movable; no API creates them in Build 31.
	db := store.DB(e.Root+"/collection.sqlite3", false)
	for _, r := range []M{a, b, c} {
		_, err := db.Exec("insert or replace into items values(?,?,?,?)", r.S("uid"), "archive", store.Tags(e)[r.S("uid")].N("star"), r.N("rev")+1)
		Must(err)
		r["rev"] = r.N("rev") + 1
	}
	Must(db.Close())
	if store.Tags(e)[b.S("uid")].N("star") != 1 {
		t.Fatal("lost star")
	}
	run(t, e, batch("trash", a, b, c, d))
	for _, r := range []M{a, b, c, d} {
		tag := store.Tags(e)[r.S("uid")]
		if tag.S("bucket") != "trash" {
			t.Fatal("trash")
		}
		r["rev"] = tag["rev"]
		run(t, e, batch("trash", r), true)
		if run(t, e, M{"op": "organize", "row": r, "action": "restore"}).S("bucket") != "active" {
			t.Fatal("restore")
		}
	}
	if Digest(file.S("path")) != before {
		t.Fatal("source touched")
	}
}

func TestMultiProjectSnapshot(t *testing.T) {
	for _, action := range []string{"archive", "trash"} {
		t.Run(action, func(t *testing.T) {
			e := setup(t)
			a, b := e.Home+"/first/Widget", e.Home+"/second/Widget"
			var rows []M
			for _, dir := range []string{a, a, b, e.Home + "/third/Widget", ""} {
				row := source(e, "Claude")
				Must(os.WriteFile(row.S("path"), []byte(JSON(M{"type": "user", "cwd": dir, "message": M{"content": "sample"}})), 0600))
				uid := "Claude/" + row.S("id")
				rows = append(rows, row.Merge(M{"uid": uid, "confirm": uid, "rev": 0}))
			}
			id := ID()
			Must(os.WriteFile(e.Home+"/.codex/sessions/"+id+".jsonl", []byte(JSON(M{"type": "session_meta", "payload": M{"cwd": a, "id": id}})), 0600))
			q := func(paths []string, set ...M) M {
				return M{"op": "batchOrganize", "projectSrc": "Claude", "projectPaths": paths, "action": action, "confirm": action, "rows": set, "count": len(set)}
			}
			both := []string{a, b}
			for _, bad := range []M{q(both, rows[0], rows[2]), q(both, rows[0], rows[1], rows[3]), q([]string{a, a}, rows[:2]...), q([]string{a, ""}, rows[0], rows[1], rows[4]), q([]string{a, b, e.Home + "/absent"}, rows[:3]...), q(both, rows[:3]...).Merge(M{"projectCWD": a})} {
				run(t, e, bad, true)
			}
			if len(store.Tags(e)) != 0 {
				t.Fatal("scope changed")
			}
			req := q(both, rows[:3]...)
			if action == "archive" {
				run(t, e, req, true)
				if len(store.Tags(e)) != 0 {
					t.Fatal("local archive")
				}
				return
			}
			store.Change(e, M{}.Merge(rows[2]), "star")
			run(t, e, req, true)
			if len(store.Tags(e)) != 1 {
				t.Fatal("partial transaction")
			}
			rows[2]["rev"] = 1
			if run(t, e, req).N("changed") != 3 {
				t.Fatal("wrong count")
			}
			tags := store.Tags(e)
			if len(tags) != 3 || tags["Codex/"+id] != nil || Dir(a) || Dir(b) {
				t.Fatal("scope leak")
			}
			for _, row := range rows[:3] {
				if tags[row.S("uid")].S("bucket") != action || !Regular(row.S("path")) {
					t.Fatal("wrong state")
				}
			}
		})
	}
}

func TestDismissTrash(t *testing.T) {
	e := setup(t)
	row := source(e, "Claude")
	p := row.S("path")
	before := Digest(p)
	uid := "Claude/" + row.S("id")
	a := M{"uid": uid, "src": "Claude", "id": row.S("id"), "confirm": uid, "rev": 0}
	b := M{"src": "agy", "id": "synthetic", "uid": "agy/synthetic", "confirm": "agy/synthetic", "rev": 0}
	q := M{"op": "batchOrganize", "rows": []M{a, b}, "count": 2, "confirm": "dismiss", "action": "dismiss", "localOnly": true}
	run(t, e, q, true)
	a = store.Change(e, a, "trash")
	b = store.Change(e, b, "trash")
	b["rev"] = 0
	run(t, e, q, true)
	if store.Tags(e)[uid].S("bucket") != "trash" {
		t.Fatal("stale selection must rollback")
	}
	b["rev"] = 1
	q["localOnly"] = false
	run(t, e, q, true)
	q["localOnly"] = true
	if run(t, e, q).N("changed") != 2 {
		t.Fatal("clear")
	}
	run(t, e, q, true)
	if store.Tags(e)[uid].S("bucket") != "dismissed" || Digest(p) != before {
		t.Fatal("transcript changed or marker lost")
	}
}

func TestArchiveToTrashOnly(t *testing.T) {
	e := setup(t)
	original := source(e, "Codex")
	path := original.S("path")
	dir := e.Home + "/.codex/archived_sessions"
	Must(os.MkdirAll(dir, 0700))
	archived := dir + "/rollout-" + original.S("id") + ".jsonl"
	Must(os.Rename(path, archived))
	digest := Digest(archived)
	row := M{"id": original.S("id"), "src": "Codex", "rev": 0}
	uid := "Codex/" + row.S("id")
	row.Merge(M{"uid": uid, "confirm": uid})
	q := M{"op": "batchOrganize", "action": "trash", "rows": []M{row}, "count": 1, "confirm": "trash"}
	if run(t, e, q).N("changed") != 1 {
		t.Fatal("not moved")
	}
	row["rev"] = 1
	q.Merge(M{"action": "dismiss", "confirm": "dismiss", "localOnly": true})
	if run(t, e, q).N("changed") != 1 || Digest(archived) != digest {
		t.Fatal("source changed")
	}
	for _, r := range run(t, e, M{"op": "library"}).All("rows") {
		if r.S("uid") == uid && r.S("bucket") == "dismissed" && r.B("native") {
			return
		}
	}
	t.Fatal("rescan lost marker")
}
