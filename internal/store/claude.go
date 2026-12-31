package store

import (
	"bufio"
	"fmt"
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Each manifest addresses one top-level transcript, never the project.
// Both sides are derived from the verified ID; no manifest-supplied absolute paths.
func vault(e *Env) string   { return e.Root + "/ClaudeTrash" }
func missing(p string) bool { _, err := os.Lstat(p); return os.IsNotExist(err) }
func safeDir(p string) bool { return Dir(p) && Real(p) == p }
func snapshot(p string) string {
	var b strings.Builder
	Must(filepath.Walk(p, func(name string, info os.FileInfo, err error) error {
		if err != nil {
			return Fault("无法读取会话附件")
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		Require(ok && int(st.Uid) == os.Getuid() && (info.IsDir() || info.Mode().IsRegular() && st.Nlink == 1), "会话含外部链接或未知文件")
		fmt.Fprintf(&b, "%q:", strings.TrimPrefix(name, p))
		if !info.IsDir() {
			b.WriteString(Digest(name))
		}
		return nil
	}))
	return Hash(b.String())
}
func sourceDir(e *Env, project string) string {
	Require(project != "" && !filepath.IsAbs(project) && filepath.Base(project) == project && project != "." && project != "..", "项目路径无效")
	return e.Home + "/.claude/projects/" + project
}
func idleClaude(e *Env, id string) {
	if x := os.Getenv("CLAUDE_CONFIG_DIR"); x != "" {
		Require(Real(x) == e.Home+"/.claude", "Claude 使用其他配置目录")
	}
	Require(missing(e.Home+"/.claude/sessions/"+id), "请先关闭后台会话")
	if home, _ := os.UserHomeDir(); Real(home) != Real(e.Home) {
		return
	}
	err := exec.Command("/usr/bin/pgrep", "-i", "-f", "-u", fmt.Sprint(os.Getuid()), `(^|/|[[:space:]])(claude|claude-code|claude-[0-9.]+|[.]?claude/versions/[0-9.]+|@anthropic-ai/claude-code/cli.js)([[:space:]]|$)`).Run()
	exit, ok := err.(*exec.ExitError)
	Require(ok && exit.ExitCode() == 1, "请先退出 Claude Code，确认会话未在使用")
}
func version(p string) string {
	i, err := os.Stat(p)
	Must(err)
	return fmt.Sprintf("%d-%d", i.ModTime().UnixNano(), i.Size())
}
func identify(path, id string) {
	f, err := os.Open(path)
	Must(err)
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(nil, 128<<20)
	found := false
	for s.Scan() {
		m := Decode(s.Text())
		Require(m != nil, "转录不完整")
		if m.S("sessionId") != "" {
			Require(m.S("sessionId") == id, "会话编号不唯一")
			found = true
		}
	}
	Must(s.Err())
	Require(found, "无法核实 Claude 会话编号")
}
func checkProject(e *Env, dir, id string, restore bool) {
	Require(safeDir(dir), "原项目存储目录已变化")
	for _, d := range []string{dir, filepath.Dir(dir)} {
		files, err := os.ReadDir(d)
		Must(err)
		for _, f := range files {
			n := strings.ToLower(f.Name())
			Require(!strings.Contains(n, "index") || f.IsDir(), "发现独立会话索引，暂不支持移动")
			if d == dir && strings.HasPrefix(n, id) {
				Require(n == id || n == id+".jsonl", "发现未知关联文件")
			}
		}
	}
	ds, err := os.ReadDir(filepath.Dir(dir))
	Must(err)
	for _, d := range ds {
		p := filepath.Dir(dir) + "/" + d.Name()
		if d.Type()&os.ModeSymlink != 0 {
			Require(missing(p+"/"+id+".jsonl") && missing(p+"/"+id), "发现同编号会话链接")
		}
		if !d.IsDir() || p == dir && !restore {
			continue
		}
		Require(missing(p+"/"+id+".jsonl") && missing(p+"/"+id), "同一编号已存在，拒绝覆盖")
	}
}
func ClaudeRows(e *Env) []M {
	var rows []M
	if !safeDir(vault(e)) {
		return nil
	}
	dirs, _ := os.ReadDir(vault(e))
	for _, d := range dirs {
		id := d.Name()
		base := vault(e) + "/" + id
		if !Valid(id) || !safeDir(base) {
			continue
		}
		m := Read(base + "/manifest.json")
		p := base + "/" + id + ".jsonl"
		if m.S("id") != id || !Regular(base+"/manifest.json") || Real(base+"/manifest.json") != base+"/manifest.json" || !Regular(p) || Real(p) != p {
			continue
		}
		rows = append(rows, M{"src": "Claude", "id": id, "title": First(m.S("title"), id), "cwd": m.S("cwd"), "path": p, "mtime": m.N("mtime"), "claudeStored": true, "vaultToken": Digest(base + "/manifest.json"), "previewVersion": version(p)})
	}
	return rows
}

type vaultTxn struct{ rollback, finish []func() }

func (t *vaultTxn) move(from, to string) {
	Require(missing(to), "目标路径已存在")
	Must(renameExclusive(from, to))
	t.rollback = append(t.rollback, func() { Must(renameExclusive(to, from)) })
}
func dropManifest(base string) {
	Must(os.Remove(base + "/manifest.json"))
	Must(os.Remove(base))
}
func (t *vaultTxn) prepare(e *Env, r M, action string) {
	id := CheckID(r.S("id"))
	Require(r.S("uid") == "Claude/"+id, "会话不符")
	root := vault(e)
	Must(os.MkdirAll(root, 0700))
	Require(safeDir(root), "回收目录异常")
	base := root + "/" + id
	manifest := base + "/manifest.json"
	path := r.S("path")
	Require(Regular(path) && Real(path) == path && version(path) == r.S("previewVersion"), "会话已变化，请刷新")
	project := filepath.Base(filepath.Dir(path))
	stored := Has(action, "restore", "dismiss")
	m := M{"id": id, "project": project, "title": Clean(r.S("title")), "cwd": r.S("cwd"), "mtime": r.N("mtime")}
	if stored {
		Require(safeDir(base) && path == base+"/"+id+".jsonl" && Regular(manifest) && Real(manifest) == manifest && Digest(manifest) == r.S("vaultToken"), "回收记录已变化")
		m = Read(manifest)
		Require(m.S("id") == id, "会话编号不符")
		project = m.S("project")
	}
	dir := sourceDir(e, project)
	idleClaude(e, id)
	if action != "dismiss" {
		checkProject(e, dir, id, stored)
	}
	if !stored {
		Require(path == dir+"/"+id+".jsonl", "仅支持本机 Claude 顶层会话")
		identify(path, id)
		Must(os.Mkdir(base, 0700))
		t.rollback = append(t.rollback, func() {
			entries, err := os.ReadDir(base)
			Must(err)
			Require(len(entries) == 0 || len(entries) == 1 && entries[0].Name() == "manifest.json", "保留未还原文件")
			if Regular(manifest) {
				Must(os.Remove(manifest))
			}
			Must(os.Remove(base))
		})
	}
	// The ID-bound subagent directory and file-history are private to this session.
	files := []string{id, id + ".jsonl", "history"}
	originals := []string{dir + "/" + id, dir + "/" + id + ".jsonl", e.Home + "/.claude/file-history/" + id}
	if !missing(filepath.Dir(originals[2])) {
		Require(safeDir(filepath.Dir(originals[2])), "文件历史目录异常")
	}
	if stored {
		entries, err := os.ReadDir(base)
		Must(err)
		for _, v := range entries {
			Require(Has(v.Name(), "manifest.json", files[0], files[1], files[2]), "回收目录存在未识别文件")
		}
	}
	for i, n := range files {
		from := originals[i]
		if stored {
			from = base + "/" + n
		}
		if missing(from) {
			Require(i != 1 && m.S("digest"+n) == "", "关联文件缺失")
			continue
		}
		Require((i == 1) == Regular(from), "关联资源异常")
		hash := snapshot(from)
		if stored {
			Require(hash == m.S("digest"+n), "回收文件校验失败")
		} else {
			m["digest"+n] = hash
		}
	}
	if !stored {
		Require(version(path) == r.S("previewVersion"), "会话已变化，请刷新")
		Save(manifest, m)
	}
	if action == "dismiss" {
		Require(r.S("purge") == "purge/"+id, "需要确认永久清除 Claude 副本")
		pending := root + "/purge-" + ID()
		t.move(base, pending)
		t.finish = append(t.finish, func() {
			for _, n := range files {
				if m.S("digest"+n) != "" {
					Require(snapshot(pending+"/"+n) == m.S("digest"+n), "回收文件发生变化")
					Must(os.RemoveAll(pending + "/" + n))
				}
			}
			dropManifest(pending)
		})
		return
	}
	idleClaude(e, id)
	for i, n := range files {
		if m.S("digest"+n) == "" {
			Require(missing(originals[i]), "原位置存在冲突")
			continue
		}
		a, b := originals[i], base+"/"+n
		if stored {
			a, b = b, a
		}
		t.move(a, b)
		Require(snapshot(b) == m.S("digest"+n) && missing(a), "文件变化，已停止")
	}
	if stored {
		t.finish = append(t.finish, func() { dropManifest(base) })
	}
}

// Roll back file moves in reverse order if any row, revision or SQLite commit fails.
func WithClaude(e *Env, rows []M, action string, commit func()) {
	release := Lock(e.Root, "claude-vault")
	defer release()
	tx := vaultTxn{}
	defer func() {
		if x := recover(); x != nil {
			failed := false
			for i := len(tx.rollback) - 1; i >= 0; i-- {
				func() {
					defer func() {
						if recover() != nil {
							failed = true
						}
					}()
					tx.rollback[i]()
				}()
			}
			if failed {
				panic(Fault("恢复遇到冲突，请保留 ClaudeTrash 并核对原目录"))
			}
			panic(x)
		}
	}()
	for _, r := range rows {
		if r.S("src") != "Claude" {
			continue
		}
		if Has(action, "restore", "dismiss") && (!Valid(r.S("id")) || missing(vault(e)+"/"+r.S("id"))) {
			Require(!r.B("claudeStored"), "回收记录不存在")
			continue
		}
		if !r.B("moveClaude") && action == "trash" {
			continue
		}
		Require(r.B("moveClaude"), "需要确认移动 Claude 会话")
		e.Check()
		tx.prepare(e, r, action)
	}
	e.Check()
	commit()
	tx.rollback = nil
	defer func() {
		if recover() != nil {
			panic(Fault("状态已更新，清理未完成。请核对 ClaudeTrash 目录"))
		}
	}()
	for _, finish := range tx.finish {
		finish()
	}
}
