package recap

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"strings"
	"testing"
)

func TestGrouping(t *testing.T) {
	groups := Timeline([]Event{
		{Kind: "user", Line: 1, Text: "A", Time: "2026-01-01T02:00:00Z"}, {Kind: "user", Line: 1, Text: "B"},
		{Kind: "assistant", Line: 2, Text: "修改 x.swift", Time: "2026-01-01T02:00:02.600Z"}, {Kind: "assistant", Line: 2, Text: "done"},
		{Kind: "call", Ref: "a"}, {Kind: "call", Ref: "a"}, {Kind: "result"},
		{Kind: "user", Line: 5, Text: "next"}, {Kind: "call", Ref: "a"}})
	a, b := groups[0], groups[1]
	if a.N("calls") != 1 || b.N("calls") != 1 || a.N("messages") != 1 || a.N("results") != 1 || a["elapsed"] != 2.6 || b["elapsed"] != nil || a.S("input") != "A\nB" || !strings.Contains(JSON(a["files"]), "x.swift") {
		t.Fatal(groups)
	}
}
func TestCache(t *testing.T) {
	e := New(t.TempDir())
	path := e.Home + "/src"
	Must(os.WriteFile(path, []byte("one"), 0600))
	row := M{"src": "Claude", "id": "demo", "path": path}
	q := M{"row": row, "settings": M{"engine": "Codex"}, "version": "1", "payload": "hello"}
	Run(e, q, q, Version(row), func(*Env, M, string) M { return M{"标题": "fake"} })
	if Cached(e, row).B("stale") || Cached(e, row).Obj("fields").S("标题") != "fake" {
		t.Fatal("cache")
	}
	Must(os.WriteFile(path, []byte("changed"), 0600))
	if !Cached(e, row).B("stale") {
		t.Fail()
	}
}
func TestMalformed(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fail()
		}
	}()
	DecodeFields(`{"title":1}`)
}
