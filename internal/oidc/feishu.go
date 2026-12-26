package oidc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/services"
	"github.com/engigu/baihu-panel/internal/utils"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

const (
	feishuAuthorize = "https://accounts.feishu.cn/open-apis/authen/v1/authorize"
	feishuToken     = "https://open.feishu.cn/open-apis/authen/v2/oauth/token"
	feishuUser      = "https://open.feishu.cn/open-apis/authen/v1/user_info"
)

func LoadFeishuConfig(ss *services.SettingsService, redirect string) *Config {
	if ss == nil {
		return nil
	}
	settings := ss.GetSection(constant.SectionSecurity)
	if settings[constant.KeyFeishuEnabled] != "true" {
		return nil
	}
	if err := ValidateFeishu(settings); err != nil {
		return nil
	}
	cfg := &Config{
		Type:         constant.SSOTypeFeishu,
		ClientID:     strings.TrimSpace(settings[constant.KeyFeishuAppID]),
		ClientSecret: utils.DecryptSecret(settings[constant.KeyFeishuSecret]),
		RedirectURL:  redirect,
		TenantKey:    strings.TrimSpace(settings[constant.KeyFeishuTenant]),
		AutoCreate:   settings[constant.KeyFeishuAutoCreate] == "true",
	}
	return cfg
}

func ValidateFeishu(settings map[string]string) error {
	if settings[constant.KeyFeishuEnabled] != "true" {
		return nil
	}
	if strings.TrimSpace(settings[constant.KeyFeishuAppID]) == "" || strings.TrimSpace(settings[constant.KeyFeishuSecret]) == "" {
		return errors.New("请填写飞书 App ID 和 App Secret")
	}
	if settings[constant.KeyFeishuAutoCreate] == "true" && strings.TrimSpace(settings[constant.KeyFeishuTenant]) == "" {
		return errors.New("自动开通飞书账号时必须指定企业 Tenant Key")
	}
	return nil
}

func feishuAuthURL(cfg *Config, state, verifier string) string {
	client := oauth2.Config{ClientID: cfg.ClientID, RedirectURL: cfg.RedirectURL, Endpoint: oauth2.Endpoint{AuthURL: feishuAuthorize}}
	return client.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// 飞书使用 JSON 换取令牌。只向固定官方地址发送凭据，不跟随重定向。
func exchangeFeishu(ctx context.Context, cfg *Config, code, verifier string) (*Claims, error) {
	if verifier == "" || code == "" {
		return nil, errors.New("飞书登录会话不完整")
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	payload, err := json.Marshal(map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     cfg.ClientID,
		"client_secret": cfg.ClientSecret,
		"code":          code,
		"redirect_uri":  cfg.RedirectURL,
		"code_verifier": verifier,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, feishuToken, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	var token struct {
		Code        int    `json:"code"`
		AccessToken string `json:"access_token"`
	}
	if !readFeishu(client, req, &token) || token.Code != 0 || token.AccessToken == "" {
		return nil, errors.New("飞书授权失败，请检查应用凭据和重定向 URL")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, feishuUser, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var profile struct {
		Code *int `json:"code"`
		Data struct {
			OpenID string `json:"open_id"`
			Tenant string `json:"tenant_key"`
			Name   string `json:"name"`
		} `json:"data"`
	}
	if !readFeishu(client, req, &profile) || profile.Code == nil || *profile.Code != 0 || strings.TrimSpace(profile.Data.OpenID) == "" || strings.TrimSpace(profile.Data.Tenant) == "" {
		return nil, errors.New("无法获取飞书用户和企业标识")
	}
	if cfg.TenantKey != "" && cfg.TenantKey != profile.Data.Tenant {
		return nil, errors.New("此飞书账号不属于允许登录的企业")
	}
	// open_id 只在当前应用内唯一。应用切换后必须重新绑定。
	return &Claims{Sub: strings.Join([]string{cfg.ClientID, profile.Data.Tenant, profile.Data.OpenID}, ":"), PreferredUsername: profile.Data.Name, Name: profile.Data.Name}, nil
}

func readFeishu(client *http.Client, req *http.Request, out any) bool {
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(out) == nil
}

// 新账号只有飞书身份，不分配本地密码，也不按同名或同邮箱合并。
func createFeishuViewer(cfg *Config, claims *Claims) (*models.User, bool, error) {
	if !cfg.AutoCreate || cfg.TenantKey == "" {
		return nil, false, ErrUserNotLinked
	}
	id := utils.GenerateID()
	name := strings.TrimSpace(claims.PreferredUsername)
	if name == "" || len(name) > 72 {
		name = "飞书用户"
	}
	user := models.User{ID: id, Username: name + "-" + id[len(id)-8:], Role: constant.ViewerRole, TokenVersion: 1}
	binding := models.UserSSOBinding{
		ID: utils.GenerateID(), UserID: id, Username: user.Username,
		ChannelType: constant.SSOTypeFeishu, Subject: claims.Sub,
		IdentityName: claims.PreferredUsername, BindType: "oauth",
		CreatedAt: models.Now(), UpdatedAt: models.Now(),
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return tx.Create(&binding).Error
	})
	if err != nil {
		return nil, false, errors.New("创建飞书只读账号失败")
	}
	return &user, true, nil
}
