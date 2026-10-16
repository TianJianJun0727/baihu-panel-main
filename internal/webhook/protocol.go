// Package webhook contains the dependency-free inbound protocol. It never executes code.
package webhook

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	TriggerType      = "webhook"
	DefaultBodyLimit = 256 << 10
	MaxBodyLimit     = 1 << 20
)

type Fault struct {
	Status  int
	Code    string
	Message string
}

func (e *Fault) Error() string                        { return e.Message }
func NewFault(status int, code, message string) error { return &Fault{status, code, message} }

var (
	ErrNotFound    = &Fault{404, "not_found", "触发入口不可用"}
	ErrConflict    = &Fault{409, "idempotency_conflict", "相同幂等键对应不同请求"}
	ErrCapacity    = &Fault{429, "capacity_exceeded", "接收容量已满，请稍后重试"}
	ErrUnavailable = &Fault{503, "unavailable", "Webhook 接收服务暂不可用"}
	ErrStale       = errors.New("stale webhook dispatch")
)

type Settings struct {
	Enabled         bool     `json:"enabled"`
	Version         int64    `json:"credential_version"`
	MaxBodyBytes    int64    `json:"max_body_bytes"`
	IdempotencyMode string   `json:"idempotency_mode"`
	HeaderAllowlist []string `json:"header_allowlist"`
	QueryAllowlist  []string `json:"query_allowlist"`
}

