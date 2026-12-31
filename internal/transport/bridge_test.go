package transport

import (
	"bufio"
	"bytes"
	"fmt"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"github.com/klauspost/compress/zstd"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Child processes simulate Codex's wire boundary, not a model.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "app-server" && os.Getenv("ES_TEST_HOME") != "" {
		fakeServer()
		return
	}
	os.Exit(m.Run())
}
func fakeServer() {
	home := os.Getenv("ES_TEST_HOME")
	sid := os.Getenv("ES_TEST_ID")
	path := home + "/.codex/sessions/" + sid + ".jsonl"
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		x := Decode(scan.Text())
		method := x.S("method")
		p := x.Obj("params")
		out := M{}
		if p["model"] != nil || p["modelProvider"] != nil || p["reasoningEffort"] != nil {
			os.Exit(7)
		}
		switch method {
		case "initialize":
		case "initialized":
			continue
		case "thread/start":
			if p.S("sandbox") != "read-only" || p.S("approvalPolicy") != "never" {
				os.Exit(8)
			}
			out["thread"] = M{"id": sid, "path": path}
		case "thread/name/set":
			if !strings.HasPrefix(p.S("name"), "【from ") {
				os.Exit(10)
			}
		case "thread/inject_items":
			var data strings.Builder
			data.WriteString(JSON(M{"type": "session_meta", "payload": M{"id": sid, "cwd": home}}) + "\n")
			for _, v := range p.All("items") {
				data.WriteString(JSON(M{"type": "response_item", "payload": v}) + "\n")
			}
			Must(os.WriteFile(path, []byte(data.String()), 0600))
		case "thread/archive", "thread/unarchive":
			a, b := path, strings.Replace(path, "/sessions/", "/archived_sessions/", 1)
			if method == "thread/unarchive" {
				a, b = b, a
			}
			Must(os.Rename(a, b))
		default:
			os.Exit(9)
		}
		fmt.Println(JSON(M{"id": x["id"], "result": out}))
	}
}
func setup(t *testing.T) *Env {
	t.Helper()
	e := New(Real(t.TempDir()))
	e.App = ""
	e.Exe = ""
	for _, d := range []string{e.Bin, e.Home + "/.codex/sessions", e.Home + "/.codex/archived_sessions"} {
		Must(os.MkdirAll(d, 0700))
	}
	return e
}
func server(t *testing.T, e *Env) {
	exe, err := os.Executable()
	Must(err)
	Must(os.Symlink(exe, e.Bin+"/codex"))
	t.Setenv("ES_TEST_HOME", e.Home)
	t.Setenv("ES_TEST_ID", ID())
}
func run(t *testing.T, e *Env, q M, bad ...bool) M {
	t.Helper()
	var out bytes.Buffer
	Serve(e, strings.NewReader(JSON(q)), &out)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	for _, l := range lines[:len(lines)-1] {
		if Decode(l).S("progress") == "" {
			t.Fatal(l)
		}
	}
	v := Decode(lines[len(lines)-1])
	if v == nil || (v.S("error") != "") != (len(bad) > 0) {
		t.Fatal(q.S("op"), v.S("error"))
	}
	return v
}
func source(e *Env, src string) M {
	id := ID()
	p := e.Home + "/sample.jsonl"
	content := `{"type":"USER_INPUT","content":"<USER_REQUEST>SEA81</USER_REQUEST>HIDDEN"}
{"type":"PLANNER_RESPONSE","content":"ok","thinking":"HIDDEN","tool_calls":[{"id":"a","name":"read_file","args":{"path":"old.txt"}}]}
{"type":"TOOL_RESULT","status":"DONE","tool_call_id":"a","content":"COUNT=39"}`
	if src == "Codex" {
		content = `{"type":"response_item","payload":{"type":"message","role":"developer","content":"HIDDEN"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":"SEA81"}}
{"type":"response_item","payload":{"type":"function_call","name":"read_file","call_id":"a","arguments":"{\"path\":\"old.txt\"}"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"a","output":"COUNT=39"}}
{"type":"response_item","payload":{"type":"message","role":"assistant","content":"ok"}}`
	}
	if src == "Claude" {
		p = e.Home + "/.claude/projects/demo/" + id + ".jsonl"
		Must(os.MkdirAll(filepath.Dir(p), 0700))
		content = JSON(M{"type": "user", "cwd": e.Home, "message": M{"content": "SEA81"}}) + "\n" + `{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"HIDDEN"},{"type":"tool_use","name":"Read","id":"a","input":{"file_path":"old.txt"}},{"type":"text","text":"ok"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":"COUNT=39"}]}}`
	}
	Must(os.WriteFile(p, []byte(content+"\n{broken"), 0600))
	return M{"src": src, "id": id, "path": p, "cwd": e.Home}
}
func create(t *testing.T, e *Env, row M, target string) M {
	v := run(t, e, M{"op": "preview", "row": row})
	a := v.Obj("packet").All("events")
	if strings.Contains(JSON(v), "HIDDEN") || len(v.All("timeline")) != 1 || len(a) != 1 || !a[0].B("native") {
		t.Fatalf("bad preview %v", a)
	}
	return M{"op": "create", "row": row, "version": v["version"], "target": target, "events": []int{a[0].N("seq")}}
}
func TestDirections(t *testing.T) {
	for _, src := range []string{"Codex", "Claude", "AG App", "agy"} {
		for _, dst := range []string{"Codex", "Claude", "agy"} {
			if src == dst {
				continue
			}
			t.Run(src+"-"+dst, func(t *testing.T) {
				e := setup(t)
				if dst == "Codex" {
					server(t, e)
				}
				row := source(e, src)
				h := Digest(row.S("path"))
				q := create(t, e, row, dst)
				r := run(t, e, q)
				p := r.S("path")
				data, err := os.ReadFile(p)
				Must(err)
				if !bytes.Contains(data, []byte("SEA81")) || !bytes.Contains(data, []byte("COUNT=39")) || bytes.Contains(data, []byte("HIDDEN")) {
					t.Fatal("history")
				}
				if (dst != "agy") != (r.N("nativePairs") == 1) {
					t.Fatal(r)
				}
				if copy := run(t, e, q); !copy.B("reused") || copy.S("key") != r.S("key") {
					t.Fatal("duplicate")
				}
				if dst == "Codex" {
					for _, act := range []string{"nativeArchive", "nativeRestore"} {
						lib := run(t, e, M{"op": "library"})
						var imported M
						for _, v := range lib.All("rows") {
							if v.S("id") == r.S("id") {
								imported = v
							}
						}
						run(t, e, M{"op": "organize", "row": imported, "action": act, "confirm": imported.S("uid")})
					}
				}
				undo := M{"op": "undo", "key": r["key"]}
				if run(t, e, undo).S("state") != "已撤回" || Regular(p) || Digest(row.S("path")) != h {
					t.Fatal("source or undo")
				}
				run(t, e, undo, true)
			})
		}
	}
}
func TestAgyUnique(t *testing.T) {
	e := setup(t)
	row := source(e, "Claude")
	r := run(t, e, create(t, e, row, "agy"))
	b, err := os.ReadFile(r.S("path"))
	Must(err)
	base := e.Home + "/.gemini/antigravity-cli"
	Must(os.MkdirAll(base, 0700))
	db := store.DB(base+"/conversation_summaries.db", false)
	defer db.Close()
	_, err = db.Exec("create table conversation_summaries(conversation_id text,workspace_uris text,title text)")
	Must(err)
	link := M{"op": "link", "key": r["key"]}
	run(t, e, link, true)
	var id, path string
	for range 2 {
		id = ID()
		path = base + "/brain/" + id + "/.system_generated/logs/transcript_full.jsonl"
		Must(os.MkdirAll(filepath.Dir(path), 0700))
		Must(os.WriteFile(path, []byte(JSON(M{"type": "USER_INPUT", "content": string(b)})), 0600))
		_, err = db.Exec("insert into conversation_summaries values(?,?,?)", id, JSON([]string{"file://" + e.Home}), "test")
		Must(err)
	}
	run(t, e, link, true)
	_, err = db.Exec("delete from conversation_summaries where conversation_id<>?", id)
	Must(err)
	got := run(t, e, link)
	if got.S("agyID") != id || !strings.Contains(got.S("command"), "--conversation "+id) {
		t.Fatal(got)
	}
	run(t, e, M{"op": "undo", "key": r["key"]})
	if !Regular(path) {
		t.Fatal("removed external transcript")
	}
}
func TestManagement(t *testing.T) {
	e := setup(t)
	row := source(e, "Claude")
	h := Digest(row.S("path"))
	load := func() M { return run(t, e, M{"op": "library"}).All("rows")[0] }
	original := load()
	r := original
	for _, a := range []string{"restore", "archive", "delete", "nativeArchive", "trash"} {
		confirm := r.S("uid")
		if a == "trash" {
			confirm = "wrong"
		}
		run(t, e, M{"op": "organize", "row": r, "action": a, "confirm": confirm}, true)
	}
	for _, a := range []string{"star", "trash", "restore"} {
		r = run(t, e, M{"op": "organize", "row": r, "action": a, "confirm": r["uid"]})
		if JSON(load()) != JSON(r) {
			t.Fatal(a)
		}
	}
	run(t, e, M{"op": "organize", "row": original, "action": "star"}, true)
	if r.S("bucket") != "active" || r.N("star") != 1 || Digest(row.S("path")) != h {
		t.Fatal("mutation")
	}
	Must(os.WriteFile(e.Bin+"/claude", []byte("#!/bin/sh\nexit 0"), 0700))
	q := M{"op": "sourcePreview", "row": r}
	cmd := run(t, e, q).S("command")
	q["launch"] = true
	run(t, e, q, true)
	q["confirm"] = cmd
	script := run(t, e, q).S("script")
	if !Regular(script) {
		t.Fatal(script)
	}
}
func TestLaunch(t *testing.T) {
	e := setup(t)
	r := run(t, e, create(t, e, source(e, "Codex"), "Claude"))
	for _, s := range []string{"wrapper", "glmcc", "claude", "my 'trusted' launcher"} {
		body := "#!/bin/sh\n"
		if s == "wrapper" {
			body += "echo bypassPermissions"
		}
		Must(os.WriteFile(e.Bin+"/"+s, []byte(body), 0700))
	}
	for _, s := range []string{"wrapper", "glmcc"} {
		run(t, e, M{"op": "launchPreview", "key": r["key"], "launcher": e.Bin + "/" + s}, true)
	}
	for _, dst := range []string{"Claude", "Codex", "agy"} {
		r["target"] = dst
		store.Update(e, r)
		for _, tested := range []bool{true, false} {
			q := M{"op": "launchPreview", "key": r["key"], "tested": tested}
			if dst == "Claude" && tested {
				q["launcher"] = e.Bin + "/my 'trusted' launcher"
			}
			cmd := run(t, e, q).S("command")
			if strings.Contains(cmd, "--model") || strings.Contains(cmd, "skip-permissions") {
				t.Fatal(cmd)
			}
			if tested && dst == "Claude" && !strings.Contains(cmd, "--restricted --permission-mode manual --strict-mcp-config --disable-slash-commands --tools Read,Edit") {
				t.Fatal(cmd)
			}
			if tested && dst == "agy" && !strings.Contains(cmd, "--sandbox --mode accept-edits --disable-slash-commands") {
				t.Fatal(cmd)
			}
			q.Merge(M{"op": "terminal", "preview": "changed"})
			run(t, e, q, true)
			q["preview"] = cmd
			b, err := os.ReadFile(run(t, e, q).S("script"))
			Must(err)
			if !strings.HasSuffix(string(b), "exec "+strings.Split(cmd, " && ")[1]+"\n") {
				t.Fatal("preview mismatch")
			}
		}
	}
}
func TestSafety(t *testing.T) {
	for _, kind := range []string{"changed", "cancel", "owner", "recap", "uncertain", "version", "notebook", "source-off"} {
		t.Run(kind, func(t *testing.T) {
			e := setup(t)
			row := source(e, "Codex")
			q := create(t, e, row, "Claude")
			switch kind {
			case "changed":
				r := run(t, e, q)
				Must(os.WriteFile(r.S("path"), []byte("new work"), 0600))
				run(t, e, M{"op": "undo", "key": r["key"]}, true)
			case "cancel":
				q["job"] = ID()
				Must(os.MkdirAll(e.Root, 0700))
				Must(os.WriteFile(e.Root+"/cancel-"+q.S("job"), nil, 0600))
				run(t, e, q, true)
			case "owner":
				q["exclude"] = []int{0}
				run(t, e, q, true)
			case "recap":
				q["summary"] = M{"标题": "no"}
				run(t, e, q, true)
			case "uncertain":
				r := run(t, e, q)
				r.Merge(M{"state": "未完成，请核查", "submitted": true, "id": ""})
				store.Update(e, r)
				if !run(t, e, q).B("reused") {
					t.Fatal("retried submitted operation")
				}
			case "version":
				q["version"] = "stale"
				run(t, e, q, true)
			case "notebook":
				run(t, e, M{"op": "recap", "row": row, "version": q["version"], "payload": "mismatch"}, true)
			case "source-off":
				t.Setenv("PATH", "")
				q["target"] = "agy"
				r := run(t, e, q)
				if !Regular(r.S("path")) {
					t.Fatal(r)
				}
			}
		})
	}
}
func TestCompressed(t *testing.T) {
	e := setup(t)
	row := source(e, "Codex")
	q := M{"op": "preview", "row": row}
	before := run(t, e, q)
	z, err := zstd.NewWriter(nil)
	Must(err)
	defer z.Close()
	b, err := os.ReadFile(row.S("path"))
	Must(err)
	row["path"] = row.S("path") + ".zst"
	Must(os.WriteFile(row.S("path"), z.EncodeAll(b, nil), 0600))
	if JSON(before["items"]) != JSON(run(t, e, q)["items"]) {
		t.Fatal("compressed")
	}
}
func TestSignatureShapeOnly(t *testing.T) {
	type opaque struct{ index int }
	a, b := &opaque{1}, &opaque{2}
	accept := func(previous, current *opaque, calls, responses []int) bool {
		return previous == current && slices.Equal(calls, responses)
	}
	for _, v := range []*opaque{nil, b, a} {
		if accept(a, v, []int{1, 2}, []int{1, 2}) != (v == a) {
			t.Fatal("changed provider state")
		}
	}
	if accept(a, a, []int{1, 2}, []int{2, 1}) {
		t.Fatal("order")
	}
}

