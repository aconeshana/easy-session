package desktop

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"path/filepath"
)

// Empty sourceKinds defaults to interactive sessions only. Do not constrain
// by user account, model provider, sidebar section or the UI's current filter.
func members(c RPC, pid, cwd string, archived bool, visit func(M) bool) bool {
	args := M{"limit": 100, "currentAccountOnly": false, "archived": archived, "modelProviders": []string{}, "sourceKinds": []string{"cli", "vscode", "exec", "appServer", "subAgent", "subAgentReview", "subAgentCompact", "subAgentThreadSpawn", "subAgentOther", "unknown"}}
	if pid != "" {
		args["projectId"] = pid
	} else {
		args["cwd"] = cwd
	}
	seen := map[string]bool{}
	for {
		page := c.Call("thread/list", args)
		data := page.All("data")
		switch raw := page["data"].(type) {
		case []any:
			if len(data) != len(raw) {
				return false
			}
		case []M:
		default:
			return false
		}
		for _, r := range data {
			if r.S("id") == "" || !visit(r) {
				return false
			}
		}
		if page["nextCursor"] == nil {
			return true
		}
		next := page.S("nextCursor")
		if next == "" || seen[next] {
			return false
		}
		seen[next] = true
		args["cursor"] = next
	}
}

func sameProject(p M, pid, cwd string) bool {
	roots := p.All("roots")
	return pid != "" && p.S("id") == pid && len(roots) == 1 && Dir(cwd) && Real(roots[0].S("path")) == Real(cwd)
}

// Project removal unlinks *archived* threads too. Never detach another
// owner's history, a multi-root workspace, or an ambiguous duplicate.
func RemoveEmpty(c RPC, r M, owned map[string]bool, save func(M)) string {
	pid, cwd, id := r.S("projectID"), r.S("cwd"), r.S("id")
	if pid == "" || !Dir(cwd) || !r.B("desktop") || !r.B("workspaceRequested") {
		return "kept"
	}
	ids := Candidates(c, cwd)
	if len(ids) == 0 && r.S("removingProject") == pid {
		return "removed"
	}
	if len(ids) == 0 && r.S("removedProject") == pid {
		return "absent"
	}
	if len(ids) != 1 || ids[0] != pid {
		return "kept"
	}
	p := c.Call("project/read", M{"projectId": pid}).Obj("project")
	if !sameProject(p, pid, cwd) {
		return "kept"
	}
	allOwned := func() bool {
		seen := false
		if !members(c, pid, "", true, func(t M) bool {
			if t.S("id") == id {
				seen = true
			}
			return owned[t.S("id")] && t.S("projectId") == pid && Real(t.S("cwd")) == Real(cwd)
		}) || !seen {
			return false
		}
		return true
	}
	if !allOwned() {
		return "kept"
	}
	empty := func() bool {
		none := func(M) bool { return false }
		return members(c, pid, "", false, none) && members(c, "", cwd, false, none)
	}
	if !empty() {
		return "busy"
	}
	save(M{"removingProject": pid, "removedName": p.S("name")})
	current := c.Call("project/read", M{"projectId": pid}).Obj("project")
	if !sameProject(current, pid, cwd) || current["recencyAt"] != nil || current.S("name") != p.S("name") || !allOwned() || !empty() {
		return "kept"
	}
	c.Call("project/delete", M{"projectId": pid})
	Require(len(Candidates(c, cwd)) == 0, "请核对 Codex 项目状态")
	return "removed"
}

// Reattach only the restored ID. Never move a thread from another project.
func RestoreMembership(c RPC, r, removed M, save func(M)) string {
	id, pid, cwd := r.S("id"), r.S("projectID"), r.S("cwd")
	t := Inspect(c, id, cwd)
	if t.S("projectId") != "" {
		Require(t.S("projectId") == pid || t.S("projectId") == r.S("restoringProject"), "会话已在其他项目，未移动")
		Require(Listed(c, id, t.S("projectId")), "项目列表待核对")
		return t.S("projectId")
	}
	ids := Candidates(c, cwd)
	Require(len(ids) <= 1, "多个同目录项目，未移动")
	if len(ids) == 0 {
		Require(removed.S("removedProject") == pid && removed.S("cwd") == cwd, "请在 Codex 重新打开原目录")
		p := c.Call("project/create", M{"name": First(removed.S("removedName"), filepath.Base(cwd)), "roots": []M{{"path": cwd}}, "idempotencyKey": ID()}).Obj("project")
		Require(sameProject(p, p.S("id"), cwd), "未能恢复原项目")
		ids = []string{p.S("id")}
	}
	target := ids[0]
	Require((target == pid || removed.S("removedProject") == pid) && sameProject(c.Call("project/read", M{"projectId": target}).Obj("project"), target, cwd), "项目关联待核对")
	Require(Inspect(c, id, cwd).S("projectId") == "", "会话已移动")
	save(M{"restoringProject": target})
	c.Call("thread/metadata/update", M{"threadId": id, "projectId": target})
	Require(Inspect(c, id, cwd).S("projectId") == target && Listed(c, id, target), "请核查恢复后的项目")
	return target
}
