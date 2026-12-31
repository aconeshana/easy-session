package store

import (
	"database/sql"
	. "github.com/aconeshana/easy-session/internal/core"
	_ "github.com/mattn/go-sqlite3"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"syscall"
)

func Save(path string, v M) {
	dir := filepath.Dir(path)
	Must(os.MkdirAll(dir, 0700))
	f, e := os.CreateTemp(dir, ".pending-")
	Must(e)
	defer os.Remove(f.Name())
	defer f.Close()
	_, e = f.WriteString(JSON(v))
	Must(e)
	Must(f.Sync())
	Must(f.Close())
	Must(os.Rename(f.Name(), path))
}
func Read(path string) M {
	if !Regular(path) {
		return nil
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil
	}
	return Decode(string(b))
}
func Lock(root, key string) func() {
	Must(os.MkdirAll(root, 0700))
	f, e := os.OpenFile(root+"/"+Hash(key)+".lock", os.O_CREATE|os.O_RDWR, 0600)
	Must(e)
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		panic(Fault("同一任务正在运行"))
	}
	return func() { f.Close() }
}
func Folder(env *Env, key string) string {
	d := env.Root + "/" + CheckID(key)
	Require(Real(d) != "" && filepath.Dir(Real(d)) == Real(env.Root) && filepath.Base(Real(d)) == key, "收据目录无效")
	return d
}
func Receipt(env *Env, key string) M {
	r := Read(Folder(env, key) + "/receipt.json")
	Require(r.S("key") == key, "无效收据")
	return r
}
func Update(env *Env, r M) { Save(Folder(env, r.S("key"))+"/receipt.json", r) }
func Logs(env *Env) []M {
	out := []M{}
	// Preserve v3 directory traversal order for receipts with equal minute stamps.
	dir, err := os.Open(env.Root)
	if os.IsNotExist(err) {
		return out
	}
	Must(err)
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	Must(err)
	for _, e := range entries {
		if !e.IsDir() || !Valid(e.Name()) {
			continue
		}
		r := Read(env.Root + "/" + e.Name() + "/receipt.json")
		if r.S("key") == e.Name() {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].S("date") > out[j].S("date") })
	return out
}
func DB(path string, readonly bool) *sql.DB {
	u := url.URL{Scheme: "file", Path: path}
	params := "?_busy_timeout=3000&_txlock=immediate"
	if readonly {
		params = "?immutable=1&mode=ro"
	}
	d, e := sql.Open("sqlite3", u.String()+params)
	Must(e)
	d.SetMaxOpenConns(1)
	return d
}
func collection(env *Env) *sql.DB {
	Must(os.MkdirAll(env.Root, 0700))
	db := DB(env.Root+"/collection.sqlite3", false)
	_, e := db.Exec("create table if not exists items(uid text primary key, bucket text, star integer, rev integer)")
	Must(e)
	return db
}
func Tags(env *Env) map[string]M {
	d := collection(env)
	defer d.Close()
	rs, e := d.Query("select uid,bucket,star,rev from items")
	Must(e)
	defer rs.Close()
	out := map[string]M{}
	for rs.Next() {
		var k, b string
		var s, v int
		Must(rs.Scan(&k, &b, &s, &v))
		out[k] = M{"bucket": b, "star": s, "rev": v}
	}
	Must(rs.Err())
	return out
}
func Change(env *Env, r M, action string) M {
	d := collection(env)
	defer d.Close()
	tx, e := d.Begin()
	Must(e)
	defer tx.Rollback()
	out := change(tx, r, action)
	Must(tx.Commit())
	return out
}

// Batch changes only local collection tags. A stale row rolls back the whole selection.
func Batch(env *Env, rows []M, action string) {
	Require(len(rows) > 0 && Has(action, "trash", "dismiss"), "批量操作不可用")
	d := collection(env)
	defer d.Close()
	tx, err := d.Begin()
	Must(err)
	defer tx.Rollback()
	for _, r := range rows {
		env.Check()
		change(tx, M{}.Merge(r), action)
	}
	Must(tx.Commit())
}

func change(tx *sql.Tx, r M, action string) M {
	k := r.S("uid")
	b := "active"
	s, v := 0, 0
	e := tx.QueryRow("select bucket,star,rev from items where uid=?", k).Scan(&b, &s, &v)
	if e != sql.ErrNoRows {
		Must(e)
	}
	Require(v == r.N("rev"), "状态已更改，请刷新")
	switch {
	case action == "syncClaude" && b == "trash" && r.B("moveClaude"):
	case action == "star":
		s = 1 - s
	case action == "restore" && b != "active":
		b = "active"
	case action == "dismiss" && b == "trash":
		b = "dismissed"
		s = 0
	case action == "trash" && Has(b, "active", "archive"):
		b = "trash"
	default:
		panic(Fault("操作不可用"))
	}
	_, e = tx.Exec("insert or replace into items values(?,?,?,?)", k, b, s, v+1)
	Must(e)
	return r.Merge(M{"bucket": b, "star": s, "rev": v + 1})
}
