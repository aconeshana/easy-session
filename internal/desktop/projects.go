package desktop

import (
	"context"
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

type RPC interface{ Call(string, M) M }

func Candidates(c RPC, cwd string) []string {
	Require(Dir(cwd), "项目目录不可用")
	var ids []string
	var cursor any
	for {
		page := c.Call("project/list", M{"limit": 100, "cursor": cursor})
		for _, p := range page.All("data") {
			for _, r := range p.All("roots") {
				if Real(r.S("path")) == Real(cwd) {
					ids = append(ids, p.S("id"))
					break
				}
			}
		}
		cursor = page.S("nextCursor")
		if cursor == "" {
			return ids
		}
	}
}
func Open(e *Env, cwd string) {
	Require(Dir(cwd) && e.App != "", "请确认桌面应用与项目目录")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	Must(exec.CommandContext(ctx, "/usr/bin/open", "-a", e.App, cwd).Run())
}

type History struct {
	Known  string
	Legacy []string
}

func Remember(logs []M, cwd string) History {
	var h History
	for _, r := range logs {
		if r.S("cwd") != cwd || r.S("projectID") == "" {
			continue
		}
		if r.B("workspaceRequested") {
			h.Known = r.S("projectID")
			break
		}
		if r.B("desktop") {
			h.Legacy = append(h.Legacy, r.S("projectID"))
		}
	}
	return h
}

// Never accept a stale singleton after the remembered workspace was deleted.
func Choose(before, after []string, h History) string {
	var fresh, others []string
	for _, id := range after {
		if !slices.Contains(before, id) {
			fresh = append(fresh, id)
		}
		if !slices.Contains(h.Legacy, id) {
			others = append(others, id)
		}
	}
	Require(len(fresh) < 2, "多个新项目，请在 Codex 确认目录")
	if len(fresh) == 1 {
		return fresh[0]
	}
	if h.Known != "" {
		if slices.Contains(after, h.Known) && slices.Contains(before, h.Known) {
			return h.Known
		}
		return ""
	}
	Require(len(others) < 2, "多个同目录项目，请在 Codex 内确认")
	if len(others) == 1 {
		return others[0]
	}
	return ""
}
func Register(e *Env, cwd string, h History) string {
	list := func() []string { c := Start(e.Exe, e.Home, nil); defer c.Close(); return Candidates(c, cwd) }
	before := list()
	// The same registered workspace was verified during an earlier import.
	// Avoid taking focus when it is still the only exact directory match.
	if len(before) == 1 && before[0] == h.Known && h.Known != "" {
		e.Check()
		return h.Known
	}
	e.Progress("打开项目目录 · 请在 Codex 中核对并确认文件夹信任")
	e.Check()
	Open(e, cwd)
	for end := time.Now().Add(160 * time.Second); time.Now().Before(end); {
		e.Check()
		time.Sleep(time.Second)
		after := list()
		e.Check()
		if id := Choose(before, after, h); id != "" {
			return id
		}
	}
	panic(Fault("项目未登记，请在 Codex 确认目录。未写入新会话。"))
}
func Inspect(c RPC, id, cwd string) M {
	t := c.Call("thread/read", M{"threadId": CheckID(id), "includeTurns": false}).Obj("thread")
	Require(Dir(cwd) && Real(t.S("cwd")) == Real(cwd), "桌面线程目录与收据不一致")
	return t
}
func Listed(c RPC, id, pid string) bool { return listedThread(c, id, pid) != nil }
func listedThread(c RPC, id, pid string) M {
	for _, x := range c.Call("thread/list", M{"includedThreadIds": []string{id}, "projectId": pid, "modelProviders": []string{}, "currentAccountOnly": true, "limit": 10}).All("data") {
		if x.S("id") == id {
			return x
		}
	}
	return nil
}
func Verify(c RPC, id, cwd, pid string, expected []Item) M {
	t := Inspect(c, id, cwd)
	ok := pid != "" && t.S("projectId") == pid && Listed(c, id, pid)
	turns := c.Call("thread/read", M{"threadId": id, "includeTurns": true}).Obj("thread").All("turns")
	var items []Item
	for _, turn := range turns {
		for _, x := range turn.All("items") {
			switch x.S("type") {
			case "userMessage":
				var text strings.Builder
				for _, v := range x.All("content") {
					text.WriteString(v.S("text"))
				}
				items = append(items, Item{"user", text.String()})
			case "agentMessage":
				items = append(items, Item{"assistant", x.S("text")})
			}
		}
	}
	Require((pid == "" || ok) && len(turns) > 0, "项目或历史仍不可见，请核查收据")
	Require(slices.Equal(items[:min(len(items), len(expected))], expected), "历史角色、顺序或正文不一致")
	return M{"projectID": pid, "listed": ok, "visibleTurns": len(turns), "path": t.S("path")}
}
func Ensure(e *Env, r M, verify bool) {
	if !r.B("desktop") || r.S("id") == "" || !verify && r.S("state") != "已回读" {
		return
	}
	id, cwd, pid := r.S("id"), r.S("cwd"), r.S("projectID")
	Require(pid != "", "原项目标识不可用")
	e.Progress("检查原会话与项目")
	ok := func() bool {
		c := Start(e.Exe, e.Home, nil)
		defer c.Close()
		p := Inspect(c, id, cwd).S("projectId")
		Require(p == "" || p == pid, "会话已移到其他项目，已保留原位置")
		return p == pid && Listed(c, id, pid) && slices.Contains(Candidates(c, cwd), pid)
	}()
	if !ok {
		target := Register(e, Real(cwd), History{Known: pid})
		e.Check()
		e.Progress("恢复原会话的项目关联")
		func() {
			c := Start(e.Exe, e.Home, nil)
			defer c.Close()
			p := Inspect(c, id, cwd).S("projectId")
			Require(Has(p, "", pid, target) && slices.Contains(Candidates(c, cwd), target), "项目发生变化，已停止")
			if p != target {
				c.Call("thread/metadata/update", M{"threadId": id, "projectId": target})
			}
		}()
		r.Merge(M{"previousProjectID": pid, "workspaceRequested": true})
		pid = target
	}
	if !ok || verify {
		c := Start(e.Exe, e.Home, nil)
		defer c.Close()
		r.Merge(Verify(c, id, cwd, pid, nil))
	}
}

// Import only the explicitly staged transcript, with empty ancillary categories.
func Import(e *Env, root, path, cwd, title, pid string, expected []Item, update func(M)) {
	var id string
	func() {
		env := append(os.Environ(), "HOME="+root, "CODEX_HOME="+e.Home+"/.codex", "CLAUDE_CONFIG_DIR="+root+"/.claude")
		c := Start(e.Exe, e.Home, env)
		defer c.Close()
		details := M{"sessions": []M{{"path": path, "cwd": cwd, "title": title}}}
		for _, k := range []string{"plugins", "skills", "mcpServers", "hooks", "subagents", "commands", "memory"} {
			details[k] = []string{}
		}
		e.Progress("导入 Codex 历史")
		e.Check()
		update(M{"submitted": true})
		imp := c.Call("externalAgentConfig/import", M{"migrationItems": []M{{"itemType": "SESSIONS", "description": "EasySession", "cwd": nil, "details": details}}, "source": "sessionrelay"}).S("importId")
		Require(imp != "", "导入待核验")
		update(M{"importID": imp})
		end := time.Now().Add(45 * time.Second)
		for {
			n := c.Next(end, func() {})
			p := n.Obj("params")
			if p.S("importId") != imp {
				continue
			}
			for _, group := range p.All("itemTypeResults") {
				for _, s := range group.All("successes") {
					if s.S("source") == path {
						id = CheckID(s.S("target"))
						update(M{"id": id})
					}
				}
			}
			if strings.HasSuffix(n.S("method"), "completed") {
				break
			}
		}
		Require(id != "", "桌面版未接受此次导入")
		e.Progress("关联项目和标题")
		t := Inspect(c, id, cwd)
		update(M{"path": t.S("path")})
		c.Call("thread/metadata/update", M{"threadId": id, "projectId": pid})
		c.Call("thread/name/set", M{"threadId": id, "name": title})
	}()
	e.Progress("核验项目列表与可见轮次")
	c := Start(e.Exe, e.Home, nil)
	defer c.Close()
	update(Verify(c, id, cwd, pid, expected))
}
