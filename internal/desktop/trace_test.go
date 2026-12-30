package desktop

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"strings"
	"testing"
)

func TestTraceShape(t *testing.T) {
	id := ID()
	tools := map[int][]M{0: {{"action": M{"type": "read", "cmd": "read_file sample.txt"}, "traceStatus": "completed", "name": "read_file", "started": "2026-02-01T12:00:01Z", "completed": "2026-02-01T12:00:02.123Z"}}}
	data, _ := renderTrace(id, "/tmp", []Item{{"user", "First"}, {"assistant", "Done"}, {"user", "Next"}}, tools, nil)
	var call, turn string
	var pairs, commands, rounds int
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		p := Decode(line).Obj("payload")
		switch p.S("type") {
		case "task_started":
			turn = p.S("turn_id")
			rounds++
		case "task_complete":
			if p.S("turn_id") != turn || p["duration_ms"] != nil || p["completed_at"] != nil {
				t.Fatal(p)
			}
		case "function_call":
			call = p.S("call_id")
		case "function_call_output":
			if call == "" || p.S("call_id") != call {
				t.Fatal(p)
			}
			pairs++
		case "item_completed":
			item := p.Obj("item")
			if p.S("turn_id") != turn || p.S("thread_id") != id {
				t.Fatal(p)
			}
			if item.S("type") == "CommandExecution" {
				if item.S("id") != call || item.Obj("duration").N("nanos") != 123000000 {
					t.Fatal(item)
				}
				commands++
			}
		}
	}
	if pairs != 1 || commands != 1 || rounds != 2 {
		t.Fatal(pairs, commands, rounds)
	}
}
func TestNeverChangeNonemptyRollout(t *testing.T) {
	home := Real(t.TempDir())
	id := ID()
	root := home + "/.codex/sessions"
	Must(os.MkdirAll(root, 0700))
	path := root + "/rollout-" + id + ".jsonl"
	content := JSON(M{"type": "session_meta", "ordinal": 0, "payload": M{"id": id, "history_mode": "paginated"}}) + "\n{}\n"
	Must(os.WriteFile(path, []byte(content), 0600))
	defer func() {
		if recover() == nil {
			t.Fatal("accepted nonempty thread")
		}
		b, err := os.ReadFile(path)
		Must(err)
		if string(b) != content {
			t.Fatal("modified existing data")
		}
	}()
	appendTrace(home, path, id, []byte("no"))
}

func TestTraceFortyActions(t *testing.T) {
	var tools []M
	for i := 0; i < 40; i++ {
		typ := []string{"search", "read", "unknown"}[i%3]
		if i == 8 || i == 11 {
			typ = "list_files"
		}
		status := "completed"
		if i == 4 {
			status = "failed"
		}
		tools = append(tools, M{"action": M{"type": typ, "cmd": "sample"}, "traceStatus": status, "name": "sample"})
	}
	_, want := renderTrace(ID(), "/tmp", []Item{{"user", "test"}}, map[int][]M{0: tools}, nil)
	items := []M{}
	for _, cmd := range want[1:] {
		action := cmd.All("parsed_cmd")[0].S("type")
		if action == "list_files" {
			action = "listFiles"
		}
		items = append(items, M{"type": "commandExecution", "id": cmd.S("id"), "status": cmd.S("status"), "commandActions": []M{{"type": action}}, "aggregatedOutput": cmd.S("aggregated_output")})
	}
	turn := M{"id": want[0].S("turn_id"), "items": items}
	checkTrace([]M{turn}, want)
	for name, change := range map[string]func(M){
		"wrong action":   func(m M) { m.All("items")[8].All("commandActions")[0]["type"] = "search" },
		"new variant":    func(m M) { m.All("items")[2].All("commandActions")[0]["type"] = "futureCommand" },
		"wrong status":   func(m M) { m.All("items")[4]["status"] = "completed" },
		"unfinished":     func(m M) { m.All("items")[0]["status"] = "inProgress" },
		"missing":        func(m M) { m["items"] = m.All("items")[:39] },
		"extra":          func(m M) { m["items"] = append(m.All("items"), M{"type": "unexpected"}) },
		"wrong duration": func(m M) { m["durationMs"] = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			copy := Decode(JSON(turn))
			change(copy)
			defer func() {
				if _, ok := recover().(Fault); !ok {
					t.Fatal("expected trace mismatch")
				}
			}()
			checkTrace([]M{copy}, want)
		})
	}
	if sameAction("futureCommand", "futureCommand") || sameAction("unknown", "listFiles") {
		t.Fatal("unknown variant accepted")
	}
}
