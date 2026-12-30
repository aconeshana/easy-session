package transport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
)

// Codex CLI and Desktop share a source adapter. Only create distinguishes
// the two destinations. Exercise rejection before any native client is needed.
func TestMigrationGuards(t *testing.T) {
	for _, src := range []string{"Claude", "AG App", "agy", "Codex"} {
		for _, dst := range []string{"Claude", "AG App", "agy", "Codex", "Codex Desktop"} {
			t.Run(src+"-to-"+dst, func(t *testing.T) {
				e := setup(t)
				row := source(e, src)
				before := Digest(row.S("path"))
				v := run(t, e, M{"op": "preview", "row": row})
				target := dst
				if dst == "Codex Desktop" {
					target = "Codex"
				}
				q := M{"row": row, "version": v["version"], "target": target, "sourceHash": before, "desktopImport": dst == "Codex Desktop"}
				same := src == target
				if !same {
					q["op"] = "window"
					w := run(t, e, q)
					if w.S("target") != target || w.N("pairs") != 1 {
						t.Fatal("unexpected window", w)
					}
					// Version still matches. The digest must independently guard both operations.
					q["sourceHash"] = Hash("different transcript")
				}
				want := "变化"
				if same {
					want = "选择"
				}
				for _, op := range []string{"window", "create"} {
					q["op"] = op
					msg := run(t, e, q, true).S("error")
					if !strings.Contains(msg, want) {
						t.Fatalf("%s rejected for the wrong reason: %s", op, msg)
					}
				}
				if len(store.Logs(e)) != 0 || Digest(row.S("path")) != before {
					t.Fatal("rejected operation changed source or created a receipt")
				}
				if dst == "Codex Desktop" && !same {
					// With a valid digest, no desktop executable must mean no CLI fallback.
					q.Merge(M{"op": "create", "sourceHash": before})
					if msg := run(t, e, q, true).S("error"); !strings.Contains(msg, "Codex 入口") {
						t.Fatal("missing Desktop client", msg)
					}
					logs := store.Logs(e)
					if len(logs) != 1 || !logs[0].B("desktop") || logs[0].S("id") != "" || logs[0].S("state") != "未写入会话" {
						t.Fatal("unexpected Desktop receipt", logs)
					}
				}
			})
		}
	}
}

// Reuse the same three call IDs in every turn and return them out of order.
// A short active window must not truncate or cross-link the archived results.
func TestLongHandoffExchanges(t *testing.T) {
	const turns = 145
	e := setup(t)
	var data strings.Builder
	emit := func(m M) { data.WriteString(JSON(m)); data.WriteByte('\n') }
	for i := range turns {
		emit(M{"type": "USER_INPUT", "content": fmt.Sprintf("question %d %s", i, strings.Repeat("detail ", 40))})
		var calls []M
		for _, id := range []string{"a", "b", "c"} {
			calls = append(calls, M{"id": id, "name": "read_file", "args": M{"path": id + ".txt"}})
		}
		emit(M{"type": "PLANNER_RESPONSE", "content": "checking", "tool_calls": calls})
		for _, id := range []string{"c", "a", "b"} {
			status := "DONE"
			if id == "b" {
				status = "FAILED"
			}
			emit(M{"type": "TOOL_RESULT", "tool_call_id": id, "status": status, "content": fmt.Sprintf("result %d %s", i, id)})
		}
	}
	path := filepath.Join(e.Home, "long.jsonl")
	Must(os.WriteFile(path, []byte(data.String()), 0600))
	row := M{"src": "agy", "id": ID(), "path": path, "cwd": e.Home}
	before := Digest(path)
	v := run(t, e, M{"op": "preview", "row": row})
	q := M{"op": "window", "row": row, "version": v["version"], "sourceHash": before, "target": "AG App"}
	w := run(t, e, q)
	if len(v.All("timeline")) != turns || w.S("mode") != "REVIEW" || w.N("pairs") != 3*turns || w.N("unpaired") != 0 {
		t.Fatal("unexpected window", w)
	}
	q.Merge(M{"op": "create", "draft": "Review the latest results."})
	r := run(t, e, q)
	dir := filepath.Dir(r.S("manifest"))
	manifest := store.Read(r.S("manifest"))
	history := manifest.Obj("history")
	active := manifest.Obj("active").N("count")
	if history.N("count") != 8*turns || active == 0 || active >= 2*turns || r.S("checkpointOrigin") != "manual" {
		t.Fatal("unexpected archive or active window", manifest)
	}
	for i := range turns {
		for j, id := range []string{"a", "b", "c"} {
			seq := 8*i + 2 + j
			call := store.Read(filepath.Join(dir, fmt.Sprintf(history.S("pattern"), seq)))
			x := call.Obj("exchange")
			result := store.Read(filepath.Join(dir, call.S("result_ref")))
			want := "returned"
			if id == "b" {
				want = "failed"
			}
			if call.S("kind") != "call" || x.S("call_id") != id || x.S("result_id") != id || x.S("status") != want ||
				result.S("kind") != "result" || result.S("content") != fmt.Sprintf("result %d %s", i, id) || result.Obj("exchange").N("call_seq") != seq ||
				!result.B("historical") || result["replay"] != false {
				t.Fatalf("turn %d call %s: wrong exchange or result: %v %v", i, id, x, result)
			}
		}
	}
	if Digest(path) != before {
		t.Fatal("handoff changed source")
	}
}
