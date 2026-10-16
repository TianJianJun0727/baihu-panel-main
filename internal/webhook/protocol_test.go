package webhook

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func statusOf(e error) int {
	var f *Fault
	if errors.As(e, &f) {
		return f.Status
	}
	if e != nil {
		return 500
	}
	return 200
}
func TestToken(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		token, hash, e := NewToken()
		if e != nil {
			t.Fatal(e)
		}
		if len(token) != 43 || len(hash) != 64 || !VerifyToken(token, hash) {
			t.Fatal("invalid generated token")
		}
		if seen[token] {
			t.Fatal("duplicate")
		}
		seen[token] = true
		if VerifyToken(token, Hash(token+"x")) || VerifyToken("", hash) || VerifyToken(token, "") {
			t.Fatal("invalid credential accepted")
		}
	}
}
func TestReadInput(t *testing.T) {
	tests := []struct {
		name, method, body, ct, encoding, key string
		limit                                 int64
		want                                  int
	}{
		{"object", "POST", `{"orderId":"1"}`, "application/json", "", "", 0, 200},
		{"empty", "POST", "", "", "", "", 0, 200},
		{"array", "POST", `[1,2]`, "application/json", "", "", 0, 200},
		{"large_integer", "POST", `{"id":9007199254740993}`, "application/json", "", "", 0, 200},
		{"unicode", "POST", `{"名称":"测试🚀"}`, "application/json; charset=utf-8", "", "", 0, 200},
		{"invalid_json", "POST", `{"x":`, "application/json", "", "", 0, 400},
		{"whitespace", "POST", ` `, "application/json", "", "", 0, 400},
		{"utf8", "POST", string([]byte{34, 255, 34}), "application/json", "", "", 0, 400},
		{"get", "GET", "", "", "", "", 0, 405},
		{"head", "HEAD", "", "", "", "", 0, 405},
		{"gzip", "POST", `{}`, "application/json", "gzip", "", 0, 415},
		{"no_content_type", "POST", `{}`, "", "", "", 0, 415},
		{"multipart", "POST", `{}`, "multipart/form-data", "", "", 0, 415},
		{"text", "POST", `{}`, "text/plain", "", "", 0, 415},
		{"too_big", "POST", `{"x":1}`, "application/json", "", "", 2, 413},
		{"exact_limit", "POST", `{}`, "application/json", "", "", 2, 200},
		{"long_key", "POST", `{}`, "application/json", "", strings.Repeat("x", 129), 0, 400},
		{"space_key", "POST", `{}`, "application/json", "", "bad key", 0, 400},
	}
	for _, x := range tests {
		t.Run(x.name, func(t *testing.T) {
			r := httptest.NewRequest(x.method, "/hooks/a/b", strings.NewReader(x.body))
			r.ContentLength = -1 // chunked/unknown lengths are still bounded
			r.Header.Set("Content-Type", x.ct)
			r.Header.Set("Content-Encoding", x.encoding)
			r.Header.Set("Idempotency-Key", x.key)
			in, e := ReadInput(r, Settings{MaxBodyBytes: x.limit})
			if statusOf(e) != x.want {
				t.Fatalf("got %v (%v), want %v", statusOf(e), e, x.want)
			}
			if e == nil && in.Body != x.body {
				t.Fatal("body changed")
			}
		})
	}
}
func TestIdempotencyRequiredAndDuplicates(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	if _, e := ReadInput(r, Settings{IdempotencyMode: "required"}); statusOf(e) != 400 {
		t.Fatal(e)
	}
	r.Header.Add("Idempotency-Key", "a")
	r.Header.Add("Idempotency-Key", "b")
	if _, e := ReadInput(r, Settings{}); statusOf(e) != 400 {
		t.Fatal(e)
	}
}
func TestAllowlist(t *testing.T) {
	r := httptest.NewRequest("POST", "/?order=1&order=2&secret=hush&ignore=x", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Event", "created")
	r.Header.Set("Authorization", "secret")
	in, e := ReadInput(r, Settings{HeaderAllowlist: []string{"X-Event"}, QueryAllowlist: []string{"order"}})
	if e != nil || len(in.Query["order"]) != 2 || len(in.Query) != 1 || len(in.Headers) != 1 || in.Headers["x-event"][0] != "created" {
		t.Fatalf("%+v %v", in, e)
	}
	for _, key := range []string{"Authorization", "Cookie", "x-api-key", "token", "X-Webhook-Token", "Referer"} {
		s := Settings{HeaderAllowlist: []string{key}}
		if s.Validate() == nil {
			t.Fatal("sensitive allowlist accepted", key)
		}
	}
}
func TestFingerprint(t *testing.T) {
	a := Input{Method: "POST", Body: `{"x":1}`, Headers: map[string][]string{"x": {"1"}, "y": {"2"}}, Query: map[string][]string{}}
	b := Input{Method: "POST", Body: `{"x":1}`, Headers: map[string][]string{"y": {"2"}, "x": {"1"}}, Query: map[string][]string{}}
	if a.Fingerprint() != b.Fingerprint() {
		t.Fatal("map order")
	}
	b.Body = `{ "x": 1 }`
	if a.Fingerprint() == b.Fingerprint() {
		t.Fatal("raw body must be included")
	}
	b = a
	b.Query = map[string][]string{"order": {"2"}}
	if a.Fingerprint() == b.Fingerprint() {
		t.Fatal("business query must be included")
	}
}
func TestBuildURL(t *testing.T) {
	u, e := BuildURL("https://example.test/", "/baihu/", "endpoint", "token")
	if e != nil || u != "https://example.test/baihu/hooks/endpoint/token" {
		t.Fatal(u, e)
	}
	for _, base := range []string{"//evil.test", "https://u:p@example.test", "https://example.test/path", "javascript:alert(1)", "https://example.test?token=x", "https://example.test#x", "https://example'test", "https://example.test\n"} {
		if _, e := BuildURL(base, "", "a", "b"); e == nil {
			t.Fatal(base)
		}
	}
	for _, prefix := range []string{"baihu", "/../x", "/a//b", "/x?y", "/%2e%2e/", "/baihu'x", "/baihu\n", "/hello world"} {
		if _, e := BuildURL("https://example.test", prefix, "a", "b"); e == nil {
			t.Fatal(prefix)
		}
	}
}
func TestSafeLogging(t *testing.T) {
	for _, path := range []string{"/hooks/endpoint/secret", "/baihu/hooks/id/secret", "/hooks/not-even-valid/secret/extra"} {
		v := SafeLogURL(path, "token=secret")
		if strings.Contains(v, "secret") || strings.Contains(v, "?") {
			t.Fatal(v)
		}
	}
	if SafeLogURL("/api/v1/tasks", "page=1") != "/api/v1/tasks?page=1" {
		t.Fatal("ordinary logs changed")
	}
}
func TestReservedEnv(t *testing.T) {
	for _, k := range []string{"BAIHU_TRIGGER_TYPE=x", "BAIHU_WEBHOOK_BODY_FILE=x", "BAIHU_WEBHOOK_CUSTOM=x"} {
		if ReservedEnv([]string{k}) == nil {
			t.Fatal(k)
		}
	}
	if e := ReservedEnv([]string{"PATH=/bin", "KEY=anything"}); e != nil {
		t.Fatal(e)
	}
}
func TestWriteContextIsolation(t *testing.T) {
	root := filepath.Join(t.TempDir(), "contexts")
	const count = 20
	var wg sync.WaitGroup
	dirs := make(chan string, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, e := RandomID(16)
			if e != nil {
				t.Error(e)
				return
			}
			body := `{"id":"` + id + `"}`
			dir, env, e := WriteContext(root, Context{DeliveryID: id}, body)
			if e != nil {
				t.Error(e)
				return
			}
			dirs <- dir
			if len(env) != 4 {
				t.Error("env")
			}
			b, e := os.ReadFile(filepath.Join(dir, "body.bin"))
			if e != nil || string(b) != body {
				t.Error("body mismatch")
			}
			fi, _ := os.Stat(filepath.Join(dir, "body.bin"))
			if fi.Mode().Perm() != 0600 {
				t.Error("permissions")
			}
			b, e = os.ReadFile(filepath.Join(dir, "context.json"))
			var c Context
			if e != nil || json.Unmarshal(b, &c) != nil || c.DeliveryID != id {
				t.Error("context mismatch")
			}
		}()
	}
	wg.Wait()
	close(dirs)
	seen := map[string]bool{}
	for d := range dirs {
		if seen[d] {
			t.Error("shared directory")
		}
		seen[d] = true
	}
	if len(seen) != count {
		t.Fatal(len(seen))
	}
}
func TestRejectSymlinkContextRoot(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "link")
	if e := os.Symlink(t.TempDir(), link); e != nil {
		t.Skip(e)
	}
	if _, _, e := WriteContext(link, Context{DeliveryID: "abc"}, `{}`); e == nil {
		t.Fatal("symlink accepted")
	}
}
func TestContextPathInjection(t *testing.T) {
	if _, _, e := WriteContext(t.TempDir(), Context{DeliveryID: "../../evil"}, `{}`); e == nil {
		t.Fatal("path traversal accepted")
	}
}
func TestRecovery(t *testing.T) {
	if RecoverStatus(Queued) != Pending || RecoverStatus(Running) != Interrupted {
		t.Fatal("unsafe recovery")
	}
	for _, s := range []string{Succeeded, Failed, TimedOut, Cancelled, Interrupted} {
		if RecoverStatus(s) != s || !IsTerminal(s) {
			t.Fatal(s)
		}
	}
	if IsTerminal(Pending) || IsTerminal(Queued) || IsTerminal(Running) {
		t.Fatal("active terminal")
	}
}
func TestBadReader(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Body = io.NopCloser(badReader{})
	if _, e := ReadInput(r, Settings{}); statusOf(e) != 400 {
		t.Fatal(e)
	}
}

