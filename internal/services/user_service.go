package services

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/utils"

	"gorm.io/gorm"
)

type UserService struct{}

func NewUserService() *UserService {
	return &UserService{}
}

func (us *UserService) hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func (us *UserService) legacyHashPassword(password string) string {
	hash := sha256.Sum256([]byte(password + constant.Secret))
	return hex.EncodeToString(hash[:])
}

func (us *UserService) CreateUser(username, password, email, role string) *models.User {
	hashedPassword, _ := us.hashPassword(password)
	user := &models.User{
		ID:           utils.GenerateID(),
		Username:     username,
		Password:     hashedPassword,
		Email:        email,
		Role:         role,
		TokenVersion: 1,
	}
	database.DB.Create(user)
	return user
}

// CreateOidcUser 创建一个仅用于 OIDC 登录的本地账号（密码为随机值，不可用于本地登录）
func (us *UserService) CreateOidcUser(username, email, role, subject string) *models.User {
	randomPwd, _ := utils.RandomStringSecure(32)
	hashedPassword, _ := us.hashPassword(randomPwd)
	user := &models.User{
		ID:           utils.GenerateID(),
		Username:     username,
		Password:     hashedPassword,
		Email:        email,
		Role:         role,
		TokenVersion: 1,
		OidcSubject:  subject,
	}
	if err := database.DB.Create(user).Error; err != nil {
		return nil
	}
	return user
}

func (us *UserService) GetUserByUsername(username string) *models.User {
	var user models.User
	res := database.DB.Where("username = ?", username).Limit(1).Find(&user)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil
	}
	return &user
}

// ExistUserByRole 判断是否存在指定角色的用户
func (us *UserService) ExistUserByRole(role string) (bool, error) {
	var count int64
	err := database.DB.Model(&models.User{}).Where("role = ?", role).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (us *UserService) GetUserByID(id string) (*models.User, error) {
	var user models.User
	res := database.DB.Where("id = ?", id).Limit(1).Find(&user)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	return &user, nil
}

func (us *UserService) ValidatePassword(user *models.User, password string) bool {
	// 尝试 bcrypt 校验
	err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err == nil {
		return true
	}

	// 如果 bcrypt 失败，检查是否为旧的 SHA256 格式
	// 旧格式是 64 位十六进制字符串
	if len(user.Password) == 64 && !strings.HasPrefix(user.Password, "$2") {
		if user.Password == us.legacyHashPassword(password) {
			// 校验成功，迁移到 bcrypt
			newHash, err := us.hashPassword(password)
			if err == nil {
				database.DB.Model(user).Update("password", newHash)
			}
			return true
		}
	}

	return false
}

func (us *UserService) EnsureAdminExists() {
	var count int64
	database.DB.Model(&models.User{}).Where("role = ?", "admin").Count(&count)
	if count == 0 {
		us.CreateUser("admin", "admin123", "admin@local", "admin")
	}
}

func (us *UserService) AuthenticateUser(username, password string) bool {
	user := us.GetUserByUsername(username)
	if user == nil {
		return false
	}
	return us.ValidatePassword(user, password)
}

func (us *UserService) UpdatePassword(userID string, newPassword string) error {
	hashedPassword, err := us.hashPassword(newPassword)
	if err != nil {
		return err
	}
	// 修改密码时同时失效旧 Token
	return database.DB.Model(&models.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"password":      hashedPassword,
		"token_version": gorm.Expr("token_version + 1"),
	}).Error
}

func (us *UserService) InvalidateUserTokens(userID string) error {
	return database.DB.Model(&models.User{}).Where("id = ?", userID).Update("token_version", gorm.Expr("token_version + 1")).Error
}

func (us *UserService) UpdateAccount(userID string, newUsername string) error {
	var user models.User
	res := database.DB.Where("id = ?", userID).Limit(1).Find(&user)
	if res.Error != nil || res.RowsAffected == 0 {
		return fmt.Errorf("未找到对应的用户")
	}

	updates := make(map[string]interface{})
	if newUsername != "" && newUsername != user.Username {
		// 检查用户名是否已存在
		var count int64
		database.DB.Model(&models.User{}).Where("username = ? AND id <> ?", newUsername, userID).Count(&count)
		if count > 0 {
			return fmt.Errorf("用户名 [%s] 已被占用", newUsername)
		}
		updates["username"] = newUsername
		// 用户名变更，必须失效所有 Token，因为 Token 中包含 Username 且中间件会校验
		updates["token_version"] = gorm.Expr("token_version + 1")
	}

	if len(updates) == 0 {
		return nil
	}

	return database.DB.Model(&user).Updates(updates).Error
}

func (us *UserService) UpdateOTP(userID string, secret string, enabled bool) error {
	return database.DB.Model(&models.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"otp_secret":  secret,
		"otp_enabled": enabled,
	}).Error
}

// SaveAccount 管理员只能维护其他成员，保留自己的管理入口。
func (us *UserService) SaveAccount(actor, id, username, role, password string, disabled bool) (string, error) {
	if id == actor || actor == "" {
		return "", fmt.Errorf("不能修改自己的权限，请在安全设置中修改密码")
	}
	if role != constant.AdminRole && role != constant.OperatorRole && role != constant.ViewerRole {
		return "", fmt.Errorf("角色无效")
	}
	var hash string
	updates := map[string]interface{}{"role": role, "disabled": disabled, "token_version": gorm.Expr("token_version + 1")}
	if id == "" || password != "" {
		if len(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
			return "", fmt.Errorf("密码长度应为 8 到 72 字节")
		}
		var err error
		hash, err = us.hashPassword(password)
		if err != nil {
			return "", fmt.Errorf("密码设置失败")
		}
		updates["password"] = hash
	}
	accountMu.Lock()
	defer accountMu.Unlock()
	var count int64
	if database.DB.Model(&models.User{}).Where("id = ? AND role = ? AND disabled = ?", actor, constant.AdminRole, false).Count(&count).Error != nil || count != 1 {
		return "", fmt.Errorf("管理员会话已失效")
	}
	if id == "" {
		username = strings.TrimSpace(username)
		if username == "" || len(username) > 100 {
			return "", fmt.Errorf("请输入有效用户名")
		}
		u := models.User{ID: utils.GenerateID(), Username: username, Password: hash, Role: role, Disabled: disabled, TokenVersion: 1}
		if err := database.DB.Create(&u).Error; err != nil {
			return "", fmt.Errorf("创建失败，请检查用户名是否已存在")
		}
		return u.ID, nil
	}
	res := database.DB.Model(&models.User{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil || res.RowsAffected != 1 {
		return "", fmt.Errorf("账号不存在或更新失败")
	}
	return id, nil
}

var accountMu sync.Mutex
