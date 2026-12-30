package store

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"testing"
)

func TestLegacyState(t *testing.T) {
	e := New(Real(t.TempDir()))
	Must(os.MkdirAll(e.Root, 0700))
	db := DB(e.Root+"/collection.sqlite3", false)
	_, err := db.Exec("create table items(uid text primary key, bucket text, star integer, rev integer);insert into items values('Claude/demo','archive',1,7)")
	Must(err)
	Must(db.Close())
	if Tags(e)["Claude/demo"].N("rev") != 7 {
		t.Fatal("old revision")
	}
	r := Change(e, M{"uid": "Claude/demo", "rev": 7}, "restore")
	if r.N("rev") != 8 || r.N("star") != 1 {
		t.Fatal("lost star")
	}
	key := ID()
	Save(e.Root+"/"+key+"/receipt.json", M{"key": key, "existing": "preserved"})
	Update(e, Receipt(e, key).Merge(M{"listed": true}))
	if Logs(e)[0].S("existing") != "preserved" {
		t.Fail()
	}
}
func TestDuplicateWriter(t *testing.T) {
	e := New(t.TempDir())
	unlock := Lock(e.Root, "operation")
	defer unlock()
	defer func() {
		if recover() == nil {
			t.Fail()
		}
	}()
	Lock(e.Root, "operation")()
}
