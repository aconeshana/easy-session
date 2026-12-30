// Package checkpoint separates a target's active window from the local archive.
package checkpoint

import (
	"fmt"
	. "github.com/aconeshana/easy-session/internal/core"
	"sort"
	"strconv"
	"strings"
)

const PageLimit = 8192
const BootstrapLimit = 4096

type ToolExchange struct {
	ID        string `json:"id"`
	Call      string `json:"call_id"`
	Result    string `json:"result_id,omitempty"`
	Name      string `json:"name"`
	Turn      int    `json:"turn"`
	Group     int    `json:"parallel_group"`
	Start     int    `json:"call_line"`
	End       int    `json:"result_line,omitempty"`
	Parent    string `json:"parent,omitempty"`
	Status    string `json:"status"`
	CallSeq   int    `json:"call_seq"`
	ResultSeq int    `json:"result_seq"`
}
type Window struct {
	State, Mode, Target                            string
	Boundary, Start, Cost, Limit, Closed, Unpaired int
	Summary                                        string
	Gaps                                           []int
	Exchanges                                      []ToolExchange
	Lines                                          int
}

func (w Window) Public() M {
	return M{"state": w.State, "mode": w.Mode, "boundary": w.Boundary, "tailFrom": w.Start, "lines": w.Lines, "pairs": w.Closed, "unpaired": w.Unpaired, "gaps": len(w.Gaps), "estimated": true, "projectedBytes": w.Cost, "limit": w.Limit, "reserved": 16384, "reserveBytes": M{"system": 4096, "tools": 4096, "output": 8192}, "contextBytesEstimate": w.Limit + 16384, "target": w.Target, "requiresReview": w.Mode == "REVIEW"}
}
func Exchange(d Doc) ([]ToolExchange, int) {
	calls, res := map[string][]int{}, map[string][]int{}
	turn, last := 0, 0
	var out []ToolExchange
	for i, v := range d.Events {
		if v.Kind == "user" && v.Line != last {
			turn++
			last = v.Line
		}
		key := strconv.Itoa(turn) + "/" + v.Ref
		if v.Ref == "" || len([]rune(v.Ref)) >= 150 || strings.Contains(v.Ref, "隐藏") {
			key = fmt.Sprintf("missing-%d", i)
		}
		switch v.Kind {
		case "call":
			calls[key] = append(calls[key], len(out))
			out = append(out, ToolExchange{ID: fmt.Sprintf("x%d", i), Call: v.Ref, Name: v.Name, Turn: turn, Group: v.Line, Start: v.Line, Parent: Clean(v.Parent), Status: "unpaired", CallSeq: i, ResultSeq: -1})
		case "result":
			res[key] = append(res[key], i)
		}
	}
	unmatched := 0
	for k, r := range res {
		a := calls[k]
		if len(a) != 1 || len(r) != 1 {
			unmatched += len(r)
			continue
		}
		x := &out[a[0]]
		v := d.Events[r[0]]
		if r[0] <= x.CallSeq || v.Parent != "" && v.Parent != x.Parent {
			unmatched++
			continue
		}
		x.End = v.Line
		x.Result = v.Ref
		x.ResultSeq = r[0]
		x.Status = "returned"
		if v.Failed {
			x.Status = "failed"
		}
	}
	for _, x := range out {
		if x.ResultSeq < 0 {
			unmatched++
		}
	}
	return out, unmatched
}
func Analyze(d Doc, target string) Window {
	return analyze(d, target, 0)
}

