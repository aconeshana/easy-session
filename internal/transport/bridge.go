package transport

import (
	"encoding/json"
	"github.com/aconeshana/easy-session/internal/adapters"
	"github.com/aconeshana/easy-session/internal/catalog"
	. "github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/migration"
	"github.com/aconeshana/easy-session/internal/recap"
	"github.com/aconeshana/easy-session/internal/store"
	"io"
	"os"
)

func Handle(e *Env, q M) (result any) {
	defer func() {
		if err := recover(); err != nil {
			msg := "无法完成操作，请检查文件、工具安装及收据"
			if f, ok := err.(Fault); ok {
				msg = f.Error()
			}
			result = M{"error": msg}
		}
	}()
	e.Job = q.S("job")
	e.Check()
	row := q.Obj("row")
	switch q.S("op") {
	case "projectSearch":
		return projectSearch(e, q)
	case "history":
		return history(e, row, q)
	case "listPreview":
		version := row.S("previewVersion")
		if version == "" || version != recap.Version(row) {
			return M{}
		}
		preview := adapters.ListPreview(row)
		if preview == nil || version != recap.Version(row) {
			return M{}
		}
		return preview
	case "library":
		lib := catalog.Library(e)
		if q.B("nativeIndex") {
			migration.MarkNative(e, lib)
		}
		return lib
	case "deleteCodexArchive":
		return migration.DeleteCodexArchive(e, q)
	case "codexOrganize":
		return migration.NativeOrganize(e, q)
	case "logs":
		return store.Logs(e)
	case "list":
		return catalog.List(e)
	case "sample":
		dir := e.Root + "/demo"
		Must(os.MkdirAll(dir, 0700))
		path := dir + "/transcript.jsonl"
		if !Regular(path) {
			adapters.WriteNew(path, []byte("{\"type\":\"USER_INPUT\",\"content\":\"Sample LIME74\"}\n{\"type\":\"PLANNER_RESPONSE\",\"content\":\"Label accepted.\"}\n"), 0600)
		}
		return M{"src": "AG App", "id": "demo", "path": path, "title": "LIME74", "cwd": dir}
	case "preview":
		v, _ := migration.Preview(e, row)
		return v
	case "recap":
		version := recap.Version(row)
		v, _ := migration.Preview(e, row)
		return recap.Run(e, q, v, version, recap.Generate)
	case "window", "checkpointRecap":
		return migration.Review(e, q)
	case "create":
		return migration.Create(e, q)
	case "batchOrganize":
		return migration.BatchOrganize(e, q)
	case "checkArchive":
		return migration.CheckArchive(e, q.S("id"))
	case "organize":
		return migration.Organize(e, q)
	case "sourcePreview":
		return migration.Source(e, q)
	case "appHandoff", "verifyApp", "retrySource", "workspace", "verifyDesk", "link", "undo", "launchPreview", "terminal":
		return migration.Manage(e, q)
	default:
		return M{"error": "未知操作"}
	}
}
func Serve(e *Env, in io.Reader, out io.Writer) {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	e.Progress = func(s string) { _ = enc.Encode(M{"progress": s}) }
	var q M
	if json.NewDecoder(in).Decode(&q) != nil {
		_ = enc.Encode(M{"error": "请求格式错误"})
		return
	}
	_ = enc.Encode(Handle(e, q))
}
