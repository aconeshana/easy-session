package migration

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTitle(t *testing.T) {
	title := strings.Repeat("长标题", 42) + " ☕"
	for src, name := range map[string]string{"AG App": "Antigravity App", "agy": "Antigravity CLI", "Codex": "Codex", "Claude": "Claude Code"} {
		t.Run(src, func(t *testing.T) {
			r := M{"src": src, "title": title, "shortTitle": "wrong", "id": "demo"}
			if got := Title(r, nil); got != "【from "+name+"】 "+title {
				t.Fatal(got)
			}
			r["title"] = "\t\n"
			if Title(r, M{"timeline": []M{{"input": "hello\nworld"}}}) != "【from "+name+"】 hello world" {
				t.Fail()
			}
			if !strings.HasSuffix(Title(r, nil), " demo") {
				t.Fail()
			}
			r["title"] = strings.Repeat("界", 999)
			if got := Title(r, nil); utf8.RuneCountInString(got) != 256 || !utf8.ValidString(got) {
				t.Fail()
			}
		})
	}
}
func TestProvenance(t *testing.T) {
	p := t.TempDir() + "/src"
	r := M{"path": p, "id": "demo", "src": "Codex", "title": "original"}
	for origin, name := range map[string]string{"codex_work_desktop": "Codex App", "codex_exec": "Codex CLI", "unknown": "Codex"} {
		Must(os.WriteFile(p, []byte(JSON(M{"type": "session_meta", "payload": M{"id": "demo", "originator": origin}})), 0600))
		if got := Title(r, nil); got != "【from "+name+"】 original" {
			t.Fatal(got)
		}
	}
	r["src"] = "Claude"
	Must(os.WriteFile(p, []byte(JSON(M{"type": "custom-title", "customTitle": "手动命名", "sessionId": "demo"})), 0600))
	if got := Title(r, nil); got != "【from Claude Code】 手动命名" {
		t.Fatal(got)
	}
}