// ForMigration gives Codex room for ordinary full histories. The ceiling is
// local admission policy, never a statement about a provider's context size.
func ForMigration(d Doc, target string) Window {
	if target == "Codex" {
		return analyze(d, target, 128<<10)
	}
	return Analyze(d, target)
}
func analyze(d Doc, target string, budget int) Window {
	w := Window{State: "NONE", Mode: "FULL", Target: target, Start: 1, Lines: d.Lines, Gaps: d.Gaps}
	// A conservative byte ceiling, not a claim about any model's token window.
	w.Limit = 49152 - 16384
	if Has(target, "agy", "AG App") {
		w.Limit = 40960 - 16384
	}
	if budget > 0 {
		w.Limit = budget
	}
	if n := len(d.Boundaries); n > 0 {
		b := d.Boundaries[n-1]
		w.State = b.State
		w.Boundary = b.Line
		w.Summary = b.Summary
	}
	w.Exchanges, w.Unpaired = Exchange(d)
	for _, x := range w.Exchanges {
		if x.End > 0 {
			w.Closed++
		}
		if x.Start <= w.Boundary && (x.End == 0 || x.End > w.Boundary) {
			w.State = "AMBIGUOUS"
		}
	}
	if w.Unpaired > 0 && w.State == "PORTABLE" {
		w.State = "INCOMPLETE"
	}
	if d.Branch {
		w.State = "AMBIGUOUS"
	}
	if len(w.Gaps) > 0 {
		w.State = "INCOMPLETE"
	}
	if w.State == "PORTABLE" {
		w.Start = w.Boundary + 1
		w.Mode = "REUSE"
		w.Cost = len(JSON(w.Summary)) + 120
	} else {
		w.Summary = ""
	}
	last := 0
	for _, v := range d.Events {
		if v.Kind == "user" {
			last = v.Line
		}
		if v.Line < w.Start {
			continue
		}
		if Has(v.Kind, "user", "assistant", "summary") {
			w.Cost += len(JSON(First(v.Local, v.Text))) + 96
		} else if budget == 0 {
			// Desktop history events have their own storage. The projection
			// reserves room for whole model-visible pairs after choosing text.
			w.Cost += 128
		}
	}
	if w.Mode == "REUSE" && last > 0 && last < w.Start {
		w.Cost += 128
	}
	if w.Cost > w.Limit || (budget > 0 && w.Boundary > 0 && w.State != "PORTABLE") {
		w.Mode = "REVIEW"
		w.Start = max(w.Start, last)
		for _, x := range w.Exchanges {
			if x.Start < w.Start && x.End >= w.Start {
				w.Start = x.Start
			}
		}
	}
	return w
}

// Evidence is the exact bounded selection shown before the user consents.
// Intervening ranges are never attributed to the model.
func Evidence(d Doc, w Window, skip map[int]bool) (string, []int) {
	var picks []int
	for i, v := range d.Events {
		if skip[i] || v.Line >= w.Start || !Has(v.Kind, "user", "assistant", "summary") {
			continue
		}
		if w.State == "PORTABLE" && v.Line < w.Boundary {
			continue
		}
		picks = append(picks, i)
	}
	if len(picks) > 8 {
		picks = append(picks[:1], picks[len(picks)-7:]...)
	}
	sort.Ints(picks)
	lines := []int{}
	parts := []string{}
	for _, i := range picks {
		v := d.Events[i]
		lines = append(lines, v.Line)
		parts = append(parts, fmt.Sprintf("L%d %s %s", v.Line, v.Kind, Cut(v.Text, 420)))
	}
	return strings.Join(parts, "\n"), lines
}
func Coverage(lines []int, end int) M {
	seen := []int{}
	missing := [][2]int{}
	start := 1
	for _, i := range lines {
		if i < start || i > end {
			continue
		}
		if i > start {
			missing = append(missing, [2]int{start, i - 1})
		}
		seen = append(seen, i)
		start = i + 1
	}
	if start <= end {
		missing = append(missing, [2]int{start, end})
	}
	ranges := [][2]int{}
	for _, line := range seen {
		ranges = append(ranges, [2]int{line, line})
	}
	return M{"examined_ranges": ranges, "excerpt_lines": seen, "not_examined_ranges": missing, "partial_excerpts": true}
}
