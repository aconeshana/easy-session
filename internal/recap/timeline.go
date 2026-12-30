package recap

import (
	"fmt"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

var Fields = []string{"标题", "目标", "进展", "决策", "改动", "待办", "下一步"}
var filename = regexp.MustCompile(`[\pL\pN_.-]{1,96}\.(?:py|swift|rs|go|ts|js|jsx|tsx|css|json|java|md|yaml|toml|sql|html|sh|kt|cpp|h)\b`)
var decision = regexp.MustCompile(`(?i)决定|约定|选用|agreed|decision`)

func add(a []string, x string, n int) []string {
	if x != "" && len(a) < n && !slices.Contains(a, x) {
		return append(a, x)
	}
	return a
}
func Timeline(events []Event) []M {
	out := []M{}
	var t M
	var seen map[string]bool
	var msg int
	var start time.Time
	var elapsed float64
	for _, e := range events {
		k := e.Kind
		if k == "user" {
			if t != nil && t.N("line") == e.Line {
				t["input"] = t.S("input") + "\n" + e.Text
				continue
			}
			t = M{"input": e.Text, "line": e.Line, "time": e.Time, "messages": 0, "calls": 0, "results": 0, "files": []string{}, "output": []string{}, "tools": []string{}}
			out = append(out, t)
			seen = map[string]bool{}
			msg = -1
			start, _ = time.Parse(time.RFC3339Nano, e.Time)
			elapsed = 0
			continue
		}
		if t == nil {
			continue
		}
		switch k {
		case "call":
			if e.Ref != "" && !strings.Contains(e.Ref, "已隐藏") && seen[e.Ref] {
				continue
			}
			seen[e.Ref] = true
			t["calls"] = t.N("calls") + 1
			t["tools"] = add(t["tools"].([]string), e.Name, 1000)
		case "assistant", "summary":
			if k == "assistant" && msg != e.Line {
				msg = e.Line
				t["messages"] = t.N("messages") + 1
			}
			a := t["output"].([]string)
			t["output"] = append(a[:min(17, len(a))], Cut(e.Text, 1300))
		case "result":
			t["results"] = t.N("results") + 1
		case "attachment", "observation":
		default:
			continue
		}
		if Has(k, "call", "attachment", "assistant", "summary") {
			for _, f := range filename.FindAllString(Cut(e.Text, 4096), -1) {
				t["files"] = add(t["files"].([]string), f, 8)
			}
		}
		if b, err := time.Parse(time.RFC3339Nano, e.Time); err == nil && !start.IsZero() && !b.Before(start) {
			elapsed = max(elapsed, math.Round(b.Sub(start).Seconds()*10)/10)
			t["elapsed"] = elapsed
		}
	}
	return out
}
func Summary(groups []M) (M, string) {
	m := M{}
	if len(groups) == 0 {
		return m, ""
	}
	files := []string{}
	dec := "未找到明确约定"
	progress := "未记录回复"
	todo := "需确认"
	var parts []string
	for i, t := range groups {
		for _, f := range t["files"].([]string) {
			files = add(files, f, 10)
		}
		o := t["output"].([]string)
		for _, s := range append([]string{t.S("input")}, o...) {
			if decision.MatchString(s) {
				dec = Cut(s, 260)
			}
		}
		last := ""
		if len(o) > 0 {
			last = o[len(o)-1]
		}
		if i == 0 || i >= len(groups)-3 {
			parts = append(parts, "用户 "+Cut(t.S("input"), 540)+"\n助手 "+Cut(last, 330))
		}
		if i == len(groups)-1 {
			if len(o) > 0 {
				progress = Cut(last, 450)
			} else {
				todo = Cut(t.S("input"), 300)
			}
		}
	}
	first := strings.TrimSpace(groups[0].S("input"))
	change := "未记录文件线索"
	if len(files) > 0 {
		change = "涉及文件（未核验改动） " + strings.Join(files, ", ")
	}
	for i, v := range []string{Cut(first, 44), Cut(first, 350), progress, dec, change, todo, "核对最后一次请求和实际工作区状态"} {
		m[Fields[i]] = v
	}
	return m, Cut(strings.Join(parts, "\n"), 3500)
}
func cache(env *Env, row M) string {
	return env.Root + "/recaps/" + Hash(row.S("src")+"/"+row.S("id")) + ".json"
}
func Version(row M) string {
	i, err := os.Stat(row.S("path"))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", i.ModTime().UnixNano(), i.Size())
}
func Cached(env *Env, row M) M {
	v := store.Read(cache(env, row))
	if v == nil {
		return M{}
	}
	v["stale"] = v.S("version") != Version(row)
	return v
}