func (s *Settings) Validate() error {
	if s.MaxBodyBytes == 0 {
		s.MaxBodyBytes = DefaultBodyLimit
	}
	if s.MaxBodyBytes < 1 || s.MaxBodyBytes > MaxBodyLimit {
		return NewFault(400, "body_limit", "Body 上限必须介于 1 字节和 1 MiB")
	}
	if s.IdempotencyMode == "" {
		s.IdempotencyMode = "optional"
	}
	if s.IdempotencyMode != "optional" && s.IdempotencyMode != "required" {
		return NewFault(400, "idempotency_mode", "无效幂等模式")
	}
	for _, list := range [][]string{s.HeaderAllowlist, s.QueryAllowlist} {
		if len(list) > 16 {
			return NewFault(400, "allowlist_limit", "白名单最多 16 项")
		}
		for _, v := range list {
			if len(v) == 0 || len(v) > 128 || strings.ContainsAny(v, "\r\n\t ") || sensitive(v) {
				return NewFault(400, "allowlist", "白名单包含无效或敏感字段")
			}
		}
	}
	return nil
}
func ValidTrigger(t string) bool {
	return t == "" || t == "cron" || t == "baihu_startup" || t == TriggerType
}
func RandomID(n int) (string, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func NewToken() (string, string, error) {
	b := make([]byte, 32)
	if _, e := io.ReadFull(rand.Reader, b); e != nil {
		return "", "", e
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, Hash(t), nil
}
func Hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func VerifyToken(token, digest string) bool {
	if len(token) != 43 || len(digest) != 64 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(Hash(token)), []byte(digest)) == 1
}
func sensitive(s string) bool {
	s = strings.ToLower(s)
	for _, part := range []string{"authorization", "cookie", "token", "secret", "password", "signature", "api-key", "apikey", "forwarded", "referer"} {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

type Input struct {
	Method         string              `json:"method"`
	ContentType    string              `json:"content_type"`
	Body           string              `json:"-"`
	Headers        map[string][]string `json:"headers"`
	Query          map[string][]string `json:"query"`
	IdempotencyKey string              `json:"-"`
}

func ReadInput(r *http.Request, s Settings) (Input, error) {
	var in Input
	if r.Method != http.MethodPost {
		return in, NewFault(405, "method_not_allowed", "只支持 POST")
	}
	if err := s.Validate(); err != nil {
		return in, err
	}
	if len(r.URL.RawQuery) > 8192 {
		return in, NewFault(413, "query_too_large", "Query 过大")
	}
	headerSize := 0
	for k, vs := range r.Header {
		headerSize += len(k)
		for _, v := range vs {
			headerSize += len(v)
		}
	}
	if headerSize > 16384 {
		return in, NewFault(431, "headers_too_large", "Headers 过大")
	}
	if enc := r.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
		return in, NewFault(415, "encoding_not_supported", "不支持压缩请求")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, s.MaxBodyBytes+1))
	if err != nil {
		return in, NewFault(400, "body_read_failed", "读取请求体失败")
	}
	if int64(len(raw)) > s.MaxBodyBytes {
		return in, NewFault(413, "body_too_large", "请求体超过上限")
	}
	ct := r.Header.Get("Content-Type")
	if ct != "" {
		mt, _, e := mime.ParseMediaType(ct)
		if e != nil || mt != "application/json" {
			return in, NewFault(415, "media_type_not_supported", "只支持 application/json")
		}
		ct = mt
	}
	if len(raw) > 0 {
		if ct == "" {
			return in, NewFault(415, "media_type_required", "非空请求必须声明 application/json")
		}
		if !utf8.Valid(raw) || !json.Valid(raw) {
			return in, NewFault(400, "invalid_json", "请求体不是有效 UTF-8 JSON")
		}
	}
	keys := r.Header.Values("Idempotency-Key")
	key := r.Header.Get("Idempotency-Key")
	if len(keys) > 1 || len(key) > 128 {
		return in, NewFault(400, "invalid_idempotency_key", "幂等键无效")
	}
	for _, c := range key {
		if c < 33 || c > 126 {
			return in, NewFault(400, "invalid_idempotency_key", "幂等键必须为可见 ASCII 字符")
		}
	}
	if key == "" && s.IdempotencyMode == "required" {
		return in, NewFault(400, "idempotency_key_required", "必须提供 Idempotency-Key")
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return in, NewFault(400, "invalid_query", "无效 Query")
	}
	in = Input{Method: r.Method, ContentType: ct, Body: string(raw), Headers: map[string][]string{}, Query: map[string][]string{}, IdempotencyKey: key}
	for _, k := range s.HeaderAllowlist {
		if !sensitive(k) {
			if vs := r.Header.Values(k); len(vs) > 0 {
				in.Headers[strings.ToLower(k)] = append([]string(nil), vs...)
			}
		}
	}
	for _, k := range s.QueryAllowlist {
		if !sensitive(k) {
			if vs, ok := q[k]; ok {
				in.Query[k] = append([]string(nil), vs...)
			}
		}
	}
	return in, nil
}
func (in Input) Fingerprint() string {
	// JSON encoding sorts map keys; Body is a string to retain exact bytes and integer spelling.
	b, _ := json.Marshal(struct {
		Method, ContentType, Body string
		Headers, Query            map[string][]string
	}{in.Method, in.ContentType, in.Body, in.Headers, in.Query})
	return Hash(string(b))
}
func BuildURL(base, prefix, endpoint, token string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || u == nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", NewFault(503, "invalid_base_url", "BH_WEBHOOK_BASE_URL 必须是可信的 HTTP(S) 源地址，不含路径或凭证")
	}
	// Limit configured origin/prefix characters so copied shell examples cannot carry quoting.
	for _, c := range u.Host {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(".:-[]", c)) {
			return "", NewFault(503, "invalid_base_url", "无效外部源地址")
		}
	}
	for _, c := range prefix {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("/._-", c)) {
			return "", NewFault(503, "invalid_prefix", "无效 URLPrefix")
		}
	}
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix != "" && (!strings.HasPrefix(prefix, "/") || strings.ContainsAny(prefix, "?#\\%") || strings.Contains(prefix, "..") || strings.Contains(prefix, "//")) {
		return "", NewFault(503, "invalid_prefix", "无效 URLPrefix")
	}
	if !validID(endpoint) || (!validID(token) && token != "[redacted]") {
		return "", errors.New("invalid generated credential")
	}
	return strings.TrimSuffix(base, "/") + prefix + "/hooks/" + endpoint + "/" + token, nil
}
func validID(v string) bool {
	if v == "" || len(v) > 128 {
		return false
	}
	for _, c := range v {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// SafeLogURL must also be used by reverse proxy/application panic logging.
func SafeLogURL(path, query string) string {
	if i := strings.Index(path, "/hooks/"); i >= 0 {
		return path[:i] + "/hooks/[redacted]"
	}
	if strings.HasSuffix(path, "/hooks") {
		return path
	}
	if query != "" {
		return path + "?" + query
	}
	return path
}
func ReservedEnv(envs []string) error {
	for _, v := range envs {
		k, _, _ := strings.Cut(v, "=")
		if k == "BAIHU_TRIGGER_TYPE" || strings.HasPrefix(k, "BAIHU_WEBHOOK_") {
			return fmt.Errorf("reserved Webhook environment variable: %s", k)
		}
	}
	return nil
}

type Context struct {
	Version     int                 `json:"version"`
	DeliveryID  string              `json:"delivery_id"`
	ReceivedAt  int64               `json:"received_at"`
	Method      string              `json:"method"`
	ContentType string              `json:"content_type"`
	Headers     map[string][]string `json:"headers"`
	Query       map[string][]string `json:"query"`
}

func WriteContext(root string, c Context, body string) (string, []string, error) {
	if !validID(c.DeliveryID) {
		return "", nil, errors.New("invalid delivery id")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", nil, err
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", nil, errors.New("context root must be a private real directory")
	}
	if err = os.Chmod(root, 0700); err != nil {
		return "", nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(root, "run-"+c.DeliveryID+"-")
	if err != nil {
		return "", nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(dir)
		}
	}()
	c.Version = 1
	b, err := json.Marshal(c)
	if err != nil {
		return "", nil, err
	}
	if err = os.WriteFile(filepath.Join(dir, "body.bin"), []byte(body), 0600); err != nil {
		return "", nil, err
	}
	if err = os.WriteFile(filepath.Join(dir, "context.json"), b, 0600); err != nil {
		return "", nil, err
	}
	ok = true
	return dir, []string{"BAIHU_TRIGGER_TYPE=webhook", "BAIHU_WEBHOOK_DELIVERY_ID=" + c.DeliveryID, "BAIHU_WEBHOOK_BODY_FILE=" + filepath.Join(dir, "body.bin"), "BAIHU_WEBHOOK_CONTEXT_FILE=" + filepath.Join(dir, "context.json")}, nil
}

// Runtime is implemented by the persistent service and injected into Baihu's executor.
// All calls take an opaque dispatch fence; stale queue entries must never execute.
type Execution struct{ DeliveryID, DispatchToken, ContextDir string }
type Runtime interface {
	Prepare(*Execution, string, []string, string) ([]string, error)
	Finish(*Execution, string, string) error
	Defer(*Execution) error
	ResetQueued() error
}

// HookPath checks decoded URL paths before Gin can issue a trailing-slash redirect.
func HookPath(path, prefix string) (hook, valid bool) {
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix != "" && !strings.HasPrefix(path, prefix+"/") {
		return false, false
	}
	rel := strings.TrimPrefix(path, prefix)
	if rel != "/hooks" && !strings.HasPrefix(rel, "/hooks/") {
		return false, false
	}
	parts := strings.Split(rel, "/")
	return true, len(parts) == 4 && parts[0] == "" && parts[1] == "hooks" && validID(parts[2]) && validID(parts[3])
}
