package adapters

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/desktop"
	"os"
	"regexp"
	"strings"
	"time"
)

type Record func(string, string)

func WriteNew(path string, data []byte, perm os.FileMode) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	Must(e)
	defer f.Close()
	_, e = f.Write(data)
	Must(e)
	Must(f.Sync())
}

var nonASCII = regexp.MustCompile(`[^a-zA-Z0-9]`)

// ClaudeDirectory is shared with the preview. It has no filesystem side effects.
func ClaudeDirectory(root, cwd string) string {
	return root + "/" + nonASCII.ReplaceAllString(cwd, "-")
}
func Claude(root, cwd string, p *Plan, record Record) string {
	key := nonASCII.ReplaceAllString(cwd, "-")
	Require(len(key) <= 180, "项目路径过长")
	dir := ClaudeDirectory(root, cwd)
	Must(os.MkdirAll(dir, 0700))
	Require(Real(dir) == Real(root)+"/"+key, "项目目录链接无效")
	sid := ID()
	path := dir + "/" + sid + ".jsonl"
	var parent any
	var data strings.Builder
	emit := func(role string, body any) {
		uid := ID()
		m := M{"role": role, "content": body}
		if role == "assistant" {
			stop := "tool_use"
			if s, ok := body.(string); ok {
				m["content"] = []M{{"type": "text", "text": s}}
				stop = "end_turn"
			}
			m.Merge(M{"id": "msg_" + strings.ReplaceAll(ID(), "-", ""), "type": "message", "model": "session-relay", "stop_reason": stop, "stop_sequence": nil, "usage": M{"input_tokens": 0, "output_tokens": 0}})
		}
		data.WriteString(JSON(M{"parentUuid": parent, "isSidechain": false, "userType": "external", "cwd": cwd, "sessionId": sid, "version": "2.1.311", "type": role, "message": m, "uuid": uid, "timestamp": time.Now().UTC().Format(time.RFC3339Nano)}) + "\n")
		parent = uid
	}
	for i, item := range p.Items {
		emit(item[0], item[1])
		if len(p.Special[i]) > 0 {
			a, b := pairs(p.Special[i], true)
			emit("assistant", a)
			emit("user", b)
		}
	}
	record(sid, path)
	WriteNew(path, []byte(data.String()), 0600)
	return path
}
func pairs(events []M, claude bool) (a, b []M) {
	for _, v := range events {
		ref := "call_" + strings.ReplaceAll(ID(), "-", "")
		args := M{"file_path": v.S("file")}
		if claude {
			a = append(a, M{"type": "tool_use", "name": "Read", "id": ref, "input": args})
			b = append(b, M{"type": "tool_result", "tool_use_id": ref, "content": v.S("value"), "is_error": false})
		} else {
			a = append(a, M{"type": "function_call", "name": "historical_read", "arguments": JSON(args), "call_id": ref})
			b = append(b, M{"type": "function_call_output", "call_id": ref, "output": v.S("value")})
		}
	}
	return
}
func Codex(env *Env, cwd string, p *Plan, record Record, title string) string {
	c := desktop.Start(env.Bin+"/codex", cwd, nil)
	defer c.Close()
	t := c.Call("thread/start", M{"cwd": cwd, "sandbox": "read-only", "approvalPolicy": "never"}).Obj("thread")
	id := CheckID(t.S("id"))
	record(id, t.S("path"))
	var raw []M
	for i, item := range p.Items {
		k := "input_text"
		if item[0] == "assistant" {
			k = "output_text"
		}
		raw = append(raw, M{"type": "message", "role": item[0], "content": []M{{"type": k, "text": item[1]}}})
		a, b := pairs(p.Special[i], false)
		raw = append(raw, a...)
		raw = append(raw, b...)
	}
	c.Call("thread/inject_items", M{"threadId": id, "items": raw})
	c.Call("thread/name/set", M{"threadId": id, "name": title})
	time.Sleep(500 * time.Millisecond)
	return t.S("path")
}
