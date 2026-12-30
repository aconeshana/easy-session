package adapters

import "testing"

func TestSingleWorkspace(t *testing.T) {
	for raw, want := range map[string]string{
		`["file:///tmp/one%20two"]`:         "/tmp/one two",
		`["file:///tmp/a","file:///tmp/a"]`: "/tmp/a",
		`["file:///tmp/a","file:///tmp/b"]`: "",
		`["file://other/tmp/a"]`:            "",
		`["ssh://remote/tmp/a"]`:            "",
		`["relative"]`:                      "",
		`[]`:                                "",
	} {
		if got := singleWorkspace(raw); got != want {
			t.Fatal(raw, got)
		}
	}
}