func TestProjectPreviewAndLaunch(t *testing.T) {
	e := setup(t)
	row := source(e, "Codex")
	v := run(t, e, M{"op": "preview", "row": row})
	roots := v.Obj("destinationRoots")
	if v.S("sourceIndex") != "" || roots.S("agy") != e.Root || roots.S("Codex") != e.Home+"/.codex/sessions" {
		t.Fatal("unexpected preview locations")
	}
	r := run(t, e, create(t, e, row, "Claude"))
	if filepath.Dir(r.S("path")) != roots.S("Claude") {
		t.Fatal("Claude preview mismatch", r.S("path"), roots)
	}
	r = run(t, e, create(t, e, row, "agy"))
	q := M{"op": "terminal", "key": r.S("key"), "preview": r.S("command"), "checkLaunch": true}
	run(t, e, q, true)
	Must(os.WriteFile(e.Bin+"/agy", []byte("#!/bin/sh\nexit 1\n"), 0700))
	if !Regular(run(t, e, q).S("script")) {
		t.Fatal("missing launch script")
	}
}

func TestAbsentProjectStopsImport(t *testing.T) {
	e := setup(t)
	row := source(e, "Codex")
	for _, cwd := range []string{"", "relative", e.Home + "/absent"} {
		row["cwd"] = cwd
		v := run(t, e, M{"op": "preview", "row": row})
		if v.B("projectAvailable") || v.Obj("destinationRoots").S("Claude") != "" {
			t.Fatal("invented project")
		}
		run(t, e, M{"op": "create", "row": row, "version": v["version"], "target": "Claude"}, true)
	}
	if Dir(e.Home + "/absent") {
		t.Fatal("invented directory")
	}
}
