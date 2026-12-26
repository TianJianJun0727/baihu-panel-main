package controllers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/oidc"
	"github.com/engigu/baihu-panel/internal/utils"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

type feishuStub struct {
	t                  *testing.T
	challenge, profile string
}

func (f *feishuStub) RoundTrip(r *http.Request) (*http.Response, error) {
	body := f.profile
	switch r.URL.String() {
	case "https://open.feishu.cn/open-apis/authen/v2/oauth/token":
		var data map[string]string
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&data) != nil || data["client_id"] != "cli_test" || data["client_secret"] != "test-only" || data["code"] != "ok" || data["redirect_uri"] != "http://example.com"+constant.PathAuthFeishuCallback || oauth2.S256ChallengeFromVerifier(data["code_verifier"]) != f.challenge {
			f.t.Fatal("invalid Feishu token request")
		}
		body = `{"code":0,"access_token":"test-token"}`
	case "https://open.feishu.cn/open-apis/authen/v1/user_info":
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer test-token" {
			f.t.Fatal("invalid Feishu user request")
		}
	default:
		f.t.Fatal("unexpected endpoint", r.URL)
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestFeishuFlow(t *testing.T) {
	previousDB, previousTransport := database.DB, http.DefaultTransport
	ac := setupOidcTest(t, newFakeIdP(t, "other", "subject", "", ""), false)
	stub := &feishuStub{t: t, profile: `{"code":0,"data":{"open_id":"ou_one","tenant_key":"team","name":"成员"}}`}
	http.DefaultTransport = stub
	t.Cleanup(func() {
		http.DefaultTransport = previousTransport
		db, _ := database.DB.DB()
		db.Close()
		database.DB = previousDB
	})
	settings := ac.settingsService
	set := func(k, v string) {
		t.Helper()
		if err := settings.Set(constant.SectionSecurity, k, v); err != nil {
			t.Fatal(err)
		}
	}
	set(constant.KeyFeishuAppID, "cli_test")
	set(constant.KeyFeishuSecret, "test-only")
	if oidc.LoadFeishuConfig(settings, "") != nil {
		t.Fatal("disabled provider")
	}
	set(constant.KeyFeishuEnabled, "true")
	set(constant.KeyFeishuAutoCreate, "true")
	if oidc.LoadFeishuConfig(settings, "") != nil {
		t.Fatal("automatic provisioning requires a tenant")
	}
	set(constant.KeyFeishuTenant, "team")
	set(constant.KeyFeishuAutoCreate, "false")
	router := gin.New()
	router.GET(constant.PathAuthFeishuLogin, ac.FeishuLogin)
	router.GET(constant.PathAuthFeishuCallback, ac.FeishuCallback)
	router.GET("/bind", func(c *gin.Context) { c.Set("userID", "local"); ac.StartSSOBind(c) })
	run := func(path string, token string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		location, err := url.Parse(w.Header().Get("Location"))
		if err != nil || location.Host != "accounts.feishu.cn" || location.Query().Get("code_challenge_method") != "S256" || location.Query().Get("state") == "" || location.Query().Has("client_secret") {
			t.Fatal("bad authorization URL")
		}
		stub.challenge = location.Query().Get("code_challenge")
		cb := httptest.NewRequest("GET", constant.PathAuthFeishuCallback+"?code=ok&state="+url.QueryEscape(location.Query().Get("state")), nil)
		cb.Header.Set("Referer", "https://accounts.feishu.cn/")
		for _, cookie := range w.Result().Cookies() {
			cb.AddCookie(cookie)
		}
		if token != "" {
			cb.AddCookie(&http.Cookie{Name: constant.CookieName, Value: token})
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, cb)
		if out.Code != 302 {
			t.Fatal(out.Code)
		}
		return out
	}
	login := func() *httptest.ResponseRecorder { return run(constant.PathAuthFeishuLogin, "") }
	reject := func(w *httptest.ResponseRecorder) {
		t.Helper()
		if !strings.Contains(w.Header().Get("Location"), "/login?error=") || findCookie(w, constant.CookieName) != "" {
			t.Fatal("expected login rejection")
		}
	}
	reject(login())
	set(constant.KeyFeishuAutoCreate, "true")
	valid := stub.profile
	for _, invalid := range []string{`{"code":0,"data":{"open_id":"ou_one","tenant_key":"other"}}`, `{"code":0,"data":{"tenant_key":"team"}}`, `{"code":999,"data":{"tenant_key":"team","open_id":"ou_one"}}`} {
		stub.profile = invalid
		reject(login())
	}
	stub.profile = valid
	session := findCookie(login(), constant.CookieName)
	uid, _, _, err := utils.ParseToken(session, constant.Secret)
	if err != nil {
		t.Fatal(err)
	}
	user, err := ac.userService.GetUserByID(uid)
	if err != nil || user.Role != constant.ViewerRole || user.Password != "" {
		t.Fatal("wrong initial permissions")
	}
	var binding models.UserSSOBinding
	if err := database.DB.Where("user_id = ?", uid).First(&binding).Error; err != nil {
		t.Fatal(err)
	}
	router.DELETE("/bindings/:id", func(c *gin.Context) { c.Set("userID", uid); ac.DeleteSSOBinding(c) })
	unbind := httptest.NewRecorder()
	router.ServeHTTP(unbind, httptest.NewRequest("DELETE", "/bindings/"+binding.ID, nil))
	if unbind.Code != http.StatusBadRequest || !strings.Contains(unbind.Body.String(), "联系管理员") {
		t.Fatal("passwordless account must retain its only login")
	}
	if err := database.DB.Model(user).Update("otp_enabled", true).Error; err != nil {
		t.Fatal(err)
	}
	challenge := login()
	if findCookie(challenge, ssoPendingCookie) == "" || findCookie(challenge, constant.CookieName) != "" {
		t.Fatal("OTP required")
	}
	if err := database.DB.Model(user).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	reject(login())
	var count int64
	if database.DB.Model(&models.User{}).Count(&count).Error != nil || count != 1 {
		t.Fatal("duplicate accounts")
	}
	set(constant.KeyFeishuAutoCreate, "false")
	local := models.User{ID: "local", Username: "local", Role: constant.OperatorRole, TokenVersion: 1}
	if err := database.DB.Create(&local).Error; err != nil {
		t.Fatal(err)
	}
	token, err := utils.GenerateToken(local.ID, local.Username, 1, 1, constant.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(run("/bind?type=feishu", token).Header().Get("Location"), "sso_bind_error") {
		t.Fatal("double binding")
	}
	stub.profile = strings.Replace(valid, "ou_one", "ou_two", 1)
	if !strings.Contains(run("/bind?type=feishu", token).Header().Get("Location"), "sso_bind_success") {
		t.Fatal("binding failed")
	}
	uid, _, _, err = utils.ParseToken(findCookie(login(), constant.CookieName), constant.Secret)
	if err != nil || uid != local.ID {
		t.Fatal("bound account mismatch")
	}
}
