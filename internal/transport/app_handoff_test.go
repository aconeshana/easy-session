package transport

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAppHandoff(t *testing.T) {
	for _, src := range []string{"Codex", "Claude", "agy"} {
		t.Run(src, func(t *testing.T) {
			e := setup(t)
			row := source(e, src)
			before := Digest(row.S("path"))
			q := create(t, e, row, "AG App")
			r := run(t, e, q)
			if r.B("nativeVerified") || r.S("id") != "" || r.S("command") != "" || r.B("desktop") || r.S("handoff") != "app" || Digest(row.S("path")) != before {
				t.Fatal(r)
			}
			if !run(t, e, q).B("reused") {
				t.Fatal("duplicate")
			}
			op := M{"op": "appHandoff", "key": r["key"]}
			b := run(t, e, op).S("bootstrap")
			if len(b) > 4096 || Decode(b).S("handoff_id") != r.S("key") || !strings.Contains(b, "SEA81") || strings.Contains(b, "HIDDEN") {
				t.Fatal("bad bootstrap")
			}
			run(t, e, M{"op": "terminal", "key": r["key"]}, true)
			run(t, e, M{"op": "verifyApp", "key": r["key"]}, true)
			Must(os.WriteFile(r.S("path"), []byte("changed"), 0600))
			run(t, e, op, true)
		})
	}
}

func TestVerifyAppExactMatch(t *testing.T) {
	e := setup(t)
	r := run(t, e, create(t, e, source(e, "Claude"), "AG App"))
	b := run(t, e, M{"op": "appHandoff", "key": r["key"]}).S("bootstrap")
	op := M{"op": "verifyApp", "key": r["key"]}
	root := e.Home + "/.gemini/antigravity"
	Must(os.MkdirAll(root, 0700))
	db := store.DB(root+"/conversation_summaries.db", false)
	defer db.Close()
	_, err := db.Exec("CREATE TABLE conversation_summaries(conversation_id TEXT,workspace_uris TEXT,app_data_dir TEXT,source TEXT)")
	Must(err)
	add := func(dir, app, body string, done bool) string {
		id := ID()
		_, err := db.Exec("INSERT INTO conversation_summaries VALUES(?,?,?,?)", id, JSON([]string{(&url.URL{Scheme: "file", Path: dir}).String()}), app, "")
		Must(err)
		logs := root + "/brain/" + id + "/.system_generated/logs"
		Must(os.MkdirAll(logs, 0700))
		text := JSON(M{"type": "USER_INPUT", "source": "USER_EXPLICIT", "status": "DONE", "created_at": time.Now().UTC().Format(time.RFC3339Nano), "content": "<USER_REQUEST>\n" + body + "\n</USER_REQUEST><ADDITIONAL_METADATA>ignored"}) + "\n"
		if done {
			text += JSON(M{"type": "PLANNER_RESPONSE", "status": "DONE", "content": "ready"})
		}
		Must(os.WriteFile(logs+"/transcript_full.jsonl", []byte(text), 0600))
		return id
	}
	add(t.TempDir(), "antigravity", b, true)
	add(e.Home, "antigravity-cli", b, true)
	add(e.Home, "antigravity", b+"more", true)
	add(e.Home, "antigravity", b, false)
	run(t, e, op, true)
	good := add(e.Home, "antigravity", b, true)
	duplicate := add(e.Home, "antigravity", b, true)
	run(t, e, op, true)
	if store.Receipt(e, r.S("key")).S("id") != "" {
		t.Fatal("ambiguous link persisted")
	}
	_, err = db.Exec("DELETE FROM conversation_summaries WHERE conversation_id=?", duplicate)
	Must(err)
	verified := run(t, e, op)
	if !verified.B("nativeVerified") || verified.S("id") != good || verified.S("command") != "" {
		t.Fatal(verified)
	}
	run(t, e, M{"op": "appHandoff", "key": r["key"]}, true)
}
