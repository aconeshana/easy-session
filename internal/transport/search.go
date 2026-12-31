package transport

import (
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/catalog"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/recap"
	"path/filepath"
	"strings"
)

// The caller supplies only the visible project's prefiltered catalog snapshot.
func projectSearch(e *Env, q M) M {
	src, cwd := q.S("src"), q.S("cwd")
	needle := strings.ToLower(strings.TrimSpace(q.S("query")))
	hits := M{}
	skipped := 0
	var multi map[string]string
	if cwd == "" && needle != "" {
		multi = catalog.MultiMembers(e, src, q.S("scopeKey"))
	}
	if needle != "" && (filepath.IsAbs(cwd) || len(multi) > 0) {
		for _, r := range q.All("rows") {
			e.Check()
			if (cwd == "" && multi[r.S("uid")] != r.S("path")) || r.S("src") != src || r.S("cwd") != cwd || r.S("bucket") != "active" || r.B("native") || r.S("uid") != src+"/"+r.S("id") {
				continue
			}
			v := r.S("previewVersion")
			if v == "" || recap.Version(r) != v {
				skipped++
				continue
			}
			text, ok := adapters.SearchChat(r, needle, e.Check)
			if !ok || recap.Version(r) != v {
				skipped++
				continue
			}
			if text != "" {
				hits[r.S("uid")] = text
			}
		}
	}
	return M{"hits": hits, "skipped": skipped}
}
