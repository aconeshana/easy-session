package migration

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/checkpoint"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
)

const appPending = "待在 Antigravity App 发送"

// Preparing or copying a handoff never creates a native conversation.
func appHandoff(e *Env, r M, dir string, verify bool) M {
	path := dir + "/start.json"
	Require(r.S("target") == "AG App" && r.S("state") == appPending && r.S("path") == path && Regular(path) && Within(path, dir) && Dir(r.S("cwd")), "转交文件或项目不可用")
	data, err := os.ReadFile(path)
	Must(err)
	text := string(data)
	Require(len(data) <= checkpoint.BootstrapLimit && Hash(text) == r.S("hash") && Decode(text).S("handoff_id") == r.S("key"), "转交内容已变化，请重新预览")
	if !verify {
		return M{"bootstrap": text, "cwd": r.S("cwd")}
	}
	stat, err := os.Stat(path)
	Must(err)
	root := e.Home + "/.gemini/antigravity"
	index := root + "/conversation_summaries.db"
	Require(Regular(index), "尚未发现 Antigravity App 的本地索引")
	// Read-only WAL-aware query. The app index also contains CLI references.
	u := url.URL{Scheme: "file", Path: index}
	db, err := sql.Open("sqlite3", u.String()+"?mode=ro&_busy_timeout=1500")
	Must(err)
	defer db.Close()
	rows, err := db.Query("SELECT conversation_id,workspace_uris FROM conversation_summaries WHERE app_data_dir='antigravity' AND coalesce(source,'')!='CORTEX_TRAJECTORY_SOURCE_CLI'")
	Require(err == nil, "当前版本无法核验桌面索引，请在 App 中确认")
	defer rows.Close()
	var hits []string
	for rows.Next() {
		var id string
		var raw sql.NullString
		Must(rows.Scan(&id, &raw))
		var uris []string
		if !Valid(id) || json.Unmarshal([]byte(raw.String), &uris) != nil || len(uris) != 1 {
			continue
		}
		folder, err := url.Parse(uris[0])
		if err != nil || folder.Scheme != "file" || folder.Host != "" || Real(folder.Path) != Real(r.S("cwd")) {
			continue
		}
		base := root + "/brain/" + id + "/.system_generated/logs/"
		log := base + "transcript_full.jsonl"
		if !Regular(log) {
			log = base + "transcript.jsonl"
		}
		if !Regular(log) || !Within(log, root+"/brain") {
			continue
		}
		if appMatches(log, text, stat.ModTime()) {
			hits = append(hits, id)
		}
	}
	Must(rows.Err())
	Require(len(hits) == 1, "尚未找到唯一匹配。请在指定项目的新会话中发送完整转交内容，等待回复后再核验。")
	r.Merge(M{"id": hits[0], "state": "已核验 Antigravity App 新会话", "nativeVerified": true})
	store.Update(e, r)
	return r
}

func appMatches(path, text string, prepared time.Time) bool {
	seen, done := false, false
	err := adapters.Lines(path, func(_ int, x M) bool {
		switch x.S("type") {
		case "USER_INPUT":
			if seen || x.S("source") != "USER_EXPLICIT" || x.S("status") != "DONE" {
				return false
			}
			t, err := time.Parse(time.RFC3339Nano, x.S("created_at"))
			if err != nil || t.Before(prepared.Truncate(time.Second)) {
				return false
			}
			s := strings.TrimSpace(x.S("content"))
			if strings.HasPrefix(s, "<USER_REQUEST>") {
				body, _, ok := strings.Cut(strings.TrimPrefix(s, "<USER_REQUEST>"), "</USER_REQUEST>")
				if !ok {
					return false
				}
				s = strings.TrimSpace(body)
			}
			seen = s == text
			return seen
		case "PLANNER_RESPONSE":
			if !seen || x.S("status") != "DONE" {
				return false
			}
			done = strings.TrimSpace(x.S("content")) != "" && len(x.All("tool_calls")) == 0
			return false
		}
		return true
	})
	return err == nil && done
}
