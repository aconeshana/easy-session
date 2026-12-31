package migration

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"os"
	"strings"
	"testing"
)

func sampleTrace(t *testing.T, cwd string, replace ...string) *Plan {
	t.Helper()
	path := t.TempDir() + "/source.jsonl"
	b, err := os.ReadFile("testdata/trace.txt")
	Must(err)
	Must(os.WriteFile(path, []byte(strings.NewReplacer(replace...).Replace(string(b))), 0600))
	_, p := Preview(New(t.TempDir()), M{"src": "AG App", "path": path, "cwd": cwd, "id": ID()})
	return p
}
func TestTraceBatch(t *testing.T) {
	cwd := Real(t.TempDir())
	p := sampleTrace(t, cwd)
	Route(p, Decode(`{"events":[2,3,4]}`), "Codex Desktop")
	if len(p.Special[1]) != 3 || p.Special[1][0].S("value") != "COUNT=39" || p.Special[1][1].Obj("action").S("type") != "search" || p.Special[1][2].S("traceStatus") != "failed" {
		t.Fatal(p.Selected)
	}
	for _, s := range []string{"NO_REPLAY", "private-string", "grep sample"} {
		if strings.Contains(JSON(p.Selected), s) {
			t.Fatal(s)
		}
	}
	for _, a := range [][]string{{`"step_index":3`, `"step_index":5`}, {`"step_index":3`, `"tool_call_id":"other"`}} {
		p = sampleTrace(t, cwd, a...)
		Route(p, Decode(`{"events":[2]}`), "Codex Desktop")
		if len(p.Special) > 0 {
			t.Fatal(a)
		}
	}
}
func TestTraceServer(t *testing.T) {
	exe := os.Getenv("EASYSESSION_TRACE_SERVER")
	if exe == "" {
		t.Skip("opt-in isolated bundled app-server check")
	}
	home, cwd := Real(t.TempDir()), Real(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", home+"/.codex")
	Must(os.Mkdir(home+"/.codex", 0700))
	e := New(home)
	e.Exe = exe
	p := outputFixture(t, cwd)
	c := desktop.Start(exe, cwd, nil)
	pid := c.Call("project/create", M{"name": "Trace Sample", "roots": []M{{"path": cwd}}, "idempotencyKey": ID()}).Obj("project").S("id")
	c.Close()
	receipt := M{}
	desktop.Trace(e, cwd, "【from Antigravity App】 Sample", pid, Markdown(p.Items, "AG App"), p, func(x M) { receipt.Merge(x) })
	if !receipt.B("listed") || receipt.N("visibleTurns") != 1 {
		t.Fatal(receipt)
	}
	c = desktop.Start(exe, cwd, nil)
	defer c.Close()
	turns := c.Call("thread/turns/list", M{"threadId": receipt.S("id"), "itemsView": "full"}).All("data")
	if len(turns) != 1 || turns[0].N("durationMs") != 511000 || len(turns[0].All("items")) != 6 {
		t.Fatal(turns)
	}
	var indexed string
	adapters.Lookup("Codex").Discover(e, func(_, _, id, _, title string) {
		if id == receipt.S("id") {
			indexed = title
		}
	})
	if indexed != "【from Antigravity App】 Sample" {
		t.Fatal("indexed title", indexed)
	}
	seen := false
	for _, item := range turns[0].All("items") {
		if item.S("aggregatedOutput") == sampleOutput {
			seen = true
		}
	}
	if !seen {
		t.Fatal("missing native output")
	}
	Must(adapters.Lines(receipt.S("path"), func(_ int, line M) bool {
		if line.S("type") == "response_item" && strings.Contains(JSON(line), "sample output line") {
			t.Fatal("display text reached response stream")
		}
		return true
	}))
	if _, err := os.Stat(cwd + "/NO_REPLAY"); !os.IsNotExist(err) {
		t.Fatal("command replayed")
	}
	t.Log("listed, one turn, 511000 ms, 3 commands, verified on cold read")
	// Include two ls actions in the same 40-item selection as read/search/exec.
	batch := p.Special[1]
	p.Special[1] = nil
	for i := 0; i < 40; i++ {
		event := batch[i%3]
		if i == 8 || i == 11 {
			event = M{"action": M{"type": "list_files", "cmd": "ls (参数省略)"}, "name": "run_command", "traceStatus": "completed"}
		}
		p.Special[1] = append(p.Special[1], event)
	}
	receipt = M{}
	desktop.Trace(e, cwd, "【from Antigravity App】 Forty", pid, Markdown(p.Items, "AG App"), p, func(x M) { receipt.Merge(x) })
	forty := c.Call("thread/read", M{"threadId": receipt.S("id"), "includeTurns": true}).Obj("thread").All("turns")
	if len(forty) != 1 || len(forty[0].All("items")) != 43 {
		t.Fatal("missing actions")
	}
	t.Log("40 native actions read back, including two listFiles")
	p = sampleTrace(t, cwd, "Sample checked.", "Sample checked."+strings.Repeat("x ", 24000))
	w := checkpoint.Analyze(p.Source, "Codex")
	if w.Mode != "REVIEW" {
		t.Fatal(w)
	}
	Route(p, Decode(`{"events":[2,3,4]}`), "Codex Desktop")
	applyBoundary(p, checkpoint.Window{Boundary: 100, Summary: "summary"})
	receipt = M{}
	desktop.Trace(e, cwd, "Trace Review", pid, Markdown(p.Items, "AG App"), p, func(x M) { receipt.Merge(x) })
	if !receipt.B("listed") || receipt.N("visibleTurns") != 1 {
		t.Fatal(receipt)
	}
	row := M{"src": "Codex", "path": receipt.S("path")}
	if adapters.ListPreview(row).N("turns") != 1 {
		t.Fatal("list preview missing earlier turn")
	}
	doc := adapters.Parse(row)
	if len(doc.Boundaries) != 1 || doc.Boundaries[0].Summary != "summary" || !strings.Contains(doc.Events[0].Text, "ORCHID42") {
		t.Fatal("missing original or boundary")
	}
	t.Log("original turn retained with a trailing plaintext compact boundary")
}

// A large, reviewed source must not erase selected pre-window tools or
// restore earlier messages into the model's active response stream.
func TestCheckpointTrace(t *testing.T) {
	cwd := Real(t.TempDir())
	p := sampleTrace(t, cwd)
	Route(p, Decode(`{"events":[2,3,4]}`), "Codex Desktop")
	applyBoundary(p, checkpoint.Window{Boundary: 100, Summary: "summary"})
	stamps := p.Packet["traceTimes"].(map[int]M)
	if len(p.Special[1]) != 3 || stamps[len(p.Items)].Obj("compactBefore").S("summary") != "summary" || len(p.Items) != 3 {
		t.Fatal(p.Items)
	}
}

func TestDesktopReviewCandidates(t *testing.T) {
	p := sampleTrace(t, Real(t.TempDir()))
	var ids []int
	for _, a := range p.Packet.All("events") {
		if a.Obj("action") == nil || !a.B("eligible") {
			continue
		}
		if a.N("userIndex") != 0 || a.N("index") != 1 {
			t.Fatal("wrong owner")
		}
		ids = append(ids, a.N("seq"))
	}
	t.Logf("recognized %d, desktop candidates %d", len(p.Packet.All("events")), len(ids))
	if len(ids) != 3 {
		t.Fatal(ids)
	}
	Route(p, Decode(JSON(M{"events": ids})), "Codex Desktop")
	if len(p.Special[1]) != 3 {
		t.Fatal("mapping")
	}
}
