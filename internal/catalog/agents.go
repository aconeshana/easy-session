package catalog

import (
	"database/sql"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"path/filepath"
	"sort"
)

// Optional relation metadata. Never infer hierarchy from missing input, a
// title, a directory, or the absence of a search-index entry.
func agentLinks(home string) map[string]M {
	path := filepath.Join(home, ".gemini/antigravity/conversation_summaries.db")
	out := map[string]M{}
	if !Regular(path) {
		return out
	}
	db := store.DB(path, true)
	defer db.Close()
	rows, err := db.Query("SELECT conversation_id,parent_conversation_id,nesting_depth,agent_name,status FROM conversation_summaries WHERE app_data_dir='antigravity' AND nesting_depth>0 AND parent_conversation_id<>''")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent string
		var depth int
		var name, status sql.NullString
		if rows.Scan(&id, &parent, &depth, &name, &status) != nil || id == parent || depth <= 0 || id == "" {
			continue
		}
		out[id] = M{"parentID": parent, "agentDepth": depth, "agentName": Cut(Clean(name.String), 80), "agentStatus": Cut(Clean(status.String), 60)}
	}
	return out
}

// Query optional columns separately so an older schema cannot hide sessions.
// Missing FTS rows remain unknown, including almost all agent runs.
func appMetadata(home string) map[string]M {
	out := agentLinks(home)
	path := filepath.Join(home, ".gemini/antigravity/conversation_summaries.db")
	if !Regular(path) {
		return out
	}
	db := store.DB(path, true)
	defer db.Close()
	for key, query := range map[string]string{
		"outside":     "SELECT conversation_id,1 FROM conversation_summaries WHERE app_data_dir='antigravity' AND project_id='outside-of-project'",
		"appArchived": "SELECT conversation_id,MAX(archived) FROM conversations_fts GROUP BY conversation_id",
	} {
		rows, err := db.Query(query)
		if err != nil {
			continue
		}
		for rows.Next() {
			var id string
			var value int
			if rows.Scan(&id, &value) != nil || (value != 0 && value != 1) {
				continue
			}
			if out[id] == nil {
				out[id] = M{}
			}
			out[id][key] = value == 1
		}
		rows.Close()
	}
	return out
}

// A child with no archive bit follows a visible ancestor's section, without
// acquiring a native bit of its own. Missing/hidden parents leave a root.
func arrangeAgents(rows []M) {
	byID := map[string]M{}
	var nodes []M
	for _, r := range rows {
		if r.S("src") == "AG App" {
			byID[r.S("id")] = r
			nodes = append(nodes, r)
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].N("agentDepth") < nodes[j].N("agentDepth") })
	for _, r := range nodes {
		delete(r, "treeParent")
		r["archiveGroup"] = r.B("appArchived")
		parent := byID[r.S("parentID")]
		if r.N("agentDepth") <= 0 || parent == nil || parent.N("agentDepth")+1 != r.N("agentDepth") || parent.S("bucket") != r.S("bucket") || ScopeKey(parent) != ScopeKey(r) || parent.S("cwd") != r.S("cwd") || parent.B("outside") != r.B("outside") {
			continue
		}
		if r["appArchived"] == nil {
			r["archiveGroup"] = parent.B("archiveGroup")
		}
		if r.B("archiveGroup") == parent.B("archiveGroup") {
			r["treeParent"] = UID(parent)
		}
	}
}
