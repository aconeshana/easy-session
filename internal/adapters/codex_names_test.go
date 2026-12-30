package adapters

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"os"
	"testing"
)

func TestCodexExplicitNames(t *testing.T) {
	env := New(t.TempDir())
	root := env.Home + "/.codex"
	Must(os.MkdirAll(root+"/sessions", 0700))
	first, second := ID(), ID()
	for _, id := range []string{first, second} {
		Must(os.WriteFile(root+"/sessions/rollout-"+id+".jsonl", []byte("{}\n"), 0600))
	}
	index := ""
	for _, x := range []M{{"id": first, "thread_name": "old"}, {"id": second, "thread_name": "old"}, {"id": first, "thread_name": "manual rename"}, {"id": second, "thread_name": nil}, {"id": first, "thread_name": 42}} {
		index += JSON(x) + "\n"
	}
	Must(os.WriteFile(root+"/session_index.jsonl", []byte(index+"{"), 0600))
	got := map[string]string{}
	discoverCodex(env, func(_, _, id, _, name string) { got[id] = name })
	if len(got) != 2 || got[first] != "manual rename" || got[second] != "" {
		t.Fatal(got)
	}
}
