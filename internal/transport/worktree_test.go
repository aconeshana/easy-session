package transport

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/aconeshana/easy-session/internal/catalog"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
)

func TestGitWorkspaceCatalog(t *testing.T) {
	home := Real(t.TempDir())
	e := New(home)
	git := func(args ...string) {
		c := exec.Command("git", args...)
		c.Dir = home
		c.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	main, tree := home+"/sample", home+"/links/same"
	git("init", main)
	git("-C", main, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "demo")
	git("-C", main, "worktree", "add", "--detach", tree)
	sub := tree + "/src"
	mkdir := func(p string) { Must(os.MkdirAll(p, 0700)) }
	mkdir(sub)
	write := func(p, s string) { mkdir(filepath.Dir(p)); Must(os.WriteFile(p, []byte(s), 0600)) }
	// Preserve the initial migration cwd after a verified Claude worktree switch.
	claude := ID()
	log := func(path string) string {
		return JSON(M{"sessionId": claude, "cwd": path, "type": "user", "message": M{"content": "demo"}}) + "\n"
	}
	write(home+"/.claude/projects/main/"+claude+".jsonl", log(main)+log(sub))
	other := ID()
	write(home+"/.claude/projects/other/"+other+".jsonl", JSON(M{"sessionId": other, "cwd": home + "/other/same", "type": "user", "message": M{"content": "demo"}}))
	mkdir(home + "/other/same")
	mkdir(home + "/.codex")
	db := store.DB(home+"/.codex/state_5.sqlite", false)
	_, err := db.Exec("create table threads(id,cwd,title,project_id);create table projects(id);create table project_roots(project_id,path)")
	Must(err)
	project := ID()
	desktop, cli := ID(), ID()
	for id, origin := range map[string]string{desktop: "codex_work_desktop", cli: "codex_cli_rs"} {
		write(home+"/.codex/sessions/rollout-"+id+".jsonl", JSON(M{"type": "session_meta", "payload": M{"id": id, "cwd": sub, "originator": origin}}))
	}
	_, err = db.Exec("insert into projects values(?);insert into project_roots values(?,?);insert into threads values(?,?,?,?)", project, project, main, desktop, sub, "Demo", project)
	Must(err)
	Must(db.Close())
	type sample struct{ src, one, two, multi, foreign string }
	samples := []sample{}
	for src, dir := range map[string]string{"AG App": "antigravity", "agy": "antigravity-cli"} {
		root := home + "/.gemini/" + dir
		mkdir(root)
		db := store.DB(root+"/conversation_summaries.db", false)
		_, err := db.Exec("create table conversation_summaries(conversation_id,workspace_uris,project_id,title,app_data_dir)")
		Must(err)
		add := func(p, d string, roots ...string) string {
			id := ID()
			write(root+"/brain/"+id+"/.system_generated/logs/transcript.jsonl", JSON(M{"type": "USER_INPUT", "content": "synthetic marker"}))
			_, err := db.Exec("insert into conversation_summaries values(?,?,?,?,?)", id, JSON(roots), p, "demo", d)
			Must(err)
			return id
		}
		samples = append(samples, sample{src, add(project, dir, sub, "file://"+sub), add(ID(), dir, sub), add(project, dir, tree, main, main), add(project, "other", tree)})
		Must(db.Close())
	}
	rows := map[string]M{}
	for _, r := range catalog.Library(e).All("rows") {
		rows[r.S("id")] = r
	}
	for _, id := range []string{cli, desktop, claude} {
		r := rows[id]
		if r.S("worktreeMain") != main {
			t.Fatal("missing common root", r.S("src"))
		}
	}
	if rows[desktop].S("matchedRoot") != main || rows[cli].S("cwd") != sub || rows[claude].S("cwd") != main || catalog.ScopeKey(rows[claude]) != tree || rows[other].S("worktreeMain") != "" {
		t.Fatal("origin or cwd changed")
	}
	for _, s := range samples {
		a, b, m := rows[s.one], rows[s.two], rows[s.multi]
		if a.S("worktreeMain") != main || b.S("worktreeMain") != main || catalog.ScopeKey(a) == catalog.ScopeKey(b) || a.S("cwd") != sub || rows[s.foreign].S("cwd") != "" || m.S("cwd") != "" || m.S("scopeKey") == "" {
			t.Fatal("native boundary", s.src)
		}
		q := M{"op": "projectSearch", "src": s.src, "scopeKey": catalog.ScopeKey(m), "cwd": "", "query": "marker", "rows": []M{m, a}}
		if hits := Handle(e, q).(M).Obj("hits"); len(hits) != 1 || hits.S(m.S("uid")) == "" {
			t.Fatal("multi-root search", s.src)
		}
		a["confirm"] = a["uid"]
		batch := M{"op": "batchOrganize", "projectSrc": s.src, "projectPaths": []string{catalog.ScopeKey(a)}, "action": "trash", "confirm": "trash", "count": 1, "rows": []M{a}}
		run(t, e, batch)
		tags := store.Tags(e)
		if tags[a.S("uid")].S("bucket") != "trash" || tags[b.S("uid")].S("bucket") == "trash" || !Dir(tree) {
			t.Fatal("cross-project action")
		}
	}
	git("-C", main, "worktree", "remove", tree)
	for _, r := range catalog.List(e) {
		if r.S("worktreeMain") != "" {
			t.Fatal("stale git association")
		}
	}
}
