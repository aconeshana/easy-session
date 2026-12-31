package catalog

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
)

const orcaRoot = "Library/Application Support/orca"

// A handle identifies a session only in its provider's local store. The same
// ID can also be present in an unrelated AG Desktop transcript.
func orcaHandles(home string) map[string]map[string]bool {
	ids := map[string]map[string]bool{}
	path := filepath.Join(home, orcaRoot, "agent-session-domain.db")
	if !core.Regular(path) {
		return ids
	}
	db := store.DB(path, true)
	defer db.Close()
	rows, err := db.Query(`WITH records(doc) AS (
 SELECT CASE WHEN json_valid(record_json) THEN record_json ELSE '{}' END FROM agent_session_records
 )
 SELECT json_extract(doc,'$.provider'),coalesce(json_extract(doc,'$.accountHome.variable'),''),
 coalesce(json_extract(doc,'$.accountHome.path'),''),coalesce(json_extract(doc,'$.location.workspaceId'),''),
 coalesce(json_extract(doc,'$.launchDirectory'),''),
 CASE WHEN h.type='object' THEN json_extract(h.value,'$.handle') END
 FROM records, json_each(doc,'$.providerHandleChain') h
 WHERE json_extract(doc,'$.provider') IN ('antigravity','codex')
 AND json_type(doc,'$.providerHandleChain')='array'
 AND coalesce(json_extract(doc,'$.location.executionHostId'),'local')='local'
 AND json_extract(doc,'$.location.wslDistro') IS NULL`)
	if err != nil {
		return ids
	}
	defer rows.Close()
	for rows.Next() {
		var provider, variable, base, workspace, launch, raw string
		if rows.Scan(&provider, &variable, &base, &workspace, &launch, &raw) != nil {
			continue
		}
		h := core.Decode(raw)
		src, id, env, dir := "agy", h.S("nativeId"), "GEMINI_HOME", ".gemini"
		if provider == "codex" {
			if h.S("provider") != "codex" {
				continue
			}
			src, id, env, dir = "Codex", h.S("threadId"), "CODEX_HOME", ".codex"
		} else if !core.Has(h.S("agent"), "", "antigravity") || !core.Has(h.S("transport"), "", "acp") {
			continue
		}
		if id == "" || strings.Contains(id, "/") {
			continue
		}
		if (variable != "" || base != "") && (variable != env || !sameDir(base, filepath.Join(home, dir))) {
			continue
		}
		expected := registryPath(workspace)
		if expected == "" {
			expected = launch
		}
		if (workspace != "" || launch != "") && !filepath.IsAbs(expected) {
			continue
		}
		key := src + "/" + id
		if ids[key] == nil {
			ids[key] = map[string]bool{}
		}
		ids[key][expected] = true
	}
	if rows.Err() != nil {
		return nil
	}
	return ids
}

func sameDir(a, b string) bool {
	if !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return false
	}
	if a == b {
		return true
	}
	v := core.Real(a)
	return v != "" && v == core.Real(b)
}

func registryPath(value string) string {
	id, path, ok := strings.Cut(value, "::")
	if !ok || !core.Valid(strings.ToLower(id)) || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return ""
	}
	return path
}

func smallFile(path string, limit int64) []byte {
	if !core.Regular(path) {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil
	}
	return b
}

func orcaWorktrees(home string) map[string]bool {
	var registry struct {
		SchemaVersion int
		Worktrees     []json.RawMessage
	}
	data := smallFile(filepath.Join(home, orcaRoot, "orca-usage-worktree-history.json"), 4<<20)
	if json.Unmarshal(data, &registry) != nil || registry.SchemaVersion != 1 {
		return nil
	}
	roots := map[string]bool{}
	for _, raw := range registry.Worktrees {
		var pair []string
		if json.Unmarshal(raw, &pair) != nil || len(pair) != 2 {
			continue
		}
		if path := registryPath(pair[0]); path != "" {
			roots[path] = true
		}
	}
	return roots
}

func markOrca(home string, rows []core.M) {
	handles, registry := orcaHandles(home), orcaWorktrees(home)
	checked := map[string]string{}
	for _, r := range rows {
		cwd := r.S("cwd")
		if !r.B("outside") && registry[cwd] && filepath.IsAbs(cwd) {
			if _, ok := checked[cwd]; !ok {
				checked[cwd] = worktreeMain(cwd)
			}
			if checked[cwd] != "" {
				r["orcaWorkspace"] = true
			}
		}
		candidates := handles[UID(r)]
		if len(candidates) == 0 {
			continue
		}
		dir := ".gemini/antigravity-cli/brain"
		if r.S("src") == "Codex" {
			dir = ".codex"
		}
		root := filepath.Join(home, dir)
		if !core.Within(r.S("path"), root) {
			continue
		}
		for path := range candidates {
			if path == "" || sameDir(path, cwd) {
				r["orca"] = true
				break
			}
		}
	}
}
