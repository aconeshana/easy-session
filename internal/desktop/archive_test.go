package desktop

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"testing"
)

func TestRemoveEmptySafety(t *testing.T) {
	for _, mode := range []string{"foreign", "race", "cwd", "page", "cycle", "missing", "recent", "duplicate", "multi"} {
		t.Run(mode, func(t *testing.T) {
			d := Real(t.TempDir())
			p := M{"id": "p", "roots": []M{{"path": d}}}
			n := 0
			c := server(func(m string, q M) M {
				switch m {
				case "project/list":
					if mode == "duplicate" {
						return M{"data": []M{p, p}}
					}
					return M{"data": []M{p}}
				case "project/read":
					if mode == "recent" {
						p["recencyAt"] = 1
					}
					if mode == "multi" {
						p["roots"] = []M{{"path": d}, {"path": d + "/other"}}
					}
					return M{"project": p}
				case "thread/list":
					if q.B("archived") {
						n++
						items := []M{{"id": "a", "cwd": d, "projectId": "p"}}
						if mode == "foreign" || mode == "race" && n > 1 {
							items = append(items, M{"id": "b", "cwd": d, "projectId": "p"})
						}
						return M{"data": items}
					}
					if mode == "missing" {
						return M{}
					}
					if mode == "cycle" || mode == "page" && q.S("cursor") == "" {
						return M{"nextCursor": "again", "data": []M{}}
					}
					if mode == "cwd" && q.S("cwd") == d || mode == "page" && q.S("cursor") != "" {
						return M{"data": []M{{"id": "live"}}}
					}
					return M{"data": []M{}}
				default:
					t.Fatal(m)
					return nil
				}
			})
			got := RemoveEmpty(c, M{"desktop": true, "workspaceRequested": true, "id": "a", "cwd": d, "projectID": "p"}, map[string]bool{"a": true}, func(M) {})
			if got != "kept" && got != "busy" {
				t.Fatal(got)
			}
		})
	}
}
