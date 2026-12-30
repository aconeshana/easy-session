package adapters

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisibleOnly(t *testing.T) {
	for src, raw := range map[string]string{
		"Codex": `{"type":"response_item","payload":{"type":"message","role":"user","content":"hello"}}
{"type":"response_item","payload":{"type":"reasoning","encrypted_content":"NO_RAW","content":"NO_PRIVATE","thoughtSignature":"NO_VENDOR","summary":[{"type":"summary_text","text":"public report"}]}}`,
		"Claude": `{"type":"user","message":{"content":"hello"}}
{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"NO_RAW"},{"type":"text","text":"public report"}]}}
{"type":"user","isSidechain":true,"message":{"content":"NO_PRIVATE"}}`,
		"agy": `{"type":"USER_INPUT","content":"hello"}
{"type":"PLANNER_RESPONSE","content":"public report","tool_calls":[{"name":"read_file","args":{"path":"old.txt"}}]}
{"type":"GENERIC","content":"COUNT=42"}`} {
		t.Run(src, func(t *testing.T) {
			p := t.TempDir() + "/src"
			Must(os.WriteFile(p, []byte(raw), 0600))
			d := Parse(M{"path": p, "src": src})
			s := JSON(d.Events)
			if strings.Contains(s, "NO_") || strings.Contains(s, "COUNT=42") || !strings.Contains(s, "public report") {
				t.Fatal(s)
			}
		})
	}
}
func TestAdditionalReadOnlyAdapter(t *testing.T) {
	old := Registry
	defer func() { Registry = old }()
	Registry = append(Registry, Adapter{ID: "Demo", Name: "Demo", Discover: func(e *Env, emit Emit) { emit("Demo", e.Home+"/source", "example", e.Home, "Demo") }, Parse: func(p *Parser, v M) { p.Add("user", v.S("question")) }})
	path := t.TempDir() + "/source"
	Must(os.WriteFile(path, []byte(`{"question":"example","private":"ignore"}`), 0600))
	var d Doc
	Lookup("Demo").Discover(New(filepath.Dir(path)), func(src, path, id, cwd, title string) { d = Parse(M{"src": src, "path": path}) })
	if len(d.Events) != 1 || d.Events[0].Text != "example" || Lookup("Demo").Resume != "" {
		t.Fatal(d)
	}
}
