package desktop

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"testing"
)

func TestLegacyRoot(t *testing.T) {
	e := New(t.TempDir())
	Must(os.MkdirAll(e.Home+"/.codex", 0700))
	path := e.Home + "/.codex/.codex-global-state.sqlite"
	db := store.DB(path, false)
	key, pid := ID(), ID()
	_, err := db.Exec("create table settings(scope,key,value);")
	Must(err)
	for k, v := range map[string]M{"local-projects": {key: M{"rootPaths": []string{"/a/test"}}}, "app-server-project-id-by-legacy-project-id-by-host": {"local:" + e.Home + "/.codex": M{key: pid}}} {
		_, err = db.Exec("insert into settings values('global',?,?)", k, JSON(v))
		Must(err)
	}
	Must(db.Close())
	before := Digest(path)
	if !LegacyRoot(e, pid, "/a/test") || LegacyRoot(e, pid, "/b/test") || LegacyRoot(e, ID(), "/a/test") || before != Digest(path) {
		t.Fatal("desktop identity")
	}
}
