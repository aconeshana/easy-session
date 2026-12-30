package checkpoint

import (
	"fmt"
	"github.com/aconeshana/easy-session/internal/adapters"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func parse(t *testing.T, src string, records ...M) Doc {
	t.Helper()
	var b strings.Builder
	for _, r := range records {
		fmt.Fprintln(&b, JSON(r))
	}
	file := filepath.Join(t.TempDir(), "fixture")
	Must(os.WriteFile(file, []byte(b.String()), 0600))
	return adapters.Parse(M{"path": file, "src": src, "id": "unit"})
}
func TestOpaqueHistory(t *testing.T) {
	records := []M{}
	add := func(b M) { records = append(records, M{"type": "response_item", "payload": b}) }
	for i := range 435 {
		if i == 0 || i == 120 || i == 345 || i == 428 {
			repl := []M{{"type": "compaction", "encrypted_content": "NEVER_COPY"}}
			for range 15 {
				repl = append(repl, M{"type": "message", "role": "user", "content": "DUPLICATE"})
			}
			records = append(records, M{"type": "compacted", "payload": M{"message": "", "replacement_history": repl}})
		}
		id := fmt.Sprint(i)
		add(M{"type": "message", "role": "user", "content": "measure"})
		add(M{"type": "function_call", "call_id": id, "name": "sample", "arguments": `{"offset":4,"thoughtSignature":"NEVER_COPY"}`})
		add(M{"type": "function_call_output", "call_id": id, "output": "COUNT=37"})
	}
	d := parse(t, "Codex", records...)
	w := Analyze(d, "agy")
	tail := 0
	for _, x := range w.Exchanges {
		if x.Start > w.Boundary {
			tail++
		}
	}
	if len(d.Boundaries) != 4 || tail != 7 || w.Closed != 435 || w.State != "OPAQUE_ONLY" || w.Mode != "REVIEW" || len(d.Events) != 435*3 {
		t.Fatal(w.Public())
	}
	for _, v := range d.Events {
		if strings.Contains(v.Local, "NEVER_COPY") || strings.Contains(v.Text, "NEVER_COPY") || v.Text == "DUPLICATE" {
			t.Fatal("non-portable data")
		}
	}
	small := parse(t, "Codex", records[:4]...)
	if x := ForMigration(small, "Codex"); x.Mode != "REVIEW" {
		t.Fatal("opaque history requires confirmation")
	}
	if x := Analyze(small, "Claude"); x.Mode != "FULL" || x.State != "OPAQUE_ONLY" {
		t.Fatal(x)
	}
}
func TestBoundaries(t *testing.T) {
	a := M{"type": "system", "subtype": "compact_boundary", "uuid": "mark", "sessionId": "unit"}
	b := M{"type": "user", "isCompactSummary": true, "parentUuid": "mark", "sessionId": "unit", "message": M{"content": "summary"}}
	c := M{"type": "user", "message": M{"content": "latest"}}
	d := parse(t, "Claude", a, b, c)
	if w := Analyze(d, "Codex"); w.Mode != "REUSE" || w.Start != 3 || w.Summary != "summary" {
		t.Fatal(w)
	}
	if w := Analyze(parse(t, "Claude", a, c, b), "agy"); w.State != "AMBIGUOUS" {
		t.Fatal(w)
	}
	if w := Analyze(parse(t, "Claude", a, b, M{"type": "user", "sessionId": "other"}), "agy"); w.State != "AMBIGUOUS" {
		t.Fatal(w)
	}
	if w := Analyze(parse(t, "Claude", a, b, nil), "agy"); w.State != "INCOMPLETE" {
		t.Fatal(w)
	}
	if w := Analyze(parse(t, "agy", M{"type": "CHECKPOINT", "content": "maybe"}), "Claude"); w.State != "AMBIGUOUS" {
		t.Fatal(w)
	}
	if w := Analyze(parse(t, "AG App", M{"type": "USER_INPUT", "content": "hi"}), "Claude"); w.State != "NONE" || w.Mode != "FULL" {
		t.Fatal(w)
	}
	d.Events = append(d.Events, Event{Kind: "assistant", Text: strings.Repeat("乙", 20000), Line: 4})
	if w := Analyze(d, "agy"); w.Mode != "REVIEW" {
		t.Fatal(w)
	}
	d.Events = []Event{{Kind: "call", Line: 1, Ref: "a"}, {Kind: "result", Line: 3, Ref: "a"}}
	if w := Analyze(d, "Claude"); w.State != "AMBIGUOUS" {
		t.Fatal(w)
	}
}
func TestStandalonePages(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	e := New(t.TempDir())
	dir := e.Root + "/case"
	Must(os.MkdirAll(dir, 0700))
	body := strings.Repeat("🧩\n\t\u0001<>&\\\"你好", 8000)
	d := Doc{Lines: 5, Events: []Event{{Kind: "user", Text: "goal", Line: 1}, {Kind: "call", Line: 2, Ref: "a", Name: "read", Text: "args"}, {Kind: "call", Line: 2, Ref: "b", Name: "read", Text: "args"}, {Kind: "result", Line: 3, Ref: "b", Text: body, Failed: true}, {Kind: "result", Line: 4, Ref: "a", Text: "ok"}, {Kind: "user", Line: 5, Text: body}}}
	w := Analyze(d, "agy")
	if w.Closed != 2 || w.Exchanges[0].ResultSeq != 4 || w.Exchanges[1].Status != "failed" {
		t.Fatal(w)
	}
	p := &Plan{Source: d, SourceHash: Hash(body), Items: []Item{{"user", body}}}
	Export(e, dir, M{"src": "Claude"}, p, w, "manual", "manual", nil)
	Must(filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && (info.Size() > PageLimit || info.Mode().Perm()&077 != 0 || store.Read(path) == nil) {
			t.Fatal(path)
		}
		return nil
	}))
	start := store.Read(dir + "/start.json")
	if len(JSON(start)) > BootstrapLimit || start.B("replay") || !start.B("indexed_only") {
		t.Fatal("unsafe bootstrap")
	}
	last := store.Read(dir + "/recent/index.json").All("turns")[1]
	for _, key := range []string{last.S("first"), path(3)} {
		ref := store.Read(dir + "/" + key).Obj("content")
		var got strings.Builder
		for n := 1; n <= ref.N("parts"); n++ {
			got.WriteString(store.Read(dir + "/" + fmt.Sprintf(ref.S("pattern"), n)).S("text"))
		}
		if got.String() != body || Hash(got.String()) != ref.S("sha256") {
			t.Fatal("lossy payload")
		}
	}
}
