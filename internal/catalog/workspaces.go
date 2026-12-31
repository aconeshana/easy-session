package catalog

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/aconeshana/easy-session/internal/adapters"
	. "github.com/aconeshana/easy-session/internal/core"
)

type checkout struct{ root, main string }

// Stop at the closest Git boundary, including submodules and broken links.
func checkoutAt(cwd string) checkout {
	if !filepath.IsAbs(cwd) || filepath.Clean(cwd) != cwd || !Dir(cwd) {
		return checkout{}
	}
	for p := cwd; p != "/"; p = filepath.Dir(p) {
		git := filepath.Join(p, ".git")
		info, err := os.Lstat(git)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return checkout{}
		}
		if info.IsDir() && Regular(git+"/HEAD") {
			return checkout{p, p}
		}
		if main := worktreeMain(p); main != "" {
			return checkout{p, main}
		}
		return checkout{}
	}
	return checkout{}
}

func ScopeKey(r M) string { return First(r.S("scopeKey"), r.S("cwd")) }

func markWorkspaces(home string, rows []M) {
	native := adapters.NativeProjects(home)
	cache := map[string]checkout{}
	lookup := func(path string) checkout {
		if v, ok := cache[path]; ok {
			return v
		}
		c := checkoutAt(path)
		cache[path] = c
		return c
	}
	// Only split one physical Codex checkout when there are conflicting
	// explicit assignments. Threads without a project ID retain Git grouping.
	codexProjects := map[string]map[string]bool{}
	for _, r := range rows {
		if r.S("src") != "Codex" {
			continue
		}
		id := native[UID(r)].S("nativeProject")
		if id == "" {
			continue
		}
		root := First(lookup(r.S("cwd")).main, r.S("cwd"))
		if codexProjects[root] == nil {
			codexProjects[root] = map[string]bool{}
		}
		codexProjects[root][id] = true
	}
	for _, r := range rows {
		if r.B("outside") {
			continue
		}
		src, cwd := r.S("src"), r.S("cwd")
		meta := native[UID(r)]
		roots, _ := meta["nativeRoots"].([]string)
		project := meta.S("nativeProject")
		if project != "" {
			r["nativeProject"] = project
		}
		if len(roots) > 1 {
			r["nativeRoots"] = roots
		}
		if cwd == "" {
			if len(roots) > 1 && Has(src, "AG App", "agy") {
				r["scopeKey"] = "multi:" + Hash(JSON([]any{project, roots}))
			}
			continue
		}
		if !filepath.IsAbs(cwd) {
			continue
		}
		c := lookup(cwd)
		if src == "Claude" && c.main != "" {
			last := adapters.ClaudeLastDirectory(r.S("path"), r.S("id"))
			if last != "" && last != cwd {
				if next := lookup(last); next.main == c.main && next.root != c.root {
					c = next
					r["navigationCwd"] = last
				}
			}
		}
		main, leaf := cwd, cwd
		if c.main != "" && (c.main != c.root || r.S("navigationCwd") != "") {
			main, leaf = c.main, c.root
			if c.main != c.root {
				r["worktreeMain"] = main
			}
		}
		// A native assignment partitions the Git tree. A project can own
		// multiple independent repos; never pick the first project root.
		if src == "Codex" && project != "" {
			for _, p := range roots {
				if p == cwd || p == c.main || p == c.root {
					r["matchedRoot"] = p
					if p == c.main && c.root == c.main {
						main, leaf = p, p
					}
					break
				}
			}
		}
		prefix := ""
		if project != "" && (src != "Codex" || len(codexProjects[First(c.main, cwd)]) > 1) {
			prefix = "native:" + project + ":"
		}
		if prefix != "" || leaf != cwd {
			r["scopeKey"] = prefix + leaf
		}
		if main != leaf {
			r["repositoryKey"] = prefix + main
		}
	}
}

// Resolve a multi-root search against the same catalog identity, not just
// an empty cwd shared by unrelated sessions.
func MultiMembers(e *Env, src, key string) map[string]string {
	out := map[string]string{}
	if strings.HasPrefix(key, "multi:") && Has(src, "AG App", "agy") {
		for _, r := range List(e) {
			if r.S("src") == src && ScopeKey(r) == key {
				out[UID(r)] = r.S("path")
			}
		}
	}
	return out
}

// Read only Git's worktree linkage. Do not execute git, hooks or project code.
func worktreeMain(dir string) string {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || !Dir(dir) {
		return ""
	}
	git := filepath.Join(dir, ".git")
	value := strings.TrimSpace(string(smallFile(git, 8192)))
	admin, ok := strings.CutPrefix(value, "gitdir: ")
	if !ok || admin == "" {
		return ""
	}
	if !filepath.IsAbs(admin) {
		admin = filepath.Join(dir, admin)
	}
	admin = Real(admin)
	if admin == "" || filepath.Base(filepath.Dir(admin)) != "worktrees" {
		return ""
	}
	back := strings.TrimSpace(string(smallFile(filepath.Join(admin, "gitdir"), 8192)))
	if back == "" {
		return ""
	}
	if !filepath.IsAbs(back) {
		back = filepath.Join(admin, back)
	}
	common := strings.TrimSpace(string(smallFile(filepath.Join(admin, "commondir"), 8192)))
	if common == "" {
		return ""
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(admin, common)
	}
	root := Real(common)
	if root == "" || filepath.Base(root) != ".git" || Real(back) != Real(git) || root != filepath.Dir(filepath.Dir(admin)) || !Regular(filepath.Join(root, "HEAD")) || !Regular(filepath.Join(admin, "HEAD")) {
		return ""
	}
	return filepath.Dir(root)
}
