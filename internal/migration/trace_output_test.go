package migration

import (
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"strings"
	"testing"
)

const sampleOutput = "sample output line 1\n第二行\n"

func outputFixture(t *testing.T, cwd string) *Plan {
	t.Helper()
	path := t.TempDir() + "/sample.jsonl"
	b, err := os.ReadFile("testdata/trace.txt")
	Must(err)
	text := strings.Replace(string(b), `"private-string"`, JSON(sampleOutput), 1)
	text = strings.Replace(text, "private-string", "password=NEVER_EXPORT", 1)
	Must(os.WriteFile(path, []byte(text), 0600))
	results := traceOutputs{2: {}, 3: {}, 4: {}}
	view, p := preview(M{"src": "AG App", "id": ID(), "path": path, "cwd": cwd}, New(t.TempDir()), results)
	Route(p, Decode(`{"events":[2,3,4]}`), "Codex Desktop")
	folder := t.TempDir()
	results.attach(p, folder)
	if strings.Contains(JSON(view)+JSON(p.Selected), "sample output line") || strings.Contains(JSON(p.Special), "NEVER_EXPORT") {
		t.Fatal("preview or credential leak")
	}
	if p.Special[1][1].S("displayOutput") != sampleOutput || !strings.Contains(p.Special[1][2].S("displayOutput"), "result-0000005.json") {
		t.Fatal("wrong output reference")
	}
	ref := store.Read(folder + "/result-0000005.json")
	if ref.N("source_line") != 5 || ref["content"] != nil || strings.Contains(JSON(ref), "NEVER_EXPORT") {
		t.Fatal("invalid protected reference")
	}
	return p
}
func TestOutputFixture(t *testing.T) { outputFixture(t, Real(t.TempDir())) }
func TestOutputBoundaries(t *testing.T) {
	for _, r := range []M{
		{"type": "OTHER", "content": "hello"},
		{"type": "GENERIC", "content": "ok", "hidden": true},
		{"type": "GENERIC", "content": "ok", "source": "SYSTEM"},
		{"type": "GENERIC", "content": "<think>private"},
		{"type": "TOOL_RESULT", "content": "api_key=XYZ"},
		{"type": "GENERIC", "content": "output\x00"},
		{"type": "GENERIC", "content": strings.Repeat("a ", localOutput)},
	} {
		out := captureResult(r, 1)
		if out.reason == "" || out.body != "" {
			t.Fatal("unsafe output")
		}
	}
	long := strings.Repeat("x", 80)
	filtered := captureResult(M{"type": "GENERIC", "content": "file: " + long + "\nremaining text"}, 12)
	if strings.Contains(filtered.body, long) || !strings.Contains(filtered.body, "remaining text") || !strings.Contains(filtered.body, "已遮盖") {
		t.Fatal("over-redaction")
	}
	result := strings.Repeat("sample line\n", 2000)
	outputs := traceOutputs{1: captureResult(M{"type": "GENERIC", "source": "MODEL", "content": result}, 42)}
	plan := &Plan{Special: map[int][]M{0: {{"seq": 1}}}}
	folder := t.TempDir()
	outputs.attach(plan, folder)
	path := folder + "/result-0000042.json"
	info, err := os.Stat(path)
	Must(err)
	if info.Mode().Perm() != 0600 || store.Read(path).S("content") != result || strings.Contains(plan.Special[0][0].S("displayOutput"), "sample line") {
		t.Fatal("sidecar")
	}
}

func TestNumberedArchiveAndSelection(t *testing.T) {
	path := t.TempDir() + "/batch.jsonl"
	b, err := os.ReadFile("testdata/trace.txt")
	Must(err)
	text := strings.Replace(string(b), "private-string", "safe answer", 1)
	text = strings.Replace(text, "private-string", "password=NEVER_EXPORT", 1)
	text = strings.Replace(text, "run_command", "edit_file", 1)
	text = strings.Replace(text, `"exit_code":0,`, "", 1)
	Must(os.WriteFile(path, []byte(text), 0600))
	outputs := traceOutputs{}
	_, p := preview(M{"src": "AG App", "id": ID(), "path": path, "cwd": Real(t.TempDir())}, New(t.TempDir()), outputs)
	if len(defaultTraceEvents(p, nil)) != 2 || len(defaultTraceEvents(p, map[int]bool{0: true})) > 0 {
		t.Fatal("defaults")
	}
	w := checkpoint.ForMigration(p.Source, "Codex")
	outputs.linkArchive(p.Source, p, &w)
	if w.Closed != 3 || w.Unpaired != 0 || p.Source.Events[w.Exchanges[1].ResultSeq].Local != "safe answer" || strings.Contains(p.Source.Events[w.Exchanges[2].ResultSeq].Local, "NEVER_EXPORT") {
		t.Fatal("local result mismatch")
	}
	Route(p, Decode(`{"events":[]}`), "Codex Desktop")
	if len(p.Special) > 0 {
		t.Fatal("explicit empty selection ignored")
	}
}

func TestDeepProjectRead(t *testing.T) {
	cwd := Real(t.TempDir())
	dir := strings.Repeat("sampledir/", 6)
	Must(os.MkdirAll(cwd+"/"+dir, 0700))
	for _, file := range []string{"Good.java", "secret.env", strings.Repeat("A", 50)} {
		Must(os.WriteFile(cwd+"/"+dir+file, []byte("fixture"), 0600))
		p := sampleTrace(t, cwd, "sample.txt", dir+file)
		if got := p.Packet.All("events")[0].Obj("action") != nil; got != (file == "Good.java") {
			t.Fatal(file)
		}
	}
}
