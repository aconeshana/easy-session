package adapters

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

func Launcher(env *Env, path string) string {
	path = First(path, env.Bin+"/claude")
	Require(filepath.IsAbs(path) && syscall.Access(path, 1) == nil && !regexp.MustCompile(`[[:cntrl:]]`).MatchString(path), "请选择可执行的 Claude Code 启动文件")
	for _, v := range []string{path, Real(path)} {
		Require(!Has(filepath.Base(v), "glmcc", "jcc", "kcc", "occ", "wscc"), "此包装器可能绕过权限检查")
	}
	f, e := os.Open(path)
	Must(e)
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 262145))
	Must(e)
	s := strings.ToLower(string(b))
	Require(!strings.HasPrefix(s, "#!") || len(b) <= 262144 && !strings.Contains(s, "skip-permissions") && !strings.Contains(s, "bypasspermissions") && !strings.Contains(s, "glmcc"), "脚本过大或含绕过权限的参数")
	return path
}

var literal = regexp.MustCompile(`^[a-zA-Z0-9_@%+=:,./-]+$`)

func quote(s string) string {
	if literal.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
func Command(env *Env, r, q M, source bool) (string, string) {
	target := r.S("target")
	if source {
		target = r.S("src")
	}
	a := Lookup(target)
	Require(a.Resume != "", "桌面版不支持按 ID 直接启动")
	id := CheckID(r.S("id"))
	exe := env.Bin + "/" + a.Executable
	args := []string{exe}
	switch target {
	case "Codex":
		if !source && (r.B("desktop") || r.B("bundledResume")) {
			Require(env.Exe != "", "桌面入口缺失")
			args[0] = env.Exe
		}
	case "Claude":
		if !source || q.S("launcher") != "" {
			args[0] = Launcher(env, q.S("launcher"))
			if q.B("tested") || q.S("launcher") != "" {
				args = append(args, "--restricted", "--permission-mode", "manual", "--strict-mcp-config", "--disable-slash-commands", "--tools", "Read,Edit")
			}
		}
	case "agy":
		if !source {
			id = r.S("agyID")
		}
	}
	if id != "" {
		args = append(args, a.Resume, CheckID(id))
	}
	if target == "agy" && q.B("tested") {
		args = append(args, "--sandbox", "--mode", "accept-edits", "--disable-slash-commands")
	}
	if source {
		Require(syscall.Access(args[0], 1) == nil, "请检查源工具")
	}
	return Shell(r.S("cwd"), args...)
}
func Shell(cwd string, args ...string) (string, string) {
	Require(Dir(cwd), "项目目录不可用")
	for i, s := range args {
		args[i] = quote(s)
	}
	cd := "cd -- " + quote(cwd)
	cmd := strings.Join(args, " ")
	return cd + " && " + cmd, "#!/bin/sh\n" + cd + " || exit 1\nexec " + cmd + "\n"
}
