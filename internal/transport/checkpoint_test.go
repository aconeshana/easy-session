package transport

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"strings"
	"testing"
)

func TestReviewProtocol(t *testing.T) {
	e := setup(t)
	row := source(e, "Claude")
	path := row.S("path")
	msg := func(s string) string { return JSON(M{"type": "user", "message": M{"content": s}}) + "\n" }
	Must(os.WriteFile(path, []byte(msg("omit-this")+msg(strings.Repeat("Alpha ", 6000))+msg("latest")), 0600))
	before := Digest(path)
	v := run(t, e, M{"op": "preview", "row": row})
	q := M{"op": "window", "version": v["version"], "sourceHash": before, "row": row, "target": "agy", "exclude": []int{0}}
	plan := run(t, e, q)
	if !plan.B("requiresReview") || strings.Contains(plan.S("evidence"), "omit-this") {
		t.Fatal("wrong evidence")
	}
	q["op"] = "create"
	run(t, e, q, true)
	q.Merge(M{"op": "checkpointRecap", "evidence": plan["evidence"]})
	run(t, e, q, true)
	q.Merge(M{"confirm": true, "evidence": "tampered"})
	run(t, e, q, true)
	// The only executable is a mock of the selected target. No source binary exists.
	mock := `#!/bin/sh
set -eu
test "$1" = acp
read -r a
echo '{"id":1,"result":{"protocolVersion":1}}'
read -r b
echo '{"id":2,"result":{"sessionId":"summary-only"}}'
read -r c
echo '{"method":"session/update","params":{"sessionId":"summary-only","update":{"sessionUpdate":"agent_message_chunk","content":{"text":"{\"标题\":\"A\",\"目标\":\"B\",\"进展\":\"C\",\"决策\":\"D\",\"改动\":\"E\",\"待办\":\"F\",\"下一步\":\"G\"}"}}}}'
echo '{"id":3,"result":{"stopReason":"end_turn"}}'
`
	Must(os.WriteFile(e.Bin+"/agy", []byte(mock), 0700))
	q["evidence"] = plan["evidence"]
	draft := run(t, e, q).S("draft")
	q.Merge(M{"op": "create", "draft": draft})
	r := run(t, e, q)
	if r.S("checkpointOrigin") != "target" || r.S("sourceHash") != before || r.N("historyCount") != 2 || Digest(path) != before {
		t.Fatal("wrong receipt")
	}
	if again := run(t, e, q); !again.B("reused") {
		t.Fatal("duplicate")
	}
	dir := store.Folder(e, r.S("key"))
	cp := store.Read(dir + "/checkpoint.json")
	if cp.Obj("coverage")["excerpt_lines"] == nil || !strings.Contains(JSON(cp["decisions"]), "D") {
		t.Fatal("wrong coverage")
	}
	if !strings.Contains(JSON(store.Read(r.S("path"))), "latest") {
		t.Fatal("latest missing")
	}
	q["draft"] = "manual"
	if run(t, e, q).S("checkpointOrigin") != "manual" {
		t.Fatal("manual provenance")
	}
	q["sourceHash"] = "stale"
	run(t, e, q, true)
	q.Merge(M{"sourceHash": before, "op": "checkpointRecap"})
	Must(os.WriteFile(e.Bin+"/agy", []byte(strings.Replace(mock, "agent_message_chunk", "tool_call", 1)), 0700))
	run(t, e, q, true)
}
func TestReuseWindow(t *testing.T) {
	e := setup(t)
	row := source(e, "Codex")
	file := row.S("path")
	data := `{"type":"response_item","payload":{"type":"message","role":"user","content":"early"}}
{"type":"compacted","payload":{"message":"carry only once"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":"last"}}
{"type":"response_item","payload":{"type":"function_call","call_id":"a","name":"read_file","arguments":"{\"path\":\"sample.txt\"}"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"a","output":"COUNT=53"}}`
	Must(os.WriteFile(file, []byte(data), 0600))
	v := run(t, e, M{"op": "preview", "row": row})
	q := M{"op": "create", "row": row, "target": "Claude", "version": v["version"], "events": []int{3}}
	r := run(t, e, q)
	b, err := os.ReadFile(r.S("path"))
	Must(err)
	if r.N("nativePairs") != 1 || r.S("checkpointMode") != "REUSE" || strings.Contains(string(b), "early") || strings.Count(string(b), "carry only once") != 1 || !strings.Contains(string(b), "last") {
		t.Fatal("tail not closed")
	}
	q.Merge(M{"target": "agy", "op": "window", "exclude": []int{0}, "sourceHash": Digest(file)})
	if run(t, e, q).S("mode") != "FULL" {
		t.Fatal("summary used after exclusion")
	}
	q["op"] = "create"
	r = run(t, e, q)
	b, err = os.ReadFile(r.S("path"))
	Must(err)
	if strings.Contains(string(b), "carry only once") || strings.Contains(string(b), "early") {
		t.Fatal("excluded content")
	}
}

func TestOptionalSummaryRouting(t *testing.T) {
	e := setup(t)
	row := source(e, "Codex")
	v := run(t, e, M{"op": "preview", "row": row})
	q := M{"op": "window", "summaryOptions": true, "target": "agy", "row": row, "version": v["version"], "sourceHash": v["sourceHash"]}
	empty := run(t, e, q)
	if empty.B("requiresReview") || empty.Obj("engines").B("Claude") || empty.S("evidence") == "" {
		t.Fatal("unexpected options")
	}
	exe := e.Bin + "/claude"
	Must(os.WriteFile(exe, []byte("#!/bin/sh\ncat >/dev/null\necho '"+JSON(M{"标题": "MOCK", "目标": "TEST", "进展": "C", "决策": "D", "改动": "E", "待办": "F", "下一步": "G"})+"'\n"), 0700))
	if !run(t, e, q).Obj("engines").B("Claude") {
		t.Fatal("missing mock")
	}
	q.Merge(M{"op": "checkpointRecap", "evidence": empty["evidence"], "summaryEngine": "Claude", "confirm": true})
	run(t, e, q, true)
	q["confirmedEngine"] = "Codex"
	run(t, e, q, true)
	q["confirmedEngine"] = "Claude"
	draft := run(t, e, q).S("draft")
	q.Merge(M{"op": "create", "includeSummary": true, "draft": draft})
	r := run(t, e, q)
	if r.S("checkpointOrigin") != "Claude" || r.S("checkpointMode") != "FULL" || !strings.Contains(JSON(store.Read(r.S("path"))), "MOCK") {
		t.Fatal("optional summary lost")
	}
	q["target"] = "Claude"
	q["draft"] = "NOTE_OVERRIDE"
	r = run(t, e, q)
	body, err := os.ReadFile(r.S("path"))
	Must(err)
	if !strings.Contains(string(body), "NOTE_OVERRIDE") || !strings.Contains(string(body), "SEA81") {
		t.Fatal("supplement must retain original")
	}
}
