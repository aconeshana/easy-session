package migration

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	. "github.com/aconeshana/easy-session/internal/core"
	"path/filepath"
	"strings"
	"time"
)

// Agy sometimes emits no correlation IDs at all. Accept only a whole,
// contiguous numbered batch, never a nearest-neighbour result.
func tracePreview(row M, d Doc, p *Plan, outputs traceOutputs) {
	if !Has(row.S("src"), "AG App", "agy") {
		return
	}
	byLine := map[int][]M{}
	for _, v := range p.Packet.All("events") {
		if v.S("kind") == "call" {
			byLine[v.N("line")] = append(byLine[v.N("line")], v)
		}
	}
	msgs := map[int]int{}
	for seq, i := range p.Indices {
		msgs[d.Events[seq].Line] = i
	}
	stamps := map[int]M{}
	var batch, results, calls []M
	var step, round, lastResult int
	var numbered bool
	flush := func() {
		if len(batch) > 0 && len(batch) == len(results) {
			// IDs take precedence over completion order for parallel calls.
			ordered := make([]M, len(batch))
			for i, v := range batch {
				r := results[i]
				if v.S("ref") != "" && v.N("resultSeq") > 0 {
					j := d.Events[v.N("resultSeq")].Line - (lastResult - len(results) + 1)
					if j < 0 || j >= len(results) {
						return
					}
					r = results[j]
				}
				ordered[i] = r
				if !v.B("eligible") || v.S("parent") != "" || r.S("parent_tool_call_id") != "" || r.S("parent_tool_use_id") != "" {
					return
				}
				if v.S("ref") != "" || r.S("tool_call_id") != "" {
					if v.S("ref") == "" || v.S("ref") != r.S("tool_call_id") || v.N("resultSeq") == 0 {
						return
					}
				} else if !numbered || !numberedStep(r, step+i+1) {
					return
				}
				if _, ok := r["exit_code"]; ok && v.S("name") != "run_command" {
					return
				}
			}
			for i, v := range batch {
				r := ordered[i]
				attachAction(row.S("cwd"), d.Events[v.N("seq")], v, r, calls[i].Obj("args"))
				if v.S("completed") == "" {
					v["completed"] = validStamp(First(r.S("created_at"), r.S("timestamp")))
				}
				if outputs != nil && Has(r.S("status"), "DONE", "ERROR", "FAILED") {
					seq := v.N("seq")
					line := lastResult - len(results) + 1 + i
					if v.N("resultSeq") > 0 {
						line = d.Events[v.N("resultSeq")].Line
					}
					out := captureResult(r, line)
					out.failed = r.S("status") != "DONE" || r.N("exit_code") != 0
					outputs[seq] = out
				}
			}
		}
	}
	err := adapters.Lines(row.S("path"), func(line int, x M) bool {
		k := x.S("type")
		if Has(k, "GENERIC", "TOOL_RESULT") && len(batch) > 0 {
			lastResult = line
			results = append(results, x)
			return true
		}
		flush()
		batch, results = nil, nil
		if k == "USER_INPUT" {
			round++
		}
		if i, ok := msgs[line]; ok {
			stamp := First(x.S("created_at"), x.S("timestamp"))
			if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
				stamp = ""
			}
			stamps[i] = M{"round": round, "time": stamp, "final": k == "PLANNER_RESPONSE" && x.S("status") == "DONE" && len(x.All("tool_calls")) == 0}
		}
		if k == "PLANNER_RESPONSE" && Has(x.S("status"), "", "DONE") && len(byLine[line]) > 0 && len(byLine[line]) == len(x.All("tool_calls")) {
			step = x.N("step_index")
			numbered = numberedStep(x, step)
			batch = byLine[line]
			calls = x.All("tool_calls")
			for i, b := range calls {
				if x.S("parent_tool_call_id") != "" || x.S("parent_tool_use_id") != "" || b.S("id") != batch[i].S("ref") || b.S("name") != batch[i].S("name") {
					batch = nil
					break
				}
			}
		}
		return true
	})
	Must(err)
	flush()
	p.Packet["traceTimes"] = stamps
}
func numberedStep(x M, n int) bool {
	v, ok := x["step_index"].(float64)
	return ok && n >= 0 && v == float64(n)
}
func attachAction(cwd string, e Event, v, r, raw M) {
	if r.S("status") == "RUNNING" {
		v["label"] = "工具 · " + v.S("name") + " · 源记录未完成"
	}
	if !Has(r.S("status"), "DONE", "ERROR", "FAILED") {
		return
	}
	args := Decode(e.Text)
	action := M{"type": "unknown", "cmd": e.Name}
	switch e.Name {
	case "read_file", "view_file":
		// Relativize before redaction. Long absolute workspace prefixes
		// would otherwise hide even short safe relative references.
		if raw != nil {
			args = raw
		}
		path := reference(First(args.S("Path"), args.S("AbsolutePath"), args.S("file_path"), args.S("path")), cwd)
		if path == "" {
			return
		}
		// A long path can consist entirely of ordinary short components.
		// Only relax the whole-string redaction for a real in-project file.
		if Clean(path) != path {
			if !Regular(filepath.Join(cwd, path)) {
				return
			}
			for _, component := range strings.Split(path, "/") {
				if Clean(component) != component {
					return
				}
			}
		}
		action.Merge(M{"type": "read", "path": path, "name": filepath.Base(path), "cmd": e.Name + " " + path})
		v["file"] = path
	case "grep_search", "find_by_name":
		action["type"] = "search"
	case "list_dir":
		action["type"] = "list_files"
	case "run_command":
		cmd := strings.TrimSpace(args.S("CommandLine"))
		if cmd == "" {
			return
		}
		// Preserve only an unambiguous command category. Never serialize shell input.
		if !strings.ContainsAny(cmd, ";&|\n`$()<>") {
			switch strings.Fields(cmd)[0] {
			case "rg", "grep", "find":
				action["type"] = "search"
			case "ls":
				action["type"] = "list_files"
			}
		}
		action["cmd"] = "run_command (参数省略)"
		if action.S("type") != "unknown" {
			action["cmd"] = strings.Fields(cmd)[0] + " (参数省略)"
		}
	default:
		return
	}
	status := "completed"
	if r.S("status") != "DONE" {
		status = "failed"
	}
	if exit, ok := r["exit_code"].(float64); ok && exit == float64(int32(exit)) {
		v["exit"] = int(exit)
		if exit != 0 {
			status = "failed"
		}
	}
	if status == "failed" {
		v["status"] = "失败"
	} else {
		v["status"] = "已返回"
	}
	v["action"] = action
	v["traceStatus"] = status
	v["value"] = Measurement(r.S("content"))
	v["label"] = strings.Join([]string{"历史工具", action.S("cmd"), map[string]string{"read": "读取", "search": "搜索", "list_files": "列目录", "unknown": "命令"}[action.S("type")], v.S("status"), First(v.S("value"), "结果正文省略")}, " · ")
	if _, err := time.Parse(time.RFC3339Nano, r.S("started_at")); err == nil {
		v["started"] = r.S("started_at")
	}
	if _, err := time.Parse(time.RFC3339Nano, r.S("completed_at")); err == nil {
		v["completed"] = r.S("completed_at")
	}
}

// Missing selection means use the desktop recommendation. An explicit empty
// array is the user's decision to exclude every tool from native history.
func defaultTraceEvents(p *Plan, excluded map[int]bool) []any {
	var ids []any
	for _, event := range p.Packet.All("events") {
		if event.Obj("action") == nil || !event.B("eligible") {
			continue
		}
		ok := true
		for _, field := range []string{"index", "userIndex", "resultIndex"} {
			if event[field] != nil && (event.N(field) < 0 || excluded[event.N(field)]) {
				ok = false
			}
		}
		if ok {
			ids = append(ids, float64(event.N("seq")))
		}
	}
	return ids
}
