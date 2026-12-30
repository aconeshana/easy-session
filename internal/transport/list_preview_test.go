package transport

import (
	"os"
	"strings"
	"testing"

	"github.com/aconeshana/easy-session/internal/adapters"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/klauspost/compress/zstd"
)

func TestListPreview(t *testing.T) {
	tests := []struct {
		src, raw string
		turns    int
		last     string
	}{
		{"Codex", `{"type":"response_item","payload":{"type":"message","role":"user","content":"mirrored"}}
{"type":"event_msg","payload":{"type":"user_message","message":"重复"}}
{"type":"event_msg","payload":{"type":"user_message","message":"重复"}}
{"type":"event_msg","payload":{"type":"agent_message","message":"ignore"}}
{"type":"compacted","payload":{"message":"summary","replacement_history":[{"role":"user","content":"ignore"}]}}
{"type":"response_item","metadata":{"retained_source":{"id":"b"}},"payload":{"role":"user","type":"message","content":"ignore"}}`, 2, "重复"},
		{"Codex", `{"type":"response_item","payload":{"type":"message","role":"developer","content":"ignore"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":"# AGENTS.md instructions for /demo"}}
{"type":"response_item","payload":{"type":"message","role":"user","id":"u","content":[{"type":"input_text","text":"<environment_context>ignore"},{"type":"input_text","text":"第一行"},{"type":"input_text","text":"next"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","id":"u","content":"duplicate"}}
{"type":"response_item","metadata":{"retained_source":{"id":"u"}},"payload":{"role":"user","type":"message","content":"ignore"}}`, 1, "第一行\nnext"},
		{"Claude", `{"type":"user","uuid":"a","message":{"content":"hello"}}
{"type":"user","uuid":"a","message":{"content":"replayed"}}
{"type":"user","isSidechain":true,"message":{"content":"ignore"}}
{"type":"user","isMeta":true,"message":{"content":"ignore"}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"ignore"}]}}
{"type":"user","message":{"content":"<command-name>/compact</command-name>"}}
{"type":"user","isCompactSummary":true,"message":{"content":"ignore"}}
{"type":"user","message":{"content":[{"type":"text","text":"继续"},{"type":"text","text":"token=synthetic"}]}}
{"type":"assistant","message":{"content":"ignore"}}`, 2, "继续\n[已隐藏]"},
		{"AG App", `{"type":"USER_INPUT","source":"USER_EXPLICIT","step_index":0,"content":"<USER_REQUEST>请核查\n结果</USER_REQUEST><ADDITIONAL_METADATA>ignore"}
{"type":"USER_INPUT","step_index":0,"content":"replay"}
{"type":"USER_INPUT","source":"SYSTEM","content":"ignore"}
{"type":"CHECKPOINT","content":"summary"}
{"type":"PLANNER_RESPONSE","content":"ignore"}`, 1, "请核查\n结果"},
		{"agy", `{"type":"USER_INPUT","content":"go"}
{"type":"USER_INPUT","content":"go"}
{"type":"TOOL_RESULT","content":"ignore"}`, 2, "go"},
		{"Claude", `{"type":"user","message":{"content":[{"type":"image"}]}}`, 1, ""},
		{"agy", "", 0, ""},
		{"AG App", `{"type":"USER_INPUT","content":"   "}`, 0, ""},
		{"Codex", `{"type":"event_msg","payload":{"type":"user_message","message":"partial"}}
{`, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			e := New(t.TempDir())
			path := e.Home + "/fixture.jsonl"
			Must(os.WriteFile(path, []byte(tt.raw), 0600))
			got := adapters.ListPreview(M{"src": tt.src, "path": path})
			if got.N("turns") != tt.turns || got.S("lastInput") != tt.last || tt.turns == 0 && got != nil {
				t.Fatalf("unexpected preview: %v", got)
			}
		})
	}
}

func TestCompressedListRefresh(t *testing.T) {
	e := New(t.TempDir())
	dir := e.Home + "/.codex/archived_sessions"
	Must(os.MkdirAll(dir, 0700))
	path := dir + "/" + ID() + ".jsonl.zst"
	encoder, err := zstd.NewWriter(nil)
	Must(err)
	defer encoder.Close()
	write := func(text string) {
		raw := `{"type":"session_meta","payload":{"cwd":"/demo"}}` + "\n" + JSON(M{"type": "event_msg", "payload": M{"type": "user_message", "message": text}})
		Must(os.WriteFile(path, encoder.EncodeAll([]byte(raw), nil), 0600))
	}
	library := func() M { return Handle(e, M{"op": "library"}).(M).All("rows")[0] }
	read := func(row M) M { return Handle(e, M{"op": "listPreview", "row": row}).(M) }
	long := strings.Repeat("完整输入\n", 10000)
	write(long)
	row := library()
	if !row.B("native") || row["lastInput"] != nil || read(row).S("lastInput") != long[:len(long)-1] {
		t.Fatal("archive preview")
	}
	write("updated")
	if read(row)["turns"] != nil || read(library()).S("lastInput") != "updated" {
		t.Fatal("stale preview")
	}
}

func BenchmarkListPreview(b *testing.B) {
	path := b.TempDir() + "/large.jsonl"
	data := strings.Repeat(`{"type":"response_item","payload":{"type":"function_call_output","output":"`+strings.Repeat("x", 128<<10)+"\"}}\n", 128) + `{"type":"event_msg","payload":{"type":"user_message","message":"done"}}`
	Must(os.WriteFile(path, []byte(data), 0600))
	row := M{"src": "Codex", "path": path}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if adapters.ListPreview(row).S("lastInput") != "done" {
			b.Fatal("missing final input")
		}
	}
}
