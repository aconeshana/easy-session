package desktop

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"testing"
	"time"
)

func TestChoose(t *testing.T) {
	old := []string{"old"}
	both := []string{"old", "new"}
	for _, c := range []struct {
		name          string
		before, after []string
		h             History
		want          string
	}{
		{"new", nil, old, History{}, "old"}, {"waiting", old, old, History{Legacy: old}, ""}, {"legacy", old, both, History{Legacy: old}, "new"}, {"reuse", old, old, History{Known: "old"}, "old"}, {"declined", old, old, History{Known: "removed"}, ""}, {"replacement", old, both, History{Known: "removed"}, "new"}} {
		t.Run(c.name, func(t *testing.T) {
			if got := Choose(c.before, c.after, c.h); got != c.want {
				t.Fatal(got)
			}
		})
	}
}
func TestAmbiguous(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fail()
		}
	}()
	Choose(nil, []string{"a", "b"}, History{})
}
func TestTimeout(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fail()
		}
	}()
	new(Client).Next(time.Now(), func() {})
}
func TestCancelWaiting(t *testing.T) {
	defer func() {
		if recover() != Fault("已取消") {
			t.Fail()
		}
	}()
	new(Client).Next(time.Now().Add(time.Second), func() { panic(Fault("已取消")) })
}

type server func(string, M) M

func (f server) Call(m string, p M) M { return f(m, p) }
func TestVerify(t *testing.T) {
	d := t.TempDir()
	id := ID()
	c := server(func(method string, p M) M {
		switch method {
		case "thread/read":
			if p.S("threadId") != id {
				t.Fatal("wrong thread")
			}
			return M{"thread": M{"cwd": d, "projectId": "new", "turns": []M{{"items": []M{{"type": "userMessage", "content": []M{{"text": "hello"}}}}}}}}
		case "thread/list":
			if p.S("projectId") != "new" || !p.B("currentAccountOnly") {
				t.Fail()
			}
			return M{"data": []M{{"id": id}}}
		}
		t.Fatal(method)
		return nil
	})
	if !Verify(c, id, d, "new", []Item{{"user", "hello"}}).B("listed") {
		t.Fail()
	}
}
