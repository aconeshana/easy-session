package catalog

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

func List(env *Env) []M {
	out := []M{}
	add := func(src, path, id, cwd, title string) {
		i, err := os.Lstat(path)
		if err != nil || !i.Mode().IsRegular() {
			return
		}
		out = append(out, M{"src": src, "path": path, "id": id, "cwd": cwd, "title": First(strings.TrimSpace(Clean(title)), id), "mtime": int(i.ModTime().Unix())})
	}
	for _, a := range adapters.Registry {
		if a.Discover != nil {
			a.Discover(env, add)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].N("mtime") > out[j].N("mtime") })
	return out
}
func UID(r M) string { return r.S("src") + "/" + r.S("id") }
func Library(env *Env) M {
	logs := store.Logs(env)
	owned := map[string]bool{}
	for _, r := range logs {
		if r.S("target") == "Codex" && r.S("state") == "已回读" {
			owned[r.S("id")] = true
		}
	}
	tags := store.Tags(env)
	seen := map[string]bool{}
	rows := []M{}
	tools := []M{}
	for _, a := range adapters.Registry {
		path := a.Executable
		if !filepath.IsAbs(path) {
			path = env.Bin + "/" + path
		}
		tools = append(tools, M{"src": a.ID, "name": a.Name, "icon": a.Icon, "cap": a.Capability, "available": syscall.Access(path, 1) == nil, "target": a.CanReceive()})
	}
	for _, r := range List(env) {
		k := UID(r)
		if seen[k] {
			continue
		}
		seen[k] = true
		r.Merge(M{"uid": k, "bucket": "active", "star": 0, "rev": 0, "native": filepath.Dir(r.S("path")) == env.Home+"/.codex/archived_sessions", "owned": r.S("src") == "Codex" && owned[r.S("id")]}).Merge(tags[k])
		if c := recap.Cached(env, r); len(c) > 0 {
			f := c.Obj("fields")
			var text []string
			for _, k := range recap.Fields {
				text = append(text, f.S(k))
			}
			r.Merge(M{"recap": strings.Join(text, " "), "shortTitle": f.S("标题"), "stale": c.B("stale")})
		}
		r["previewVersion"] = recap.Version(r)
		rows = append(rows, r)
	}
	return M{"rows": rows, "receipts": logs, "adapters": tools}
}
