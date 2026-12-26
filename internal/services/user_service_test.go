package services

import (
	"errors"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"testing"
)

func TestAccountLookupAndSelfProtection(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	prior := database.DB
	database.DB = db
	defer func() { database.DB = prior }()
	// 模拟不区分大小写的主键排序规则。
	if err := db.Exec("CREATE TABLE " + (models.User{}).TableName() + " (id TEXT PRIMARY KEY COLLATE NOCASE, role TEXT, disabled BOOLEAN, token_version INTEGER, updated_at DATETIME)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO " + (models.User{}).TableName() + " VALUES ('abc','admin',false,1,NULL)").Error; err != nil {
		t.Fatal(err)
	}
	us := new(UserService)
	if _, err := us.GetUserByID("missing"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("missing account: %v", err)
	}
	if _, err := us.SaveAccount("abc", "ABC", "", "viewer", "", true); err == nil {
		t.Fatal("allowed changing own role")
	}
	user, err := us.GetUserByID("abc")
	if err != nil || user.Disabled || user.Role != "admin" {
		t.Fatalf("admin changed: %v", err)
	}
}
