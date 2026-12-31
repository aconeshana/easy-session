package desktop

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"path/filepath"
)

// A removed server project can remain pinned in the independent desktop registry.
func LegacyRoot(e *Env, pid, cwd string) (found bool) {
	defer func() {
		if recover() != nil {
			found = false
		}
	}()
	path := e.Home + "/.codex/.codex-global-state.sqlite"
	if !Regular(path) || !Valid(pid) || !filepath.IsAbs(cwd) {
		return false
	}
	db := store.DB(path, true)
	defer db.Close()
	get := func(key string) M {
		var s string
		Must(db.QueryRow("select value from settings where scope='global' and key=?", key).Scan(&s))
		return Decode(s)
	}
	mapping := get("app-server-project-id-by-legacy-project-id-by-host").Obj("local:" + e.Home + "/.codex")
	for id, v := range get("local-projects") {
		if mapping.S(id) != pid {
			continue
		}
		roots, _ := Obj(v)["rootPaths"].([]any)
		for _, p := range roots {
			if p == cwd {
				return true
			}
		}
	}
	return false
}
