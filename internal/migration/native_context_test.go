package migration

import (
	"fmt"
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestNativeContext(t *testing.T) {
	exe := os.Getenv("EASYSESSION_CONTEXT_SERVER")
	if exe == "" {
		t.Skip("opt-in isolated test")
	}
	for _, mode := range []string{"REUSE", "FULL", "REVIEW", "FINAL", "AG_FULL", "AG_REVIEW", "AG_FULL_435", "AG_REVIEW_435"} {
		t.Run(mode, func(t *testing.T) { probe(t, exe, mode) })
	}
}
func probe(t *testing.T, exe, mode string) {
	home, cwd := Real(t.TempDir()), Real(t.TempDir())
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", home+"/.codex")
	Must(os.Mkdir(home+"/.codex", 0700))
	requests := make(chan string, 10)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		t.Log("loopback", r.Method, r.URL.Path, len(b), r.Header.Get("Content-Encoding"))
		if !strings.HasSuffix(r.URL.Path, "/responses") {
			http.NotFound(w, r)
			return
		}
		requests <- string(b)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, obj := range []M{
			{"type": "response.created", "response": M{"id": "resp_mock", "status": "in_progress"}},
			{"type": "response.output_item.done", "output_index": 0, "item": M{"id": "msg_mock", "type": "message", "role": "assistant", "content": []M{{"type": "output_text", "text": "MOCK_REPLY"}}}},
			{"type": "response.completed", "response": M{"id": "resp_mock", "status": "completed", "output": []M{}, "usage": M{"input_tokens": 50, "output_tokens": 5, "total_tokens": 55}}},
		} {
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", obj.S("type"), JSON(obj))
		}
	}))
	defer s.Close()
	Must(os.WriteFile(home+"/.codex/config.toml", []byte(`model_provider = "fixture"
model = "local-fixture"
check_for_update_on_startup = false
[model_providers.fixture]
name = "Loopback"
base_url = "`+s.URL+`/v1"
wire_api = "responses"
requires_openai_auth = false
stream_max_retries = 0
request_max_retries = 0
`), 0600))
	c := desktop.Start(exe, cwd, nil)
	pid := c.Call("project/create", M{"name": "Synthetic", "roots": []M{{"path": cwd}}, "idempotencyKey": ID()}).Obj("project").S("id")
	c.Close()
	env := New(home)
	env.Exe = exe
	ag := strings.HasPrefix(mode, "AG_")
	variant := mode
	count := 53
	if strings.HasSuffix(mode, "_435") {
		count = 435
		mode = strings.TrimSuffix(mode, "_435")
	}
	mode = strings.TrimPrefix(mode, "AG_")
	idSource := ID()
	path := cwd + "/synthetic.jsonl"
	content := ""
	step := 0
	agLine := func(x M) { x["step_index"] = step; step++; content += JSON(x) + "\n" }
	add := func(role, text string) {
		if ag {
			typ := "PLANNER_RESPONSE"
			if role == "user" {
				typ = "USER_INPUT"
			}
			agLine(M{"type": typ, "content": text, "status": "DONE"})
			return
		}
		content += JSON(M{"type": role, "sessionId": idSource, "message": M{"role": role, "content": text}}) + "\n"
	}
	add("user", "EARLY_REQUEST")
	copies := 6800
	if mode == "REVIEW" {
		copies = 26000
	}
	add("assistant", "EARLY_ANSWER\n"+strings.Repeat("code 12 ", copies)+"END_OF_EARLY")
	add("user", "SECOND_REQUEST")
	add("assistant", "SECOND_ANSWER")
	if mode == "REUSE" || mode == "FINAL" {
		content += JSON(M{"type": "system", "subtype": "compact_boundary", "uuid": "boundary", "sessionId": idSource}) + "\n"
		content += JSON(M{"type": "user", "isCompactSummary": true, "sessionId": idSource, "parentUuid": "boundary", "message": M{"content": "CHECKPOINT_ONLY"}}) + "\n"
	}
	if ag {
		for i := 0; i < 9; i++ {
			add("user", fmt.Sprintf("EXTRA_TURN_%02d", i))
			add("assistant", fmt.Sprintf("EXTRA_REPLY_%02d", i))
		}
	}
	if mode != "FINAL" {
		add("user", "TAIL_REQUEST")
		if ag {
			for i := 0; i < count; i++ {
				agLine(M{"type": "PLANNER_RESPONSE", "status": "DONE", "tool_calls": []M{{"name": "run_command", "args": M{"CommandLine": "touch NO_REPLAY"}}}})
				agLine(M{"type": "GENERIC", "status": "DONE", "exit_code": 0, "content": fmt.Sprintf("DISPLAY_ONLY_%02d", i)})
			}
		}
		add("assistant", "TAIL_ANSWER")
	}
	Must(os.WriteFile(path, []byte(content), 0600))
	hash := Digest(path)
	row := M{"src": "Claude", "id": idSource, "path": path, "cwd": cwd}
	var selectedIDs []int
	outputs := traceOutputs{}
	if ag {
		row["src"] = "AG App"
		_, initial := Preview(env, row)
		for _, id := range defaultTraceEvents(initial, nil) {
			selectedIDs = append(selectedIDs, int(id.(float64)))
		}
		if len(selectedIDs) != count {
			t.Fatal(len(selectedIDs))
		}

		for _, seq := range selectedIDs {
			outputs[seq] = matchedResult{}
		}
	}
	_, p := preview(row, env, outputs)
	Route(p, Decode(JSON(M{"events": selectedIDs})), "Codex Desktop")
	w := conversionWindow(p.Source, "Codex")
	if mode == "REVIEW" {
		mode = "FULL"
	}
	if mode != w.Mode && !(mode == "FINAL" && w.Mode == "REUSE") {
		t.Fatal(w.Public())
	}
	if w.Mode == "REUSE" {
		applyBoundary(p, w)
	}
	items := p.Items
	if ag {
		outputs.attach(p, t.TempDir())
	}
	receipt := M{}
	update := func(x M) { receipt.Merge(x) }
	desktop.Trace(env, cwd, "Synthetic context", pid, items, p, update)
	id := receipt.S("id")
	if hash != Digest(path) {
		t.Fatal("changed source")
	}
	c = desktop.Start(exe, cwd, nil)
	defer c.Close()
	verify := desktop.Verify(c, id, cwd, pid, items)
	want := 3
	if ag {
		want = 12
		n := 0
		for _, turn := range c.Call("thread/read", M{"threadId": id, "includeTurns": true}).Obj("thread").All("turns") {
			for _, item := range turn.All("items") {
				if item.S("type") == "commandExecution" {
					if item.S("aggregatedOutput") != fmt.Sprintf("DISPLAY_ONLY_%02d", n) {
						t.Fatal("wrong output")
					}
					n++
				}
			}
		}
		if n != count {
			t.Fatal(n)
		}
		t.Log(variant, n, "selected / exact outputs on cold read")
	}
	if mode == "FINAL" {
		want = 2
	}
	if verify.N("visibleTurns") != want || !strings.Contains(items[1][1], "END_OF_EARLY") {
		t.Fatal("truncated visible history")
	}
	t.Log("visible turns", want, "first assistant bytes", len(items[1][1]))
	target := M{"src": "Codex", "id": id, "path": receipt.S("path")}
	if adapters.ListPreview(target).N("turns") != want {
		t.Fatal("wrong indexed count")
	}
	if mode != "FULL" && checkpoint.Analyze(adapters.Parse(target), "agy").State != "PORTABLE" {
		t.Fatal("missing boundary")
	}
	active := c.Call("thread/resume", M{"threadId": id})
	if active.S("modelProvider") != "fixture" {
		t.Fatal("wrong provider")
	}
	_ = c.Call("turn/start", M{"threadId": id, "input": []M{{"type": "text", "text": "FRESH_MESSAGE", "text_elements": []any{}}}})
	until := time.Now().Add(15 * time.Second)
	for {
		x := c.Next(until, func() {})
		if x.S("method") == "turn/completed" {
			if x.Obj("params").Obj("turn").S("status") != "completed" {
				t.Fatal("turn failed")
			}
			break
		}
	}
	after := c.Call("thread/read", M{"threadId": id, "includeTurns": true}).Obj("thread")
	turns := after.All("turns")
	if after.S("id") != id || len(turns) != want+1 || !strings.Contains(JSON(turns[want]), "FRESH_MESSAGE") || !strings.Contains(JSON(turns[want]), "MOCK_REPLY") {
		t.Fatalf("new turn not persisted in same thread, turns=%d", len(turns))
	}
	select {
	case body := <-requests:
		wire := JSON(Decode(body)["input"])
		if strings.Contains(body, "DISPLAY_ONLY_") || strings.Contains(body, "NO_REPLAY") {
			t.Fatal("display-only content reached request")
		}
		if len(wire) > 1<<20 {
			t.Fatalf("model projection too large: %d", len(wire))
		}
		if ag && strings.Count(wire, `"name":"run_command"`) != count-p.Counts.N("仅历史工具") {
			t.Fatal("missing safe pairs", strings.Count(wire, `"name":"run_command"`))
		}
		if _, err := os.Stat(cwd + "/NO_REPLAY"); !os.IsNotExist(err) {
			t.Fatal("unexpected filesystem effect")
		}
		if hash != Digest(path) {
			t.Fatal("source changed after resume")
		}
		for _, v := range []string{"EARLY_REQUEST", "EARLY_ANSWER", "END_OF_EARLY", "SECOND_REQUEST", "SECOND_ANSWER", "CHECKPOINT_ONLY", "TAIL_REQUEST", "TAIL_ANSWER", "FRESH_MESSAGE"} {
			want := 1
			if strings.Contains(v, "EARLY") || strings.Contains(v, "SECOND") {
				if mode != "FULL" {
					want = 0
				}
			}
			if mode == "FULL" && v == "CHECKPOINT_ONLY" || mode == "FINAL" && strings.HasPrefix(v, "TAIL_") {
				want = 0
			}
			if strings.Count(wire, v) != want {
				t.Errorf("wrong count %s expected %d got %d", v, want, strings.Count(wire, v))
			}
		}
		t.Log("model input bytes", len(wire), "tool pairs", strings.Count(wire, `"name":"run_command"`))
		t.Log("verified continuation on same ID: early markers", strings.Count(wire, "EARLY_REQUEST"), "summary", strings.Count(wire, "CHECKPOINT_ONLY"), "tail", strings.Count(wire, "TAIL_REQUEST"), "new request", strings.Count(wire, "FRESH_MESSAGE"))
	default:
		t.Fatal("missing loopback request")
	}
}

