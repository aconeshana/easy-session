package desktop

import (
	"bytes"
	. "github.com/aconeshana/easy-session/internal/core"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"
)

func millis(s string) int64 {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Unix() <= 0 {
		return 0
	}
	return t.UnixMilli()
}

// Rollout timestamps describe serialization. Event times only come from
// the transcript. An Agy step creation time is not a command duration.
func renderTrace(id, cwd string, items []Item, tools map[int][]M, stamps map[int]M) ([]byte, []M) {
	var out bytes.Buffer
	var expected []M
	fallback := time.Now().UTC().Format(time.RFC3339Nano)
	at := fallback
	ordinal := 0
	write := func(kind string, b M) {
		ordinal++
		out.WriteString(JSON(M{"timestamp": at, "ordinal": ordinal, "type": kind, "payload": b}) + "\n")
	}
	boundary := func(at int) {
		b := stamps[at].Obj("compactBefore")
		if b == nil {
			return
		}
		summary := b.S("summary")
		Require(strings.TrimSpace(summary) != "", "空白压缩边界")
		text := summary
		write("compacted", M{"message": summary, "replacement_history": []M{{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": text}}}}})
	}
	uri := (&url.URL{Scheme: "file", Path: cwd}).String()
	for i := 0; i < len(items); {
		j := i + 1
		for j < len(items) && items[j][0] != "user" {
			j++
		}
		at = fallback
		if millis(stamps[i].S("time")) > 0 {
			at = stamps[i].S("time")
		}
		boundary(i)
		turn := ID()
		start, end := millis(stamps[i].S("time")), millis(stamps[j-1].S("time"))
		begin := M{"type": "task_started", "turn_id": turn, "collaboration_mode_kind": "default"}
		done := M{"type": "task_complete", "turn_id": turn}
		if start > 0 {
			begin["started_at"] = start / 1000
			done["started_at"] = start / 1000
		}
		// Only measure the observed user-to-final-message interval.
		if start > 0 && end >= start && stamps[i].N("round") == stamps[j-1].N("round") && stamps[j-1].B("final") && len(tools[j-1]) == 0 {
			done["completed_at"] = end / 1000
			done["duration_ms"] = end - start
		}
		expected = append(expected, done)
		write("event_msg", begin)
		emit := func(item M, ts, finish int64) {
			rec := M{"type": "item_completed", "thread_id": id, "turn_id": turn, "item": item}
			if ts > 0 {
				rec["started_at_ms"] = ts
			}
			if finish > 0 && finish >= ts {
				rec["completed_at_ms"] = finish
			}
			write("event_msg", rec)
		}
		for ; i < j; i++ {
			at = fallback
			if millis(stamps[i].S("time")) > 0 {
				at = stamps[i].S("time")
			}
			role, text := items[i][0], items[i][1]
			if role != "user" {
				boundary(i)
			}
			message := M{"type": "message", "role": role}
			item := M{"id": ID()}
			typ := "input_text"
			if role == "user" {
				item.Merge(M{"type": "UserMessage", "content": []M{{"type": "text", "text": text, "text_elements": []M{}}}})
			} else {
				typ = "output_text"
				phase := "commentary"
				if i == j-1 && len(tools[i]) == 0 {
					phase = "final_answer"
				}
				item.Merge(M{"type": "AgentMessage", "content": []M{{"type": "Text", "text": text}}, "phase": phase})
				message["phase"] = phase
			}
			message["content"] = []M{{"type": typ, "text": text}}
			response := func(b M) {
				if !stamps[i].B("displayOnly") {
					write("response_item", b)
				}
			}
			response(message)
			emit(item, millis(stamps[i].S("time")), 0)
			for _, v := range tools[i] {
				ref := First(v.S("nativeID"), "call_"+strings.ReplaceAll(ID(), "-", ""))
				action := v.Obj("action")
				result := First(v.S("value"), "[历史结果正文省略]")
				output := JSON(M{"status": v.S("traceStatus"), "exit_code": v["exit"], "result": result})
				if !v.B("historyOnly") {
					response(M{"type": "function_call", "name": v.S("name"), "arguments": JSON(action), "call_id": ref})
				}
				cmd := M{"type": "CommandExecution", "id": ref, "command": []string{action.S("cmd")}, "cwd": uri, "parsed_cmd": []M{action}, "source": "agent", "status": v.S("traceStatus"), "aggregated_output": First(v.S("displayOutput"), result), "exit_code": v["exit"], "duration": nil}
				ts, finish := millis(v.S("started")), millis(v.S("completed"))
				if ts > 0 && finish >= ts {
					cmd["duration"] = M{"secs": (finish - ts) / 1000, "nanos": (finish - ts) % 1000 * 1000000}
				}
				emit(cmd, millis(First(v.S("started"), v.S("time"))), finish)
				if !v.B("historyOnly") {
					response(M{"type": "function_call_output", "call_id": ref, "output": output})
				}
				expected = append(expected, cmd)
			}
		}
		write("event_msg", done)
	}
	boundary(len(items))
	return out.Bytes(), expected
}

// Only append to the server's just-created, empty paginated thread after
// its writer has exited. Never replace or migrate an existing rollout.
func appendTrace(home, path, id string, body []byte) {
	Require(Regular(path) && Within(path, home+"/.codex/sessions") && strings.HasSuffix(path, "-"+CheckID(id)+".jsonl"), "新会话路径异常")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|syscall.O_NOFOLLOW, 0)
	Must(err)
	defer f.Close()
	Must(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
	stat, err := f.Stat()
	Must(err)
	Require(stat.Size() > 0 && stat.Size() < 8<<20 && stat.Sys().(*syscall.Stat_t).Nlink == 1, "新会话文件异常")
	data := make([]byte, stat.Size())
	_, err = f.ReadAt(data, 0)
	Must(err)
	m := Decode(string(data))
	Require(bytes.Count(data, []byte("\n")) == 1 && data[len(data)-1] == '\n' && m.S("type") == "session_meta" && m.N("ordinal") == 0 && m.Obj("payload").S("id") == id && m.Obj("payload").S("history_mode") == "paginated", "目标不是空白分页会话，已停止")
	now, err := f.Stat()
	Must(err)
	Require(now.Size() == stat.Size(), "新会话已变化")
	_, err = f.Write(body)
	Must(err)
	Must(f.Sync())
}
func Trace(e *Env, cwd, title, pid string, items []Item, p *Plan, update func(M)) {
	var id, path string
	func() {
		c := Start(e.Exe, e.Home, nil)
		defer c.Close()
		params := M{"cwd": cwd, "historyMode": "paginated"}
		if pid != "" {
			params["projectId"] = pid
		}
		t := c.Call("thread/start", params).Obj("thread")
		id, path = CheckID(t.S("id")), t.S("path")
		update(M{"id": id, "path": path, "traceVersion": 1})
		// Persist the empty paginated rollout before closing its writer.
		c.Call("thread/name/set", M{"threadId": id, "name": title})
	}()
	stamps, _ := p.Packet["traceTimes"].(map[int]M)
	body, want := renderTrace(id, cwd, items, p.Special, stamps)
	appendTrace(e.Home, path, id, body)
	// Resume hydrates the paginated projection locally. No turn/start.
	func() {
		c := Start(e.Exe, e.Home, nil)
		defer c.Close()
		c.Call("thread/resume", M{"threadId": id})
	}()
	c := Start(e.Exe, e.Home, nil)
	defer c.Close()
	verified := Verify(c, id, cwd, pid, items)
	thread := c.Call("thread/read", M{"threadId": id, "includeTurns": true}).Obj("thread")
	Require(thread.S("name") == title && (pid == "" || listedThread(c, id, pid).S("name") == title), "原生会话标题回读不一致，请核查收据")
	turns := thread.All("turns")
	checkTrace(turns, want)
	update(verified)
}

// The rollout and app-server use different spellings for this one action.
// Unknown is a concrete redacted command, never a fallback for new variants.
func sameAction(projected, actual string) bool {
	switch projected {
	case "list_files":
		return actual == "listFiles" || actual == "list_files"
	case "read", "search", "unknown":
		return actual == projected
	default:
		return false
	}
}

func checkTrace(turns, want []M) {
	const bad = "原生工具轨迹回读不一致，请核查收据"
	for _, turn := range turns {
		Require(len(want) > 0 && want[0].S("turn_id") == turn.S("id") && JSON(want[0]["duration_ms"]) == JSON(turn["durationMs"]), bad)
		want = want[1:]
		for _, x := range turn.All("items") {
			if Has(x.S("type"), "agentMessage", "userMessage") {
				continue
			}
			a := x.All("commandActions")
			Require(x.S("type") == "commandExecution" && len(want) > 0 && len(a) == 1, bad)
			cmd := want[0]
			parsed := cmd.All("parsed_cmd")
			Require(len(parsed) == 1 && sameAction(parsed[0].S("type"), a[0].S("type")), bad)
			Require(cmd.S("id") != "" && x.S("id") == cmd.S("id") && Has(cmd.S("status"), "completed", "failed") && x.S("status") == cmd.S("status"), bad)
			Require(x.S("aggregatedOutput") == cmd.S("aggregated_output") && JSON(x["exitCode"]) == JSON(cmd["exit_code"]), bad)
			want = want[1:]
		}
	}
	Require(len(want) == 0, bad)
}
