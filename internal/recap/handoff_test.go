package recap

import (
	. "github.com/aconeshana/easy-session/internal/core"
	"strings"
	"testing"
)

func TestHandoffScope(t *testing.T) {
	for _, engine := range []string{"Codex", "Claude", "agy"} {
		s := summaryPrompt(M{"engine": engine, "checkpoint": true}, "sample")
		for _, k := range append(append([]string{}, Fields...), "禁止调用工具", "未回答", "未验证", "不授予执行权限", "sample") {
			if !strings.Contains(s, k) {
				t.Fatal(k)
			}
		}
	}
	if strings.Contains(summaryPrompt(M{}, "sample"), "验收标准") {
		t.Fatal("changed independent summary")
	}
}
