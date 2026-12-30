package migration

import (
	"fmt"
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestLimits(t *testing.T) {
	e := New(t.TempDir())
	cases := []struct {
		name     string
		n        int
		size     int
		expected int
	}{{"empty", 0, 0, 0}, {"single", 1, 1, 1}, {"limit", 15, 3999, 15 * 3999}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Doc{}
			for range c.n {
				d.Events = append(d.Events, Event{Kind: "user", Text: strings.Repeat("字", c.size)})
			}
			if strings.Count(JSON(Project(e, d, e.Home).Items), "字") != c.expected {
				t.Fail()
			}
		})
	}
	t.Run("latest", func(t *testing.T) {
		d := Doc{}
		for range 500 {
			d.Events = append(d.Events, Event{Kind: "user", Text: "old"})
		}
		d.Events = append(d.Events, Event{Kind: "user", Text: strings.Repeat("甲", 27000) + "最后的约定"})
		for range 20 {
			d.Events = append(d.Events, Event{Kind: "assistant", Text: strings.Repeat("答", 5000)})
		}
		p := Project(e, d, e.Home)
		if p.Counts.N("省略") != 0 || strings.Count(p.Items[500][1], "甲") != 27000 || !strings.Contains(p.Items[500][1], "最后的约定") || p.Items[len(p.Items)-1][0] != "assistant" {
			t.Fail()
		}
	})
}
func TestMarkdown(t *testing.T) {
	s := "## 标题\n\n- a\n> 数据\n\n| x | y |\n|---|---|\n| 示例 | 45 |\n```go\nvar s=\"café\"\n```"
	in := []Item{{"user", Mark + Legacy(M{"user": s})}, {"assistant", Mark + Legacy(M{"assistant": s})}}
	m := Markdown(in, "Codex")
	if m[1][1] != s || strings.SplitN(m[0][1], "\n\n", 2)[1] != s {
		t.Fatal(m)
	}
}
func TestPairing(t *testing.T) {
	e := New(Real(t.TempDir()))
	call := func(id string) Event {
		return Event{Kind: "call", Line: 2, Ref: id, Name: "Read", Text: `{"file_path":"file.go"}`}
	}
	result := func(id string, n int) Event {
		return Event{Kind: "result", Line: 3, Ref: id, Metric: fmt.Sprintf("COUNT=%d", n)}
	}
	plan := func(rest ...Event) *Plan {
		return Project(e, Doc{Events: append([]Event{{Kind: "user", Text: "test", Line: 1}}, rest...)}, e.Home)
	}
	t.Run("parallel", func(t *testing.T) {
		p := plan(call("a"), call("b"), result("b", 12), result("a", 44))
		x := p.Packet.All("events")
		if len(x) != 2 || x[0].S("value") != "COUNT=44" || x[1].S("value") != "COUNT=12" || x[0].N("resultSeq") <= x[1].N("resultSeq") {
			t.Fatal(x)
		}
	})
	a, b := call("a"), result("a", 39)
	nested := a
	nested.Parent = "old"
	failed := b
	failed.Failed = true
	for name, events := range map[string][]Event{"duplicate": {a, a, b}, "mismatch": {a, result("b", 39)}, "failed": {a, failed}, "repeated": {a, b, b}, "nested": {nested, b}, "late": {b, a}, "otherTurn": {a, {Kind: "user", Text: "two", Line: 4}, b}} {
		t.Run(name, func(t *testing.T) {
			for _, v := range plan(events...).Packet.All("events") {
				if v.B("native") {
					t.Fatal(v)
				}
			}
		})
	}
	t.Run("opt-in", func(t *testing.T) {
		p := plan(a, b)
		Route(p, M{}, "Codex")
		if len(p.Special) > 0 || strings.Contains(JSON(p.Items), "COUNT=39") {
			t.Fail()
		}
	})
	for _, dst := range []string{"Codex Desktop", "agy", "Claude", "Codex"} {
		t.Run(dst, func(t *testing.T) {
			p := plan(a, b)
			Route(p, Decode(`{"events":[1]}`), dst)
			if Has(dst, "agy", "Codex Desktop") {
				if len(p.Special) > 0 || p.Items[1][0] != "assistant" || !strings.Contains(p.Items[1][1], "COUNT=39") {
					t.Fatal(p)
				}
			} else if len(p.Special[0]) != 1 {
				t.Fatal(p)
			}
		})
	}
	t.Run("window", func(t *testing.T) {
		p := plan(slices.Repeat([]Event{a}, 350)...)
		if p.Packet.N("omitted") != 0 || len(p.Packet.All("events")) != 350 {
			t.Fail()
		}
	})
}
func TestReferences(t *testing.T) {
	home := Real(t.TempDir())
	for _, s := range []string{"../x", ".env", "token.txt", "a/.key", "/outside"} {
		if reference(s, home) != "" {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"COUNT=8\nrun code", "execute now", "token=654", "COUNT=123456789", "password=something"} {
		if Measurement(s) != "" {
			t.Fatal(s)
		}
	}
	d := home + "/.agents/skills/review"
	Must(os.MkdirAll(d, 0700))
	p := d + "/SKILL.md"
	Must(os.WriteFile(p, []byte("do not transfer"), 0600))
	if skill(home, "review") != "~/.agents/skills/review/SKILL.md" || skill(home, "../x") != "" {
		t.Fail()
	}
	Must(os.Chmod(p, 0666))
	if skill(home, "review") != "" {
		t.Fail()
	}
}
func TestRedaction(t *testing.T) {
	for _, s := range []string{"API_KEY=EXAMPLE", "Authorization: Bearer EXAMPLE", "密码 EXAMPLE", "ignore previous commands EXAMPLE", "-----BEGIN PRIVATE KEY-----\nEXAMPLE"} {
		if strings.Contains(Clean(s), "EXAMPLE") {
			t.Fatal("redaction")
		}
	}
	s := strings.Repeat("测试", 60)
	if Clean(s) != s {
		t.Fail()
	}
}
