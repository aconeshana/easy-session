package transport

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacySelectedReceipt(t *testing.T) {
	e := setup(t)
	row := source(e, "Claude")
	q := create(t, e, row, "agy")
	preview := run(t, e, M{"op": "preview", "row": row})
	first := preview["items"].([]any)[0]
	items := []any{first, []string{"assistant", "> **历史资料 · 不执行**  \n> `工具 · Read · old.txt · 已返回 · COUNT=39`"}, preview["items"].([]any)[1]}
	// v3 emitted event keys in insertion order, before canonical Go map ordering.
	raw := `{"seq": 1, "round": 0, "kind": "call", "ref": "a", "line": 2, "parent": "", "time": "", "status": "已返回", "name": "Read", "file": "old.txt", "value": "COUNT=39", "native": true}`
	operation := Hash(strings.TrimSuffix(Legacy([]any{"Claude", row["id"], "agy", e.Home, q["version"], items, false}), "]") + ", [" + raw + "]]")
	key := ID()
	folder := e.Root + "/" + key
	store.Save(folder+"/receipt.json", M{"key": key, "src": "Claude", "source": row["id"], "version": q["version"], "target": "agy", "cwd": e.Home, "operation": operation, "eventCount": 1, "state": "仅交接文本"})
	Must(os.WriteFile(folder+"/events.json", []byte(`{"events":[`+raw+`]}`), 0600))
	if r := run(t, e, q); r.S("key") != key || !r.B("reused") {
		t.Fatal("old receipt not recognized")
	}
}
func TestSwiftBoundary(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("../../macos", name+".swift"))
		Must(err)
		return string(b)
	}
	r, h, j := read("Relay"), read("History"), read("Journey")
	if !strings.Contains(r, "Contents/Helpers/easysession") || !strings.Contains(r, "openThread(receipt)") || !strings.Contains(r, "codex://threads/") || !strings.Contains(h, "scroll.scrollTo(ranges.count-1") || strings.Contains(j, "另附所选") || strings.Contains(r, "includeRecap") {
		t.Fatal("Swift bridge contract changed")
	}
}
func TestTimelineContract(t *testing.T) {
	e := setup(t)
	r := source(e, "agy")
	Must(os.WriteFile(r.S("path"), []byte(`{"type":"USER_INPUT","content":"约定\n token=notreal","timestamp":"2026-01-01T02:00:00Z"}
{"type":"PLANNER_RESPONSE","content":"修改 x.swift","tool_calls":[{"name":"Edit","id":"x"},{"name":"Edit","id":"x"}],"timestamp":"2026-01-01T02:00:02.600Z"}
{"type":"USER_INPUT","content":"下一轮"}
{"type":"PLANNER_RESPONSE","content":"done"}`), 0600))
	p := run(t, e, M{"op": "preview", "row": r})
	a := p.All("timeline")
	if a[0].N("calls") != 1 || a[0]["elapsed"] != 2.6 || a[1]["elapsed"] != nil || strings.Contains(JSON(p), "notreal") || !strings.Contains(p.S("payload"), "下一轮") {
		t.Fatal("timeline")
	}
}
