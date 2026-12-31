package adapters

import (
	"runtime"
	"testing"
)

func TestSingleWorkspace(t *testing.T) {
	if runtime.GOOS == "darwin" {
		for _, raw := range []string{`["file:///var/folders/T/x","file:///private/var/folders/T/x"]`, `["/private/var/folders/T/x","/var/folders/T/x"]`} {
			if singleWorkspace(raw) != "/private/var/folders/T/x" {
				t.Fatal(raw)
			}
		}
	}
	for raw, want := range map[string]string{
		`["file:///tmp/one%20two"]`:                 "/tmp/one two",
		`["file:///tmp/a","file:///tmp/a"]`:         "/tmp/a",
		`["file:///tmp/a","file:///tmp/b"]`:         "",
		`["file://other/tmp/a"]`:                    "",
		`["ssh://remote/tmp/a"]`:                    "",
		`["/var/../other","/private/var/../other"]`: "",
		`["/var/x","/private/var/y"]`:               "",
		`["relative"]`:                              "",
		`[]`:                                        "",
	} {
		if got := singleWorkspace(raw); got != want {
			t.Fatal(raw, got)
		}
	}
}
