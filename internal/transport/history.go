package transport

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/recap"
)

func history(e *Env, row, q M) M {
	version := recap.Version(row)
	start, end := q.N("start"), q.N("end")
	Require(version != "" && (start == 0 || version == q.S("historyVersion")), "源已变化，请刷新")
	Require(start >= 0 && (end == 0 || end > start), "无效轮次")
	turns := recap.Timeline(adapters.History(row, start, end, e.Check))
	Require(version == recap.Version(row), "源已变化，请刷新")
	if start > 0 {
		Require(len(turns) == 1, "无法定位该轮，请刷新")
		return turns[0]
	}
	for i, t := range turns {
		if i+1 < len(turns) {
			t["end"] = turns[i+1].N("line")
		}
		delete(t, "output")
		delete(t, "tools")
		delete(t, "files")
	}
	result := M{"historyVersion": version, "timeline": turns}
	if len(turns) == 0 {
		result["unanchored"] = adapters.Unanchored(row, e.Check)
		Require(version == recap.Version(row), "源已变化，请刷新")
	}
	return result
}
