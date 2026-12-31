package adapters

import (
	"encoding/json"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Optional origin data is only used for navigation. Never rewrite session cwd.
func NativeProjects(home string) map[string]M {
	out := map[string]M{}
	p := filepath.Join(home, ".codex/state_5.sqlite")
	if Regular(p) {
		db := store.DB(p, true)
		rows, err := db.Query("select t.id,t.project_id,r.path from threads t join projects p on p.id=t.project_id join project_roots r on r.project_id=p.id")
		if err == nil {
			for rows.Next() {
				var id, project, path string
				if rows.Scan(&id, &project, &path) != nil || !Valid(project) || !filepath.IsAbs(path) || filepath.Clean(path) != path {
					continue
				}
				key := "Codex/" + id
				if out[key] == nil {
					out[key] = M{"nativeProject": project}
				}
				roots, _ := out[key]["nativeRoots"].([]string)
				out[key]["nativeRoots"] = append(roots, path)
			}
			rows.Close()
		}
		db.Close()
	}
	for src, dir := range map[string]string{"AG App": "antigravity", "agy": "antigravity-cli"} {
		p := filepath.Join(home, ".gemini", dir, "conversation_summaries.db")
		if !Regular(p) {
			continue
		}
		db := store.DB(p, true)
		rows, err := db.Query("select conversation_id,coalesce(project_id,''),workspace_uris from conversation_summaries where app_data_dir=?", dir)
		if err == nil {
			for rows.Next() {
				var id, project, raw string
				if rows.Scan(&id, &project, &raw) != nil || project == "outside-of-project" {
					continue
				}
				data := M{}
				// default-cli-project spans unrelated repositories.
				if Valid(project) {
					data["nativeProject"] = project
				}
				if paths := localRoots(raw); len(paths) > 0 {
					data["nativeRoots"] = paths
				}
				out[src+"/"+id] = data
			}
			rows.Close()
		}
		db.Close()
	}
	return out
}

func localRoots(raw string) []string {
	var list []string
	if json.Unmarshal([]byte(raw), &list) != nil {
		return nil
	}
	unique := map[string]bool{}
	for _, uri := range list {
		p := singleWorkspace(JSON([]string{uri}))
		if p == "" || filepath.Clean(p) != p {
			return nil
		}
		if strings.HasPrefix(p, "/var/") {
			if link, _ := os.Readlink("/var"); link == "private/var" || link == "/private/var" {
				p = "/private" + p
			}
		}
		unique[p] = true
	}
	paths := []string{}
	for p := range unique {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

// Inspect only the bounded final records. A later cwd is a hint, never a
// destination or a reason to merge unrelated repositories.
func ClaudeLastDirectory(path, id string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	offset := max(0, info.Size()-65536)
	buf := make([]byte, 65536)
	n, _ := f.ReadAt(buf, offset)
	lines := strings.Split(string(buf[:n]), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if i == 0 && offset != 0 {
			break
		}
		if !strings.Contains(lines[i], "\"cwd\"") {
			continue
		}
		r := Decode(lines[i])
		if r.S("sessionId") == id && !r.B("isSidechain") && Has(r.S("type"), "user", "assistant") && filepath.IsAbs(r.S("cwd")) {
			return r.S("cwd")
		}
	}
	return ""
}
