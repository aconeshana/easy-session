// Package desktop owns the native app-server lifecycle. Each connection has
// one synchronous caller. Notifications can arrive before the corresponding reply.
package desktop

import (
	"bufio"
	. "github.com/aconeshana/easy-session/internal/core"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	cmd     *exec.Cmd
	in      io.WriteCloser
	lines   chan M
	stop    chan struct{}
	pending []M
	seq     int
}

func Start(exe, cwd string, env []string) *Client {
	Require(exe != "", "找不到 Codex 入口")
	c := &Client{cmd: exec.Command(exe, "app-server"), lines: make(chan M, 32), stop: make(chan struct{})}
	c.cmd.Dir = cwd
	c.cmd.Env = env
	stdout, e := c.cmd.StdoutPipe()
	Must(e)
	c.in, e = c.cmd.StdinPipe()
	Must(e)
	Must(c.cmd.Start())
	go func() {
		defer close(c.lines)
		s := bufio.NewScanner(stdout)
		s.Buffer(make([]byte, 4096), 128<<20)
		for s.Scan() {
			x := Decode(s.Text())
			if x == nil {
				continue
			}
			select {
			case c.lines <- x:
			case <-c.stop:
				return
			}
		}
	}()
	ready := false
	defer func() {
		if !ready {
			c.Close()
		}
	}()
	c.Call("initialize", M{"clientInfo": M{"name": "sessionrelay", "version": "4"}, "capabilities": M{"experimentalApi": true}})
	c.Call("initialized", M{})
	ready = true
	return c
}
func (c *Client) Close() {
	if c.cmd == nil {
		return
	}
	cmd := c.cmd
	c.cmd = nil
	close(c.stop)
	c.in.Close()
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		cmd.Process.Kill()
		<-done
	}
}
func (c *Client) Call(method string, args M) M {
	c.seq++
	msg := M{"method": method, "params": args, "jsonrpc": "2.0"}
	if method != "initialized" {
		msg["id"] = c.seq
	}
	_, e := io.WriteString(c.in, JSON(msg)+"\n")
	Must(e)
	if method == "initialized" {
		return nil
	}
	timer := time.NewTimer(32 * time.Second)
	defer timer.Stop()
	for {
		select {
		case x := <-c.lines:
			Require(x != nil, "服务未响应，请核查收据")
			if x.S("method") != "" {
				if note(x) {
					c.pending = append(c.pending, x)
				}
				continue
			}
			if x.N("id") != c.seq {
				continue
			}
			if err := x.Obj("error"); err != nil {
				panic(Fault(method + " 错误 " + strconv.Itoa(err.N("code"))))
			}
			return x.Obj("result")
		case <-timer.C:
			panic(Fault(method + " 超时，请核查收据"))
		}
	}
}
func note(x M) bool {
	return Has(x.S("method"), "item/completed", "turn/completed") || strings.Contains(strings.ToLower(x.S("method")), "import")
}
func (c *Client) Next(end time.Time, check func()) M {
	for time.Now().Before(end) {
		check()
		if len(c.pending) > 0 {
			v := c.pending[0]
			c.pending = c.pending[1:]
			return v
		}
		select {
		case x := <-c.lines:
			Require(x != nil, "服务中断，请核查收据")
			if note(x) {
				return x
			}
		case <-time.After(250 * time.Millisecond):
		}
	}
	panic(Fault("等待超时，请核查收据"))
}
