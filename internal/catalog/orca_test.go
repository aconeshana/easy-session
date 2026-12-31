package catalog

import (
	"github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"testing"
)

func TestOrca(t *testing.T) {
	home := t.TempDir()
	env := &core.Env{Home: home}
	path := filepath.Join(home, "Library/Application Support/orca/agent-session-domain.db")
	if len(orcaHandles(home)) != 0 {
		t.Fatal("missing")
	}
	core.Must(os.MkdirAll(filepath.Dir(path), 0700))
	db := store.DB(path, false)
	_, err := db.Exec("CREATE TABLE agent_session_records(record_json TEXT)")
	core.Must(err)
	for _, s := range []string{"{", `{"provider":"other","providerHandleChain":[{"handle":{"nativeId":"wrong"}}]}`, `{"provider":"antigravity","providerHandleChain":["bad",{"handle":{"nativeId":1}},{"handle":{"nativeId":"yes"}},{"handle":{"nativeId":"yes"}},{"handle":{"nativeId":"another"}}]}`} {
		_, err = db.Exec("INSERT INTO agent_session_records VALUES(?)", s)
		core.Must(err)
	}
	core.Must(db.Close())
	if ids := orcaHandles(home); len(ids) != 2 || !ids["agy/yes"][""] || !ids["agy/another"][""] {
		t.Fatal(ids)
	}
	for _, dir := range []string{"antigravity", "antigravity-cli"} {
		base := home + "/.gemini/" + dir
		core.Must(os.MkdirAll(base, 0700))
		db := store.DB(base+"/conversation_summaries.db", false)
		_, err = db.Exec("create table conversation_summaries(conversation_id text,workspace_uris text,title text)")
		core.Must(err)
		for _, id := range []string{"yes", "wrong", "yes-extra"} {
			logs := base + "/brain/" + id + "/.system_generated/logs"
			core.Must(os.MkdirAll(logs, 0700))
			core.Must(os.WriteFile(logs+"/transcript.jsonl", nil, 0600))
			_, err = db.Exec("INSERT INTO conversation_summaries VALUES(?,?,?)", id, core.JSON([]string{"file://" + home + "/orca/workspaces/a/b"}), "ORCA")
			core.Must(err)
		}
		core.Must(db.Close())
	}
	rows := List(env)
	if len(rows) != 6 {
		t.Fatal(len(rows))
	}
	for _, r := range rows {
		if (r["orca"] == true) != (UID(r) == "agy/yes") {
			t.Fatal(UID(r))
		}
	}
	core.Must(os.WriteFile(path, []byte("broken"), 0600))
	if len(orcaHandles(home)) != 0 {
		t.Fatal("corrupt")
	}
}

func TestOrcaCrossHarness(t *testing.T) {
	home := core.Real(t.TempDir())
	root := filepath.Join(home, orcaRoot)
	cwd := home + "/workspace/demo"
	admin := home + "/source/.git/worktrees/demo"
	write := func(p, s string) {
		core.Must(os.MkdirAll(filepath.Dir(p), 0700))
		core.Must(os.WriteFile(p, []byte(s), 0600))
	}
	write(cwd+"/.git", "gitdir: "+admin+"\n")
	write(admin+"/gitdir", cwd+"/.git\n")
	write(admin+"/commondir", "../..\n")
	write(admin+"/HEAD", "ref: refs/heads/branch\n")
	write(home+"/source/.git/HEAD", "ref: refs/heads/main\n")
	if worktreeMain(cwd) != home+"/source" || worktreeMain(home+"/else/demo") != "" {
		t.Fatal("wrong git root")
	}
	key := core.ID() + "::" + cwd
	registry := root + "/orca-usage-worktree-history.json"
	write(registry, core.JSON(core.M{"schemaVersion": 1, "worktrees": []any{[]string{key, ""}, []string{"invalid::" + cwd, ""}, "bad"}}))
	id := core.ID()
	path := home + "/.codex/sessions/rollout-" + id + ".jsonl"
	write(path, "")
	record := func(provider, handleProvider, base, host string) string {
		return core.JSON(core.M{"provider": provider, "accountHome": core.M{"variable": "CODEX_HOME", "path": base}, "location": core.M{"executionHostId": host, "workspaceId": key}, "providerHandleChain": []core.M{{"handle": core.M{"provider": handleProvider, "threadId": id}}}})
	}
	db := store.DB(root+"/agent-session-domain.db", false)
	_, err := db.Exec("CREATE TABLE agent_session_records(record_json TEXT)")
	core.Must(err)
	insert := func(s string) { _, err := db.Exec("INSERT INTO agent_session_records VALUES(?)", s); core.Must(err) }
	for _, bad := range []string{record("claude", "codex", home+"/.codex", "local"), record("codex", "other", home+"/.codex", "local"), record("codex", "codex", home+"/other", "local"), record("codex", "codex", home+"/.codex", "remote")} {
		insert(bad)
	}
	if len(orcaHandles(home)) != 0 {
		t.Fatal("wrong provider, account or host")
	}
	insert(record("codex", "codex", home+"/.codex", "local"))
	core.Must(db.Close())
	rows := []core.M{
		{"src": "Codex", "path": path, "id": id, "cwd": cwd},
		{"src": "Claude", "id": id, "cwd": cwd},
		{"src": "AG App", "id": id, "cwd": cwd},
		{"src": "agy", "id": id, "cwd": cwd},
		{"src": "Codex", "id": id, "path": path, "cwd": home + "/else/demo"},
		{"src": "Claude", "cwd": cwd + "/child"},
		{"src": "Claude", "cwd": cwd + "-copy"},
		{"src": "Codex", "id": id, "path": admin + "/gitdir", "cwd": cwd},
	}
	markOrca(home, rows)
	for i, r := range rows {
		if r.B("orca") != (i == 0) || r.B("orcaWorkspace") != (i < 4 || i == 7) {
			t.Fatal("wrong evidence", i)
		}
	}
	write(admin+"/gitdir", home+"/else/demo/.git")
	if worktreeMain(cwd) != "" {
		t.Fatal("broken backlink")
	}
	write(registry, "{")
	if len(orcaWorktrees(home)) != 0 {
		t.Fatal("corrupt registry")
	}
}