type badReader struct{}

func (badReader) Read([]byte) (int, error) { return 0, errors.New("read failure") }
func FuzzReadInput(f *testing.F) {
	f.Add(`{"x":1}`)
	f.Add("")
	f.Add("not json")
	f.Fuzz(func(t *testing.T, b string) {
		if len(b) > 1<<20 {
			t.Skip()
		}
		r := httptest.NewRequest("POST", "/", strings.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		in, e := ReadInput(r, Settings{})
		if e == nil && in.Body != b {
			t.Fatal("bytes changed")
		}
	})
}

func TestHookPath(t *testing.T) {
	for _, c := range []struct {
		p, prefix   string
		hook, valid bool
	}{
		{"/hooks/id/token", "", true, true}, {"/baihu/hooks/id/token", "/baihu", true, true},
		{"/baihu/hooks/id/token/", "/baihu", true, false}, {"/hooks", "", true, false},
		{"/hooks/id", "", true, false}, {"/hooks/id/token/more", "", true, false},
		{"/hooks/id/to%2Fken", "", true, false}, {"/hooks/id/token", "/baihu", false, false},
		{"/api/v1/tasks", "", false, false}, {"/baihux/hooks/id/token", "/baihu", false, false},
	} {
		h, v := HookPath(c.p, c.prefix)
		if h != c.hook || v != c.valid {
			t.Fatalf("%s: %v %v", c.p, h, v)
		}
	}
}
