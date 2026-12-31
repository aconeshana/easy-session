package transport

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/recap"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestLocalSearch(t *testing.T) {
	e := New(t.TempDir())
	const cwd = "/Demo/A/widget"
	row := func(src, body string) M {
		id := ID()
		path := e.Home + "/" + id
		Must(os.WriteFile(path, []byte(body), 0600))
		r := M{"src": src, "id": id, "uid": src + "/" + id, "path": path, "bucket": "active", "cwd": cwd}
		r["previewVersion"] = recap.Version(r)
		return r
	}
	query := func(src, word string, rows ...M) M {
		return Handle(e, M{"op": "projectSearch", "query": word, "src": src, "cwd": cwd, "rows": rows}).(M)
	}
	for src, s := range map[string]string{
		"Claude": `{"type":"user","message":{"content":"early"}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"forbidden"}]}}
{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"forbidden"},{"type":"text","text":"决定 Cache\ntoken=forbidden"}]}}`,
		"Codex": `{"type":"event_msg","payload":{"type":"user_message","message":"early"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":"forbidden"}}
{"type":"response_item","payload":{"type":"function_call_output","output":"forbidden"}}
{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"决定 Cache"}]}}`,
		"AG App": `{"type":"USER_INPUT","content":"early<ADDITIONAL_METADATA>forbidden"}
{"type":"SYSTEM_MESSAGE","content":"forbidden"}
{"type":"GENERIC","content":"forbidden"}
{"type":"PLANNER_RESPONSE","content":"决定 Cache","thinking":"forbidden"}`,
	} {
		r := row(src, s)
		for _, word := range []string{"EARLY", "决定 cache", "forbidden", " "} {
			hits := query(src, word, r).Obj("hits")
			if (len(hits) > 0) != Has(word, "EARLY", "决定 cache") || strings.Contains(JSON(hits), "forbidden") {
				t.Fatal(src, word, hits)
			}
		}
	}
	msg := `{"type":"USER_INPUT","content":"needle"}`
	all := []M{row("agy", msg).Merge(M{"bucket": "archive"}), row("AG App", msg), row("agy", msg).Merge(M{"cwd": "/Demo/B/widget"}), row("agy", msg).Merge(M{"native": true})}
	for i := 0; i < 276; i++ {
		all = append(all, row("agy", strings.Repeat("{\"type\":\"GENERIC\"}\n", 256)+msg+"\n"+JSON(M{"type": "USER_INPUT", "content": strconv.Itoa(i)})))
	}
	if got := len(query("agy", "needle", all...).Obj("hits")); got != 276 {
		t.Fatal(got)
	}
	Must(os.WriteFile(all[4].S("path"), []byte(msg), 0600))
	if query("agy", "needle", all[4]).N("skipped") != 1 {
		t.Fatal("stale")
	}
	job := ID()
	Must(os.MkdirAll(e.Root, 0700))
	Must(os.WriteFile(e.Root+"/cancel-"+job, nil, 0600))
	if Handle(e, M{"op": "projectSearch", "job": job}).(M).S("error") == "" {
		t.Fatal("cancel")
	}
}
func TestActivityOnly(t *testing.T) {
	e := New(t.TempDir())
	path := e.Home + "/a.jsonl"
	s := "{\"type\":\"SYSTEM_MESSAGE\",\"content\":\"hidden\"}\n" + strings.Repeat(`{"type":"PLANNER_RESPONSE","content":"reply","thinking":"hidden","tool_calls":[{"name":"read","args":"hidden"}]}`+"\n", 31) + strings.Repeat(`{"type":"GENERIC","content":"hidden"}`+"\n", 69)
	Must(os.WriteFile(path, []byte(s), 0600))
	row := M{"src": "AG App", "path": path}
	got := history(e, row, M{})
	a := got.Obj("unanchored")
	if len(got.All("timeline")) != 0 || a.N("replies") != 31 || a.N("calls") != 31 || a.N("other") != 69 || len(a.All("entries")) != 62 || strings.Contains(JSON(got), "hidden") {
		t.Fatal("activity")
	}
	row["previewVersion"] = recap.Version(row)
	if !Handle(e, M{"op": "listPreview", "row": row}).(M).B("readOnly") {
		t.Fatal("preview")
	}
}
