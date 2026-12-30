package recap

import (
	"bufio"
	. "github.com/aconeshana/easy-session/internal/core"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// agyReview always creates a separate session. No project, MCP servers,
// terminal/file client capabilities or permission grants are offered.
func agyReview(e *Env, dir, prompt string) M {
	c := exec.Command(e.Bin+"/agy", "acp", "--sandbox", "--disable-telemetry", "--include-default-customizations=false", "--process-per-session")
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := c.StdinPipe()
	Must(err)
	out, err := c.StdoutPipe()
	Must(err)
	Require(c.Start() == nil, "无法启动 agy ACP，请检查本机安装")
	stop := make(chan struct{})
	defer func() { close(stop); in.Close(); syscall.Kill(-c.Process.Pid, syscall.SIGKILL); c.Wait() }()
	ch := make(chan M)
	go func() {
		defer close(ch)
		scanner := bufio.NewScanner(out)
		scanner.Buffer(make([]byte, 4096), 2<<20)
		for scanner.Scan() {
			select {
			case ch <- Decode(scanner.Text()):
			case <-stop:
				return
			}
		}
	}()
	until := time.After(100 * time.Second)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var sid string
	var answer strings.Builder
	call := func(id int, method string, p M) M {
		_, err := in.Write([]byte(JSON(M{"jsonrpc": "2.0", "id": id, "method": method, "params": p}) + "\n"))
		Must(err)
		for {
			e.Check()
			select {
			case <-until:
				panic(Fault("agy 摘要超时"))
			case <-tick.C:
			case x, ok := <-ch:
				Require(ok && x != nil, "agy ACP 未返回有效数据")
				if x.S("method") != "" {
					Require(x["id"] == nil, "拒绝 agy 工具或权限请求，已中止")
					if x.S("method") != "session/update" {
						continue
					}
					params := x.Obj("params")
					if sid == "" || params.S("sessionId") != sid {
						continue
					}
					u := params.Obj("update")
					switch u.S("sessionUpdate") {
					case "tool_call", "tool_call_update":
						panic(Fault("摘要尝试使用工具，已中止"))
					case "agent_message_chunk":
						answer.WriteString(u.Obj("content").S("text"))
						Require(answer.Len() <= 32768, "摘要过长")
					}
				} else if x.N("id") == id {
					Require(x["error"] == nil, "agy 请求失败，请检查登录和额度")
					return x.Obj("result")
				}
			}
		}
	}
	Require(call(1, "initialize", M{"protocolVersion": 1, "clientCapabilities": M{}}).N("protocolVersion") == 1, "不兼容的 ACP")
	sid = call(2, "session/new", M{"cwd": Real(dir), "mcpServers": []any{}}).S("sessionId")
	Require(sid != "", "未创建摘要会话")
	res := call(3, "session/prompt", M{"sessionId": sid, "prompt": []M{{"type": "text", "text": prompt}}})
	Require(res.S("stopReason") == "end_turn", "摘要未完成")
	return DecodeFields(answer.String())
}