// A fresh, isolated CLI reader must be able to see both sides of the
// source compaction even when the desktop binary was the writer.
func TestStandalone(t *testing.T) {
	exe, cli := os.Getenv("EASYSESSION_CONTEXT_SERVER"), os.Getenv("ES_CLI")
	if exe == "" || cli == "" {
		t.Skip("two local Codex binaries required")
	}
	home := Real(t.TempDir())
	cwd := Real(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", home+"/.codex")
	e := New(home)
	e.Exe = exe
	Must(os.MkdirAll(home+"/.codex", 0700))
	Must(os.MkdirAll(e.Root, 0700))
	id := ID()
	row := M{"src": "Claude", "id": id, "title": "Two turns", "path": cwd + "/fixture.jsonl", "cwd": cwd}
	var lines []string
	for _, m := range []M{
		{"type": "user", "timestamp": "2026-01-03T12:01:01Z", "message": M{"content": "First question"}},
		{"type": "assistant", "message": M{"content": []M{{"type": "tool_use", "id": "r1", "name": "Read", "input": M{"file_path": "a.md"}}}}},
		{"type": "user", "message": M{"content": []M{{"type": "tool_result", "tool_use_id": "r1", "content": "COUNT=17"}}}},
		{"type": "assistant", "message": M{"content": "First answer"}},
		{"type": "system", "subtype": "compact_boundary", "uuid": "b"},
		{"type": "user", "parentUuid": "b", "isCompactSummary": true, "message": M{"content": "Portable summary"}},
		{"type": "user", "message": M{"content": "Final question"}},
		{"type": "assistant", "message": M{"content": "Final answer"}},
	} {
		m["sessionId"] = id
		lines = append(lines, JSON(m))
	}
	Must(os.WriteFile(row.S("path"), []byte(strings.Join(lines, "\n")), 0600))
	v, _ := Preview(e, row)
	q := M{"target": "Codex", "row": row, "version": v.S("version")}
	r := Create(e, q)
	if r.S("checkpointMode") != "REUSE" || r.N("nativePairs") != 1 || !Create(e, q).B("reused") {
		t.Fatal("metadata")
	}
	c := desktop.Start(cli, cwd, nil)
	defer c.Close()
	items := []Item{{"user", "First question"}, {"assistant", "First answer"}, {"user", "Final question"}, {"assistant", "Final answer"}}
	v = desktop.Verify(c, r.S("id"), cwd, "", items)
	if v.N("visibleTurns") != 2 {
		t.Fatal("cold reader")
	}
	th := c.Call("thread/read", M{"threadId": r.S("id"), "includeTurns": true}).Obj("thread")
	if th.S("name") != "【from Claude Code】 Two turns" || !strings.Contains(JSON(th.All("turns")), "COUNT=17") {
		t.Fatal("title/output")
	}
	t.Log("CLI cold reader verified exact title, two turns and result")
}
