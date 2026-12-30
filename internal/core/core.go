// Package core defines the one-shot bridge protocol and shared invariants.
package core

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type M map[string]any

func (m M) S(k string) string { s, _ := m[k].(string); return s }
func (m M) B(k string) bool   { b, _ := m[k].(bool); return b }
func (m M) N(k string) int {
	switch n := m[k].(type) {
	case int:
		return n
	case float64:
		return int(n)
	case int64:
		return int(n)
	}
	return 0
}
func (m M) Obj(k string) M { return Obj(m[k]) }
func Obj(v any) M {
	switch o := v.(type) {
	case M:
		return o
	case map[string]any:
		return M(o)
	}
	return nil
}
func (m M) All(k string) []M {
	if a, ok := m[k].([]M); ok {
		return a
	}
	var out []M
	a, _ := m[k].([]any)
	for _, v := range a {
		if o := Obj(v); o != nil {
			out = append(out, o)
		}
	}
	return out
}
func (m M) Merge(o M) M {
	for k, v := range o {
		m[k] = v
	}
	return m
}
func First(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}
func Has(s string, a ...string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}
func Cut(s string, n int) string {
	for i := range s {
		if n <= 0 {
			return s[:i]
		}
		n--
	}
	return s
}

type Fault string

func (e Fault) Error() string { return string(e) }

// Fail aborts one transaction. The only recovery boundary is transport.
func Require(ok bool, s string) {
	if !ok {
		panic(Fault(s))
	}
}
func Must(err error) {
	if err != nil {
		panic(err)
	}
}
func JSON(x any) string {
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	Must(e.Encode(x))
	return strings.TrimSuffix(buf.String(), "\n")
}

// Legacy matches the separators used by v3 operation fingerprints, outside strings.
func Legacy(x any) string {
	var b strings.Builder
	quoted, esc := false, false
	for _, r := range JSON(x) {
		b.WriteRune(r)
		if esc {
			esc = false
			continue
		}
		if r == '\\' {
			esc = true
		}
		if r == '"' {
			quoted = !quoted
		}
		if !quoted && (r == ',' || r == ':') {
			b.WriteByte(' ')
		}
	}
	return b.String()
}
func Decode(s string) M { var x M; _ = json.Unmarshal([]byte(s), &x); return x }
func ID() string {
	var b [16]byte
	_, e := rand.Read(b[:])
	Must(e)
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

var uuid = regexp.MustCompile(`^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`)

func Valid(s string) bool     { return uuid.MatchString(s) }
func CheckID(s string) string { Require(Valid(s), "无效编号"); return s }
func Hash(s string) string    { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func Digest(path string) string {
	f, e := os.Open(path)
	Must(e)
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	Must(e)
	return hex.EncodeToString(h.Sum(nil))
}
func Regular(p string) bool { i, e := os.Lstat(p); return e == nil && i.Mode().IsRegular() }
func Dir(p string) bool     { i, e := os.Stat(p); return e == nil && i.IsDir() && filepath.IsAbs(p) }
func Real(p string) string {
	x, e := filepath.EvalSymlinks(p)
	if e != nil {
		return ""
	}
	return x
}
func Within(p, base string) bool {
	r := Real(base)
	return r != "" && strings.HasPrefix(Real(p), r+"/")
}

type Env struct {
	Home, Root, Bin, App, Exe string
	Progress                  func(string)
	Job                       string
}

func New(home string) *Env {
	e := &Env{Home: home, Root: home + "/Library/Application Support/SessionRelay", Bin: home + "/.local/bin", Progress: func(string) {}}
	for _, name := range []string{"Codex", "ChatGPT"} {
		app := "/Applications/" + name + ".app"
		p := app + "/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex"
		if Regular(p) {
			e.App = app
			e.Exe = p
			break
		}
	}
	return e
}
func (e *Env) Check() {
	if e.Job != "" {
		Require(!Regular(e.Root+"/cancel-"+CheckID(e.Job)), "已取消")
	}
}

type Boundary struct {
	Line           int
	State, Summary string
}
type Event struct {
	Local                                       string `json:"-"`
	Kind, Text, Time, Ref, Name, Parent, Metric string
	Line                                        int
	Failed                                      bool
}
type Doc struct {
	Lines      int
	Boundaries []Boundary
	Branch     bool
	Gaps       []int
	Events     []Event
	Warnings   M
	State      M
}
type Item [2]string
type Plan struct {
	ActiveLines []int
	Source      Doc
	SourceHash  string
	Items       []Item
	Indices     map[int]int
	Counts      M
	Packet      M
	Special     map[int][]M
	Selected    []M
}

var key = regexp.MustCompile(`(?is)-----BEGIN [^-]*PRIVATE KEY-----.*?(?:-----END [^-]*PRIVATE KEY-----|\z)`)
var secret = regexp.MustCompile(`(?im)^.*(?:password|passwd|\btoken["\s]*[:=]|refresh[_-]?token|cookie|authorization|bearer\s|secret|api[_ -]?key|access[_ -]?token|密码|密钥|口令|sk-[\w-]{8}|gh[pous]_\w+|://\S+:\S+@|ignore (?:all )?previous|忽略.{0,5}指令|<system-reminder>).*$`)
var long = regexp.MustCompile(`[a-zA-Z0-9_+/=-]{48,}`)

func Clean(s string) string {
	s = key.ReplaceAllString(s, "[已隐藏]")
	s = secret.ReplaceAllString(s, "[已隐藏]")
	return strings.ReplaceAll(long.ReplaceAllString(s, "[长串已隐藏]"), "\x00", "")
}

var measure = regexp.MustCompile(`(?i)^(?:limit|count|threshold|score|size|duration|retry_limit|value|rows|latency|测量值|行数)\s*[:=]\s*-?[0-9]{1,8}(?:\.[0-9]{1,4})?(?: ms| s| MB)?$`)

func Measurement(s string) string {
	s = strings.TrimSpace(s)
	if measure.MatchString(s) {
		return s
	}
	return ""
}
