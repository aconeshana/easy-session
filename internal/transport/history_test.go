package transport

import (
	"os"
	"strings"
	"testing"

	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/klauspost/compress/zstd"
)

func TestHistoryStreams(t *testing.T) {
	skill := "<skill>\n<name>demo</name>\n<path>/example/SKILL.md</path>\ninstructions\n</skill>"
	user := func(text string) string {
		return JSON(M{"type": "response_item", "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": text}}}})
	}
	event := func(text string) string {
		return JSON(M{"type": "event_msg", "payload": M{"type": "item_completed", "item": M{"type": "UserMessage", "content": []M{{"type": "text", "text": text}}}}})
	}
	tests := []struct {
		src   string
		lines []string
		want  string
	}{
		{"Codex", []string{user("first"), user(skill), user("<skill> ordinary pasted text </skill>"), user("first")}, "first|<skill> ordinary pasted text </skill>|first"},
		{"Codex", []string{user("first"), event("first"), user(skill), user("injected"), event(skill), `{"type":"compacted","payload":{"replacement_history":[{"role":"user","content":"first"}]}}`}, "first|" + skill},
		{"Codex", []string{`{"type":"event_msg","payload":{"type":"user_message","message":"typed"}}`, event("typed"), user("typed")}, "typed"},
		{"Claude", []string{`{"type":"user","message":{"content":"typed"}}`, `{"type":"user","isCompactSummary":true,"message":{"content":"ignored"}}`, `{"type":"user","message":{"content":[{"type":"tool_result","content":"ignored"}]}}`}, "typed"},
		{"AG App", []string{`{"type":"USER_INPUT","content":"<USER_REQUEST>typed</USER_REQUEST>"}`, `{"type":"CHECKPOINT","content":"ignored"}`}, "typed"},
		{"agy", []string{`{"type":"USER_INPUT","content":"typed"}`, `{"type":"USER_INPUT","source":"SYSTEM","content":"ignored"}`}, "typed"},
	}
	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			e := New(t.TempDir())
			row := M{"src": tc.src, "path": e.Home + "/test.jsonl"}
			Must(os.WriteFile(row.S("path"), []byte(strings.Join(tc.lines, "\n")), 0600))
			v := Handle(e, M{"op": "history", "row": row}).(M)
			var got []string
			for _, turn := range v.All("timeline") {
				got = append(got, turn.S("input"))
			}
			if strings.Join(got, "|") != tc.want {
				t.Fatal(got)
			}
		})
	}
}

func TestHistoryLazyRound(t *testing.T) {
	e := New(t.TempDir())
	path := e.Home + "/session.jsonl.zst"
	row := M{"src": "Codex", "path": path, "cwd": e.Home}
	var raw strings.Builder
	for i := range 90 {
		input := "again"
		if i == 89 {
			input = strings.Repeat("核对文字", 500)
		}
		raw.WriteString(JSON(M{"type": "response_item", "payload": M{"type": "message", "role": "user", "content": input}}) + "\n")
		raw.WriteString(`{"type":"response_item","payload":{"type":"function_call","call_id":"a","name":"read","arguments":"demo.go"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"a","output":"hidden"}}
{"type":"response_item","payload":{"type":"message","role":"assistant","content":"reply"}}
`)
	}
	encoder, err := zstd.NewWriter(nil)
	Must(err)
	defer encoder.Close()
	Must(os.WriteFile(path, encoder.EncodeAll([]byte(raw.String()), nil), 0600))
	index := Handle(e, M{"op": "history", "row": row}).(M)
	turns := index.All("timeline")
	if len(turns) != 90 || strings.Contains(JSON(index), "reply") || strings.Contains(JSON(index), "hidden") {
		t.Fatal("unexpected index")
	}
	var q M
	for _, i := range []int{89, 0, 56, 1, 89} {
		turn := turns[i]
		q = M{"op": "history", "row": row, "historyVersion": index.S("historyVersion"), "start": turn.N("line"), "end": turn.N("end")}
		detail := Handle(e, q).(M)
		if turn.N("messages") != 1 || turn.N("calls") != 1 || detail.N("results") != 1 || JSON(detail["output"]) != `["reply"]` || strings.Contains(JSON(detail), "hidden") {
			t.Fatal(detail)
		}
		if i == 89 && (detail.S("input") != strings.Repeat("核对文字", 500) || !strings.HasSuffix(turn.S("input"), "…")) {
			t.Fatal("long input")
		}
	}
	full := Handle(e, M{"op": "preview", "row": row}).(M)
	if len(full.All("timeline")) != 90 || full.S("sourceHash") == "" || full["items"] == nil {
		t.Fatal("missing migration plan")
	}
	Must(os.WriteFile(path, encoder.EncodeAll([]byte("{}\n"), nil), 0600))
	if Handle(e, q).(M)["error"] == nil {
		t.Fatal("stale round")
	}
}
