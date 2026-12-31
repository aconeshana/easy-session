//go:build darwin

package transport

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"testing"
)

func TestClaudeVault(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	e := New(Real(t.TempDir()))
	dir := e.Home + "/.claude/projects/-demo/"
	write := func(p, s string) { Must(os.WriteFile(p, []byte(s), 0600)) }
	Must(os.MkdirAll(dir, 0700))
	a, b := ID(), ID()
	for _, id := range []string{a, b} {
		write(dir+id+".jsonl", JSON(M{"sessionId": id, "type": "user", "message": M{"content": "same"}}))
	}
	p := dir + a + ".jsonl"
	other := dir + b + ".jsonl"
	before, sibling := Digest(p), Digest(other)
	side := dir + a + "/subagents"
	hist := e.Home + "/.claude/file-history/" + a
	for _, d := range []string{side, hist} {
		Must(os.MkdirAll(d, 0700))
		write(d+"/item", "note")
	}
	row := func(id string) M {
		for _, r := range Handle(e, M{"op": "library"}).(M).All("rows") {
			if r.S("id") == id {
				return r.Merge(M{"moveClaude": true, "confirm": r.S("uid")})
			}
		}
		t.Fatal("missing")
		return nil
	}
	send := func(q M, fail bool) {
		t.Helper()
		res := Handle(e, q).(M)
		if (res.S("error") != "") != fail {
			t.Fatalf("unexpected failure=%v error=%s", fail, res.S("error"))
		}
	}
	single := func(r M, act string, fail bool) {
		t.Helper()
		send(M{"op": "organize", "action": act, "row": r, "confirm": r.S("uid")}, fail)
	}
	batch := func(act string, fail bool, rows ...M) {
		t.Helper()
		send(M{"op": "batchOrganize", "rows": rows, "action": act, "confirm": act, "localOnly": act == "dismiss", "count": len(rows)}, fail)
	}
	first := row(a)
	batch("trash", true, first, row(b).Merge(M{"rev": 7}))
	if !Regular(side+"/item") || Digest(p) != before || len(store.ClaudeRows(e)) != 0 {
		t.Fatal("rollback")
	}
	for _, bad := range []string{dir + "sessions-index.json", e.Home + "/.claude/sessions/" + a, dir + a + ".lock"} {
		Must(os.MkdirAll(e.Home+"/.claude/sessions", 0700))
		write(bad, "{}")
		single(first, "trash", true)
		Must(os.Remove(bad))
	}
	Must(os.Symlink(other, side+"/link"))
	single(first, "trash", true)
	Must(os.Remove(side + "/link"))
	single(first.Merge(M{"moveClaude": false}), "trash", false)
	if !Regular(p) {
		t.Fatal("legacy trash")
	}
	single(row(a), "syncClaude", false)
	r := row(a)
	if !r.B("claudeStored") || r.S("bucket") != "trash" || Regular(p) || Dir(side) || Dir(hist) {
		t.Fatal("move")
	}
	write(p, "conflict")
	single(r, "restore", true)
	Must(os.Remove(p))
	saved := r.S("path")
	raw, err := os.ReadFile(saved)
	Must(err)
	write(saved, "tampered")
	single(row(a), "restore", true)
	Must(os.WriteFile(saved, raw, 0600))
	single(row(a), "restore", false)
	if Digest(p) != before || !Regular(side+"/item") || !Regular(hist+"/item") {
		t.Fatal("restore")
	}
	batch("trash", false, row(a))
	batch("dismiss", true, row(a))
	batch("dismiss", false, row(a).Merge(M{"purge": "purge/" + a}))
	if len(store.ClaudeRows(e)) != 0 || Regular(p) || Digest(other) != sibling || !Dir(dir) {
		t.Fatal("purge scope")
	}
}
