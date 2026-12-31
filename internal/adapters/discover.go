package adapters

import (
	"database/sql"
	"encoding/json"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Emit func(src, path, id, cwd, title string)
type Discover func(*Env, Emit)

func meta(p, q string, args ...any) map[string][2]string {
	m := map[string][2]string{}
	if !Regular(p) {
		return m
	}
	db := store.DB(p, true)
	defer db.Close()
	if len(args) > 0 {
		var exists int
		if db.QueryRow("select count(*) from pragma_table_info('conversation_summaries') where name='app_data_dir'").Scan(&exists) == nil && exists > 0 {
			q += " where app_data_dir=?"
		} else {
			args = nil
		}
	}
	rows, e := db.Query(q, args...)
	if e != nil {
		return m
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var cwd, title sql.NullString
		if rows.Scan(&k, &cwd, &title) == nil {
			m[k] = [2]string{cwd.String, title.String}
		}
	}
	return m
}

var suffix = regexp.MustCompile(`([a-f0-9-]{36})\.jsonl(?:\.zst)?$`)

func discoverCodex(env *Env, add Emit) {
	root := env.Home + "/.codex"
	data := meta(root+"/state_5.sqlite", "select id,cwd,title from threads")
	// Paginated threads can keep the first user message in SQLite even after
	// thread/name/set. Codex stores explicit names in an append-only index.
	// Prefer the latest entry, including a cleared name, over stale entries.
	names := map[string]string{}
	if path := root + "/session_index.jsonl"; Regular(path) {
		_ = Lines(path, func(_ int, entry M) bool {
			if id := entry.S("id"); Valid(id) {
				if value, exists := entry["thread_name"]; exists {
					if name, ok := value.(string); ok || value == nil {
						names[id] = strings.TrimSpace(name)
					}
				}
			}
			return true
		})
	}
	for _, dir := range []string{"sessions", "archived_sessions"} {
		_ = filepath.WalkDir(root+"/"+dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			m := suffix.FindStringSubmatch(d.Name())
			if m == nil {
				return nil
			}
			id := m[1]
			v := data[id]
			if v[0] == "" {
				_ = Lines(p, func(_ int, r M) bool { v[0] = r.Obj("payload").S("cwd"); return false })
			}
			add("Codex", p, id, v[0], First(names[id], v[1]))
			return nil
		})
	}
}

// Claude appends title changes. Bound the tail scan even for large files.
func ClaudeTitle(path, id string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	buf := make([]byte, 65536)
	n, _ := f.ReadAt(buf, max(0, info.Size()-int64(len(buf))))
	lines := strings.Split(string(buf[:n]), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "custom-title") {
			m := Decode(lines[i])
			if m.S("type") == "custom-title" && m.S("sessionId") == id {
				return Clean(m.S("customTitle"))
			}
		}
	}
	return ""
}
func discoverClaude(env *Env, add Emit) {
	files, _ := filepath.Glob(env.Home + "/.claude/projects/*/*.jsonl")
	for _, p := range files {
		if !Regular(p) {
			continue
		}
		var cwd, title string
		_ = Lines(p, func(i int, x M) bool {
			cwd = First(cwd, x.S("cwd"))
			if title == "" && x.S("type") == "user" && !x.B("isCompactSummary") && !x.B("isMeta") && !x.B("isSidechain") {
				m := x.Obj("message")
				title = m.S("content")
				for _, v := range m.All("content") {
					if v.S("type") == "text" {
						title = v.S("text")
						break
					}
				}
			}
			return i < 60 && (cwd == "" || title == "")
		})
		id := strings.TrimSuffix(filepath.Base(p), ".jsonl")
		add("Claude", p, id, cwd, First(ClaudeTitle(p, id), Cut(title, 256)))
	}
}
func antigravity(src, dir string) Discover {
	return func(env *Env, add Emit) {
		root := env.Home + "/.gemini/" + dir
		data := meta(root+"/conversation_summaries.db", "select conversation_id,workspace_uris,title from conversation_summaries", dir)
		dirs, _ := filepath.Glob(root + "/brain/*/.system_generated/logs")
		for _, d := range dirs {
			p := d + "/transcript_full.jsonl"
			if !Regular(p) {
				p = d + "/transcript.jsonl"
			}
			id := filepath.Base(filepath.Dir(filepath.Dir(d)))
			v := data[id]
			cwd := singleWorkspace(v[0])
			add(src, p, id, cwd, v[1])
		}
	}
}

// Only a unique local workspace can become a read-only migration destination.
func singleWorkspace(raw string) string {
	var paths []string
	if json.Unmarshal([]byte(raw), &paths) != nil {
		return ""
	}
	dir := ""
	for _, s := range paths {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "" && u.Scheme != "file") || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !filepath.IsAbs(u.Path) {
			return ""
		}
		if dir != "" && dir != u.Path {
			// macOS /var aliases /private/var even after a temporary workspace is gone.
			// Preserve single paths and never collapse arbitrary symlinks or dot segments.
			a, b := dir, u.Path
			if strings.HasPrefix(a, "/private/") {
				a, b = b, a
			}
			link, err := os.Readlink("/var")
			if err != nil || (link != "private/var" && link != "/private/var") || !strings.HasPrefix(a, "/var/") || filepath.Clean(a) != a || "/private"+a != b {
				return ""
			}
			dir = b
			continue
		}
		dir = u.Path
	}
	return dir
}
