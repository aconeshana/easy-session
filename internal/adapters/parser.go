package adapters

import (
	"bufio"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/klauspost/compress/zstd"
	"io"
	"os"
	"sort"
	"strings"
)

type Adapter struct {
	Discover                                       Discover
	ID, Name, Icon, Executable, Capability, Resume string
	Parse                                          func(*Parser, M)
}

var Registry = []Adapter{
	{discoverCodex, "Codex", "Codex", "terminal.fill", "codex", "原生线程", "resume", codex},
	{discoverClaude, "Claude", "Claude Code", "asterisk", "claude", "兼容会话", "--resume", claude},
	{antigravity("AG App", "antigravity"), "AG App", "Antigravity App", "triangle.fill", "/Applications/Antigravity.app", "新会话转交", "", ag},
	{antigravity("agy", "antigravity-cli"), "agy", "Antigravity CLI", "chevron.left.forwardslash.chevron.right", "agy", "新会话接续", "--conversation", ag},
}

// Preparing a desktop handoff does not imply a CLI resume command.
func (a Adapter) CanReceive() bool { return a.ID == "AG App" || a.Resume != "" }
func Lookup(id string) Adapter {
	for _, a := range Registry {
		if id == a.ID {
			return a
		}
	}
	panic(Fault("未知工具"))
}
func Lines(path string, fn func(int, M) bool) error {
	return scanLines(path, func(n int, line []byte) bool {
		return fn(n, Decode(string(line)))
	})
}

func scanLines(path string, fn func(int, []byte) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".zst") {
		z, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1))
		if err != nil {
			return err
		}
		defer z.Close()
		r = z
	}
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 4096), 128<<20)
	n := 0
	for s.Scan() {
		n++
		if !fn(n, s.Bytes()) {
			break
		}
	}
	return s.Err()
}

type Parser struct {
	pending         string
	history, detail bool
	Doc
	line            int
	stamp, parent   string
	counts, unknown map[string]int
}

func Parse(row M) Doc {
	a := Lookup(row.S("src"))
	p := Parser{counts: map[string]int{}, unknown: map[string]int{}}
	p.State = M{"request": nil, "reply": nil, "checkpoint": nil}
	keys := map[string]bool{}
	fields := []string{}
	Require(Regular(row.S("path")), "转录不可用或链接已变化")
	err := Lines(row.S("path"), func(i int, x M) bool {
		p.line = i
		p.stamp = First(x.S("timestamp"), x.S("created_at"))
		p.parent = First(x.S("parent_tool_use_id"), x.S("parent_tool_call_id"))
		for k := range x {
			if !keys[k] {
				fields = append(fields, k)
				keys[k] = true
			}
		}
		p.observe(row, x)
		a.Parse(&p, x)
		return true
	})
	Require(err == nil, "无法读取完整转录")
	sort.Strings(fields)
	p.Warnings = M{"ignored": p.unknown, "fields": fields, "warnings": p.counts}
	return p.Doc
}
func (p *Parser) Add(k, s string) { p.emit(k, s, "", "", false) }
func (p *Parser) emit(k, s, ref, name string, failed bool) {
	if p.history {
		p.historyEvent(k, s, ref, name)
		return
	}
	var local string
	if Has(k, "call", "result", "observation") {
		local = localBody(s)
	} else {
		local = Clean(s)
	}
	if Has(k, "skill", "attachment") && len(local) > 512 {
		local = "[引用过长]"
	}
	if k == "observation" {
		local = "[未关联观察已省略]"
	}
	metric := ""
	switch k {
	case "result":
		metric = Measurement(s)
		s = "[省略]"
	case "observation":
		s = "[省略]"
	case "call":
		s = Cut(First(local, "[无文字]"), 4096)
	}
	if s == "" {
		return
	}
	if k != "user" {
		if v := Cut(s, 16000); s != v {
			s = v
			p.counts["单项截断"]++
		}
	}
	text := Clean(s)
	if text != s {
		p.counts["脱敏"]++
	}
	if key := map[string]string{"user": "request", "assistant": "reply", "summary": "checkpoint"}[k]; key != "" {
		p.State[key] = len(p.Events)
	}
	p.Events = append(p.Events, Event{Local: local, Kind: k, Text: text, Metric: metric, Failed: failed, Time: p.stamp, Parent: p.parent, Line: p.line, Ref: Cut(Clean(ref), 150), Name: Cut(Clean(name), 100)})
}
func value(x any) string {
	if s, ok := x.(string); ok {
		return s
	}
	if x == nil {
		return "{}"
	}
	return JSON(x)
}
func (p *Parser) blocks(m M, role string) {
	if s, ok := m["content"].(string); ok {
		p.text(role, s)
		return
	}
	for _, b := range m.All("content") {
		k := b.S("type")
		switch k {
		case "text", "input_text", "output_text":
			p.text(role, b.S("text"))
		case "tool_use":
			p.emit("call", value(b["input"]), b.S("id"), b.S("name"), false)
		case "tool_result":
			s := b.S("content")
			for _, v := range b.All("content") {
				if v.S("type") == "text" {
					s += "\n" + v.S("text")
				}
			}
			p.emit("result", s, b.S("tool_use_id"), "", b.B("is_error"))
		case "image", "document", "input_image", "file", "input_file":
			p.Add("attachment", First(b.S("filename"), b.S("file_id"), k))
		default:
			p.unknown[k]++
		}
	}
}
func (p *Parser) text(role, s string) {
	for _, prefix := range []string{"<environment_context>", "# AGENTS.md instructions", "<permissions instructions>", "<turn_aborted>", "<skills_instructions>", "<system-reminder>"} {
		if strings.HasPrefix(strings.TrimSpace(s), prefix) {
			p.counts["环境或系统"]++
			return
		}
	}
	p.Add(role, s)
}
