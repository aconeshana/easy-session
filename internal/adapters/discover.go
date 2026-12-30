package adapters

import (
	"database/sql"
	"encoding/json"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"io/fs"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

type Emit func(src, path, id, cwd, title string)
type Discover func(*Env, Emit)

func meta(p, q string) map[string][2]string {
	m := map[string][2]string{}
	if !Regular(p) {
		return m
	}
	db := store.DB(p, true)
	defer db.Close()
	rows, e := db.Query(q)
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
			add("Codex", p, id, v[0], v[1])
			return nil
		})
	}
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
			if title == "" && x.S("type") == "user" && !x.B("isMeta") && !x.B("isSidechain") {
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
		add("Claude", p, strings.TrimSuffix(filepath.Base(p), ".jsonl"), cwd, Cut(title, 256))
	}
}
func antigravity(src, dir string) Discover {
	return func(env *Env, add Emit) {
		root := env.Home + "/.gemini/" + dir
		data := meta(root+"/conversation_summaries.db", "select conversation_id,workspace_uris,title from conversation_summaries")
		dirs, _ := filepath.Glob(root + "/brain/*/.system_generated/logs")
		for _, d := range dirs {
			p := d + "/transcript_full.jsonl"
			if !Regular(p) {
				p = d + "/transcript.jsonl"
			}
			id := filepath.Base(filepath.Dir(filepath.Dir(d)))
			v := data[id]
			var paths []string
			cwd := ""
			if json.Unmarshal([]byte(v[0]), &paths) == nil && len(paths) > 0 {
				if u, e := url.Parse(paths[0]); e == nil {
					cwd = u.Path
				}
			}
			add(src, p, id, cwd, v[1])
		}
	}
}
