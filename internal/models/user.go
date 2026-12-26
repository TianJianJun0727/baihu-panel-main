package models

import (
	"github.com/engigu/baihu-panel/internal/constant"
)

// User represents a system user
type User struct {
	ID           string    `json:"id" gorm:"primaryKey;size:20"`
	Username     string    `json:"username" gorm:"size:100;uniqueIndex;not null"`
	Password     string    `json:"password" gorm:"size:255;not null"`
	Email        string    `json:"email" gorm:"size:255"`
	Role         string    `json:"role" gorm:"size:20;default:user"` // admin, user
	Disabled     bool      `json:"disabled" gorm:"not null;default:false"`
	TokenVersion int       `json:"token_version,omitempty" gorm:"default:1"` // 用于 JWT 失效校验
	OtpSecret    string    `json:"otp_secret,omitempty" gorm:"size:255"`
	OtpEnabled   bool      `json:"otp_enabled" gorm:"default:false"`
	OidcSubject  string    `json:"oidc_subject,omitempty" gorm:"size:255;index"` // OIDC 身份标识（IdP 的 sub）
	CreatedAt    LocalTime `json:"created_at"`
	UpdatedAt    LocalTime `json:"updated_at"`
}

func (User) TableName() string {
	return constant.TablePrefix + "users"
}

// OperationLog 只记录操作元数据，避免保存请求体中的密码和脚本。
type OperationLog struct {
	ID        string    `json:"id" gorm:"primaryKey;size:20"`
	UserID    string    `json:"user_id" gorm:"size:20;index"`
	Username  string    `json:"username" gorm:"size:100"`
	Method    string    `json:"method" gorm:"size:10"`
	Route     string    `json:"route" gorm:"size:128"`
	Target    string    `json:"target" gorm:"size:128"`
	Status    int       `json:"status"`
	CreatedAt LocalTime `json:"created_at" gorm:"index"`
}

func (OperationLog) TableName() string { return constant.TablePrefix + "operation_logs" }
