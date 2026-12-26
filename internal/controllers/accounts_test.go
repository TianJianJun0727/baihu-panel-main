package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/middleware"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/oidc"
	"github.com/engigu/baihu-panel/internal/services"
	"github.com/engigu/baihu-panel/internal/utils"
	"github.com/gin-gonic/gin"
)

func TestSharedRoles(t *testing.T) {
	ac, admin := setupSSOBindingTestDB(t)
	if err := database.DB.AutoMigrate(&models.OperationLog{}); err != nil {
		t.Fatal(err)
	}
	svc := services.NewUserService()
	op := svc.CreateUser("editor", "editorpass", "", constant.OperatorRole)
	reader := svc.CreateUser("reader", "readerpass", "", constant.ViewerRole)
	router := gin.New()
	root := router.Group("/panel/api/v1", middleware.AuthRequired(), middleware.AuditOperations("/panel/api/v1"))
	root.GET("/accounts", middleware.AdminRequired(), ac.ListAccounts)
	root.PUT("/accounts/:id", middleware.AdminRequired(), ac.UpdateAccount)
	shared := root.Group("", middleware.SharedAccess(root.BasePath()))
	ok := func(c *gin.Context) { utils.SuccessMsg(c, "ok") }
	shared.GET("/tasks", ok)
	shared.POST("/tasks", ok)
	shared.POST("/execute/task/:id", ok)
	shared.GET("/settings/:section", ok)
	shared.GET("/logs/:id", ok)
	shared.GET("/env", ok)
	call := func(user *models.User, method, path, body string, want int) string {
		t.Helper()
		token, err := utils.GenerateToken(user.ID, user.Username, user.TokenVersion, 1, constant.Secret)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/panel/api/v1"+path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: constant.CookieName, Value: token})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s %s: got %d want %d", user.Role, method, path, w.Code, want)
		}
		return w.Body.String()
	}
	for _, u := range []*models.User{op, reader} {
		call(u, "GET", "/tasks", "", 200)
		call(u, "GET", "/logs/1", "", 200)
		call(u, "GET", "/accounts", "", 403)
		call(u, "GET", "/settings/security", "", 403)
	}
	call(op, "POST", "/tasks", "", 200)
	call(op, "GET", "/env", "", 200)
	call(reader, "GET", "/env", "", 403)
	call(reader, "POST", "/execute/task/t1", "", 403)
	if data := call(admin, "GET", "/accounts", "", 200); strings.Contains(data, "password") || strings.Contains(data, "otp_secret") {
		t.Fatal("credential fields exposed")
	}
	call(admin, "PUT", "/accounts/"+admin.ID, `{"role":"viewer","disabled":true}`, 400)
	call(admin, "PUT", "/accounts/"+op.ID, `{"role":"viewer","disabled":false}`, 200)
	call(op, "GET", "/tasks", "", 401)
	var event models.OperationLog
	if err := database.DB.Where("user_id = ? AND status = ? AND target = ?", reader.ID, 403, "t1").First(&event).Error; err != nil {
		t.Fatal(err)
	}
}

func TestMemberIdentityRequiresBinding(t *testing.T) {
	_, admin := setupSSOBindingTestDB(t)
	svc := services.NewUserService()
	cfg := &oidc.Config{Type: constant.SSOTypeOIDC}
	claims := &oidc.Claims{Sub: "subject1", Email: admin.Email}
	if _, _, err := oidc.ResolveUser(cfg, claims, svc); err != oidc.ErrUserNotLinked {
		t.Fatal("email alone must not authorize login")
	}
	binding := models.UserSSOBinding{ID: "bind1", ChannelType: constant.SSOTypeOAuth2, UserID: admin.ID, Subject: claims.Sub}
	if err := database.DB.Create(&binding).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := oidc.ResolveUser(cfg, claims, svc); err != oidc.ErrUserNotLinked {
		t.Fatal("identity crossed a provider boundary")
	}
	cfg.Type = constant.SSOTypeOAuth2
	if u, _, err := oidc.ResolveUser(cfg, claims, svc); err != nil || u.ID != admin.ID {
		t.Fatal("missing bound member")
	}
	if err := database.DB.Model(admin).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := oidc.ResolveUser(cfg, claims, svc); err == nil {
		t.Fatal("disabled member logged in")
	}
}
