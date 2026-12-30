package migration

import (
	"fmt"
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"maps"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Capture only results from fully validated batches. Only selected actions reach Codex.
// Never add bodies to previews, event selections or operation hashes.
type traceOutputs map[int]matchedResult
type matchedResult struct {
	line         int
	body, reason string
	failed       bool
}

const inlineOutput = 16 << 10
const localOutput = 1 << 20

var protectedOutput = regexp.MustCompile(`(?i)\b(thoughts?|thinking|reasoning|signature|encrypted|opaque|credentials?|passphrase|passwd|password|authorization|secrets?|tokens?|permissions?|cookies?|base64|ssh-rsa|ssh-ed25519)\b|private[_ -]?key|client[_ -]?secret|[a-z]*[_-](token|password|secret)|AKIA[A-Z0-9]{16}|<system|<developer|<tool_call|<think|\x{fffd}`)

func captureResult(r M, line int) matchedResult {
	out := matchedResult{line: line}
	text := r.S("content")
	for k := range r {
		if !Has(k, "type", "content", "source", "created_at", "timestamp", "started_at", "completed_at", "status", "step_index", "exit_code", "error", "tool_call_id", "parent_tool_call_id", "parent_tool_use_id", "truncated") {
			out.reason = "源格式包含未识别字段，未复制正文"
			return out
		}
	}
	if _, present := r["source"]; present && !Has(r.S("source"), "MODEL", "TOOL") {
		out.reason = "来源或可见性无法确认"
		return out
	}
	switch {
	case !Has(r.S("type"), "GENERIC", "TOOL_RESULT"):
		out.reason = "来源或可见性无法确认"
	case strings.TrimSpace(text) == "":
		out.reason = "源记录无可用正文"
	case len(text) > localOutput:
		out.reason = "超过本地副本上限，仅保留源行引用"
	case protectedOutput.MatchString(text) || strings.IndexFunc(text, func(c rune) bool {
		return (unicode.IsControl(c) && c != '\n' && c != '\r' && c != '\t') || unicode.Is(unicode.Cf, c)
	}) >= 0:
		out.reason = "可能含敏感信息或控制字符，未复制正文"
	default:
		// A single long token (often an identifier or path) need not hide the rest.
		clean := Clean(text)
		if clean != text && strings.Contains(clean, "[已隐藏]") {
			out.reason = "可能含敏感信息，未复制正文"
			return out
		}
		out.body = clean
		if clean != text {
			out.body += fmt.Sprintf("\n[长串已遮盖 · 源记录第 %d 行]", line)
		}
		if r.B("truncated") {
			out.body += "\n[源记录已截断]"
		}
	}
	return out
}

// A reference never includes raw shell arguments or source credentials.
// A bounded plain-text sidecar is private to this receipt (0700/0600).
func (outputs traceOutputs) attach(p *Plan, folder string) {
	for _, batch := range p.Special {
		for i, event := range batch {
			result, ok := outputs[event.N("seq")]
			Require(ok && result.line > 0, "历史工具结果配对已变化")
			body := result.body
			if result.reason != "" || len(body) > inlineOutput {
				file := fmt.Sprintf("result-%07d.json", result.line)
				ref := M{"source_line": result.line, "historical": true, "replay": false, "source_hash": p.SourceHash}
				reason := result.reason
				if reason == "" {
					reason = "结果较长，源记录正文见本地文件"
					ref["content"] = body
				}
				ref["reason"] = reason
				store.Save(filepath.Join(folder, file), ref)
				body = fmt.Sprintf("[%s · 源记录第 %d 行 · ~/Library/Application Support/SessionRelay/%s/%s]", reason, result.line, filepath.Base(folder), file)
			}
			// A clone keeps display text out of the selected events and the model projection.
			batch[i] = maps.Clone(event)
			batch[i]["displayOutput"] = body
		}
	}
}

// Numbered Antigravity batches can be closed without call IDs. Link their
// original line numbers only in the local archive. Never invent provider IDs.
// Manual message exclusion changes sequence numbers, so resolve against the
// retained call group and require both ends to still be present.
func (outputs traceOutputs) linkArchive(original Doc, p *Plan, w *checkpoint.Window) {
	if len(outputs) == 0 {
		return
	}
	byLine := map[int][]int{}
	for i, event := range original.Events {
		if event.Kind == "call" {
			byLine[event.Line] = append(byLine[event.Line], i)
		}
	}
	observations := map[int]int{}
	for i, event := range p.Source.Events {
		if event.Kind == "observation" {
			observations[event.Line] = i
		}
	}
	offsets := map[int]int{}
	for i := range w.Exchanges {
		x := &w.Exchanges[i]
		group := byLine[x.Start]
		n := offsets[x.Start]
		offsets[x.Start]++
		if n >= len(group) || x.ResultSeq >= 0 || x.Call != "" || original.Events[group[n]].Name != x.Name {
			continue
		}
		result, matched := outputs[group[n]]
		idx, exists := observations[result.line]
		if !matched || !exists || idx <= x.CallSeq {
			continue
		}
		delete(observations, result.line)
		x.ResultSeq = idx
		x.End = result.line
		x.Status = "returned"
		if result.failed {
			x.Status = "failed"
		}
		w.Closed++
		w.Unpaired--
		p.Source.Events[idx].Local = First(result.body, fmt.Sprintf("[%s · 源记录第 %d 行]", result.reason, result.line))
	}
}
