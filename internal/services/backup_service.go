package services

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/engigu/baihu-panel/internal/cache"
	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/eventbus"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/systime"
	"github.com/rs/xid"
	"gorm.io/gorm"
)

// 备份和恢复共享同一脚本目录，避免同时读写恢复中的临时文件。
var backupMu sync.Mutex

type BackupService struct {
	settingsService *SettingsService
}

func NewBackupService() *BackupService {
	return &BackupService{
		settingsService: NewSettingsService(),
	}
}

const (
	BackupSection = "backup"
	BackupFileKey = "backup_file"
	BackupDir     = "./data/backups"
)

// tableConfig 表备份配置
type tableConfig struct {
	filename string
	export   func(io.Writer) error
}

func (s *BackupService) getTableConfigs() []tableConfig {
	return []tableConfig{
		{"users.json", s.exportTable(&[]models.User{})},
		{"sso_bindings.json", s.exportTable(&[]models.UserSSOBinding{})},
		{"tasks.json", s.exportTable(&[]models.Task{})},
		{"task_logs.json", s.exportTable(&[]models.TaskLog{})},
		{"envs.json", s.exportTable(&[]models.EnvironmentVariable{})},
		{"scripts.json", s.exportTable(&[]models.Script{})},
		{"settings.json", s.exportSettings},
		{"send_stats.json", s.exportTable(&[]models.SendStats{})},

		{"languages.json", s.exportTable(&[]models.Language{})},
		{"deps.json", s.exportTable(&[]models.Dependency{})},
		{"notify_ways.json", s.exportTable(&[]models.NotifyWay{})},
		{"notify_bindings.json", s.exportTable(&[]models.NotifyBinding{})},
		{"app_logs.json", s.exportTable(&[]models.AppLog{})},
		{"data_storage.json", s.exportTable(&[]models.DataStorage{})},
		{"data_relations.json", s.exportTable(&[]models.DataRelation{})},
	}
}

func (s *BackupService) exportTable(modelPtr any) func(io.Writer) error {
	return func(w io.Writer) error {
		db := database.DB

		if _, err := w.Write([]byte("[\n")); err != nil {
			return err
		}

		first := true
		err := db.FindInBatches(modelPtr, 1000, func(tx *gorm.DB, batch int) error {
			val := reflect.ValueOf(modelPtr).Elem()
			count := val.Len()
			for i := 0; i < count; i++ {
				if !first {
					if _, err := w.Write([]byte(",\n")); err != nil {
						return err
					}
				}
				item := val.Index(i).Interface()
				jsonData, err := json.MarshalIndent(item, "  ", "  ")
				if err != nil {
					return err
				}
				if _, err := w.Write(jsonData); err != nil {
					return err
				}
				first = false
			}
			return nil
		}).Error

		if err != nil {
			return err
		}

		_, err = w.Write([]byte("\n]"))
		return err
	}
}

func (s *BackupService) exportSettings(w io.Writer) error {
	var data []models.Setting
	if err := database.DB.Where("section != ?", BackupSection).Find(&data).Error; err != nil {
		return err
	}
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	_, err = w.Write(jsonData)
	return err
}

// CreateBackup 创建备份
func (s *BackupService) CreateBackup() (string, error) {
	backupMu.Lock()
	defer backupMu.Unlock()
	if err := os.MkdirAll(BackupDir, 0755); err != nil {
		return "", err
	}

	timestamp := systime.FormatDatetime(time.Now())
	zipFile, err := os.CreateTemp(BackupDir, "backup_"+timestamp+"-*.zip")
	if err != nil {
		return "", err
	}
	zipPath := zipFile.Name()
	published := false
	defer func() {
		if !published {
			zipFile.Close()
			os.Remove(zipPath)
		}
	}()
	zipWriter := zip.NewWriter(zipFile)

	// 导出各表
	var tables []string
	for _, cfg := range s.getTableConfigs() {
		tables = append(tables, cfg.filename)
		w, err := zipWriter.Create(cfg.filename)
		if err != nil {
			return "", err
		}
		if err := cfg.export(w); err != nil {
			return "", err
		}
	}

	// 写入元数据信息
	sysInfo := map[string]interface{}{
		"version": "v3",
		"tables":  tables,
		"ts":      time.Now().Format("2006-01-02 15:04:05"),
	}
	sysFile, err := zipWriter.Create("__sys__.json")
	if err != nil {
		return "", err
	}
	sysData, _ := json.MarshalIndent(sysInfo, "", "  ")
	if _, err := sysFile.Write(sysData); err != nil {
		return "", err
	}

	// 打包 scripts 文件夹
	scriptsDir := constant.ScriptsWorkDir
	if _, err := os.Stat(scriptsDir); err != nil && !os.IsNotExist(err) {
		return "", err
	} else if err == nil {
		if err := s.addDirToZip(zipWriter, scriptsDir, "scripts"); err != nil {
			return "", err
		}
	}

	if err := zipWriter.Close(); err != nil {
		return "", err
	}
	if err := zipFile.Close(); err != nil {
		return "", err
	}
	previous := s.GetBackupFile()
	if err := s.settingsService.Set(BackupSection, BackupFileKey, zipPath); err != nil {
		return "", err
	}
	published = true
	if previous != "" {
		s.ClearBackup(previous)
	}
	return zipPath, nil
}

// Restore 恢复备份
func (s *BackupService) Restore(zipPath string) error {
	backupMu.Lock()
	defer backupMu.Unlock()
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	// 构建文件名到配置的映射
	configs := s.getTableConfigs()
	fileMap := make(map[string]*zip.File)
	for _, f := range r.File {
		if fileMap[f.Name] != nil {
			return fmt.Errorf("备份包含重复文件 %s", f.Name)
		}
		fileMap[f.Name] = f
	}
	meta, err := r.Open("__sys__.json")
	if err != nil {
		return fmt.Errorf("缺失备份版本信息: %w", err)
	}
	defer meta.Close()
	data, err := io.ReadAll(io.LimitReader(meta, 4096))
	if err != nil {
		return err
	}
	var info struct {
		Version string   `json:"version"`
		Tables  []string `json:"tables"`
	}
	if json.Unmarshal(data, &info) != nil || info.Version != "v3" {
		return fmt.Errorf("仅支持 v3 格式的备份")
	}
	for _, file := range info.Tables {
		if fileMap[file] == nil {
			return fmt.Errorf("备份缺少 %s", file)
		}
	}
	for _, cfg := range configs {
		// 早期 v3 备份尚未引入独立的第三方账号绑定表和标签关联表。
		switch cfg.filename {
		case "sso_bindings.json", "data_storage.json", "data_relations.json":
			continue
		}
		if fileMap[cfg.filename] == nil {
			return fmt.Errorf("备份缺少 %s", cfg.filename)
		}
	}
	var scripts scriptRestore
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		for _, model := range []any{
			&models.UserSSOBinding{}, &models.User{}, &models.Task{}, &models.TaskLog{},
			&models.EnvironmentVariable{}, &models.Script{}, &models.SendStats{}, &models.Language{},
			&models.Dependency{}, &models.NotifyWay{}, &models.NotifyBinding{}, &models.AppLog{},
			&models.DataRelation{}, &models.DataStorage{},
		} {
			if err := tx.Where("1=1").Delete(model).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("section != ?", BackupSection).Delete(&models.Setting{}).Error; err != nil {
			return err
		}

		// 2. 依次恢复每个表
		for _, cfg := range configs {
			if f, ok := fileMap[cfg.filename]; ok {
				if err := s.restoreFromZipFile(tx, f, cfg.filename); err != nil {
					return err
				}
			}
		}

		var admins int64
		if err := tx.Model(&models.User{}).Where("role = ? AND disabled = ?", constant.AdminRole, false).Count(&admins).Error; err != nil {
			return err
		}
		if admins == 0 {
			return fmt.Errorf("备份中没有可用的管理员")
		}
		return scripts.apply(r.File)
	})
	if err != nil {
		return errors.Join(err, scripts.finish(false))
	}
	cleanupErr := scripts.finish(true)

	constant.Secret = s.settingsService.Get(constant.SectionSecurity, constant.KeySecret)
	cache.LoadSiteCache()
	eventbus.DefaultBus.Publish(eventbus.Event{Type: constant.EventBackupRestored})
	if cleanupErr != nil {
		return fmt.Errorf("恢复已完成，清理原脚本失败: %w", cleanupErr)
	}
	return nil
}

func restoreStreamBatch[T any](tx *gorm.DB, decoder *json.Decoder) error {
	batchSize := 1000
	var batch []*T

	for decoder.More() {
		var m T
		if err := decoder.Decode(&m); err != nil {
			return err
		}
		batch = append(batch, &m)

		if len(batch) >= batchSize {
			if err := tx.Select("*").CreateInBatches(batch, batchSize).Error; err != nil {
				return err
			}
			batch = nil // reset batch
		}
	}

	if len(batch) > 0 {
		return tx.Select("*").CreateInBatches(batch, len(batch)).Error
	}

	return nil
}

func (s *BackupService) restoreFromZipFile(tx *gorm.DB, f *zip.File, filename string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	// 流式解析 JSON 数组
	decoder := json.NewDecoder(rc)

	// 找到数组开始 [
	if t, err := decoder.Token(); err != nil || t != json.Delim('[') {
		return fmt.Errorf("invalid json format: expected %s", filename)
	}

	if err := s.restoreRows(tx, decoder, filename); err != nil {
		return err
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
		return fmt.Errorf("备份表 %s 不完整", filename)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("备份表 %s 尾部异常", filename)
	}
	return nil
}

func (s *BackupService) restoreRows(tx *gorm.DB, decoder *json.Decoder, filename string) error {
	switch filename {
	case "settings.json":
		var settings []models.Setting
		for decoder.More() {
			var row models.Setting
			if err := decoder.Decode(&row); err != nil {
				return err
			}
			if row.Section == BackupSection {
				return fmt.Errorf("备份不能覆盖本机备份记录")
			}
			settings = append(settings, row)
		}
		if len(settings) == 0 {
			return nil
		}
		return tx.Select("*").Create(&settings).Error
	case "users.json":
		return s.restoreUsers(tx, decoder)
	case "sso_bindings.json":
		return restoreStreamBatch[models.UserSSOBinding](tx, decoder)
	case "tasks.json":
		return s.restoreTasks(tx, decoder)
	case "task_logs.json":
		return restoreStreamBatch[models.TaskLog](tx, decoder)
	case "envs.json":
		return restoreStreamBatch[models.EnvironmentVariable](tx, decoder)
	case "scripts.json":
		return restoreStreamBatch[models.Script](tx, decoder)
	case "send_stats.json":
		return restoreStreamBatch[models.SendStats](tx, decoder)

	case "languages.json":
		return restoreStreamBatch[models.Language](tx, decoder)
	case "deps.json":
		return restoreStreamBatch[models.Dependency](tx, decoder)
	case "notify_ways.json":
		return restoreStreamBatch[models.NotifyWay](tx, decoder)
	case "notify_bindings.json":
		return restoreStreamBatch[models.NotifyBinding](tx, decoder)
	case "app_logs.json":
		return restoreStreamBatch[models.AppLog](tx, decoder)
	case "data_storage.json":
		return restoreStreamBatch[models.DataStorage](tx, decoder)
	case "data_relations.json":
		return restoreStreamBatch[models.DataRelation](tx, decoder)
	default:
		return nil
	}
}

func (s *BackupService) restoreUsers(tx *gorm.DB, decoder *json.Decoder) error {
	batchSize := 1000
	var batch []*models.User

	for decoder.More() {
		var m models.User
		if err := decoder.Decode(&m); err != nil {
			return err
		}
		// 兼容旧版备份包：如果 otp_secret 为空但标记了开启两步验证，自动重置为关闭防止死锁
		if m.OtpSecret == "" && m.OtpEnabled {
			m.OtpEnabled = false
		}
		batch = append(batch, &m)

		if len(batch) >= batchSize {
			if err := tx.Select("*").CreateInBatches(batch, batchSize).Error; err != nil {
				return err
			}
			batch = nil
		}
	}

	if len(batch) > 0 {
		return tx.Select("*").CreateInBatches(batch, len(batch)).Error
	}

	return nil
}

func (s *BackupService) restoreTasks(tx *gorm.DB, decoder *json.Decoder) error {
	batchSize := 1000
	var batch []*models.Task

	for decoder.More() {
		var item ImportedTask
		if err := decoder.Decode(&item); err != nil {
			return err
		}
		if err := item.Validate(); err != nil {
			return err
		}
		m := item.Task
		batch = append(batch, &m)

		if len(batch) >= batchSize {
			if err := s.insertTasksBatch(tx, batch); err != nil {
				return err
			}
			batch = nil // reset
		}
	}

	if len(batch) > 0 {
		return s.insertTasksBatch(tx, batch)
	}

	return nil
}

func (s *BackupService) insertTasksBatch(tx *gorm.DB, batch []*models.Task) error {
	if err := tx.Select("*").CreateInBatches(batch, len(batch)).Error; err != nil {
		return err
	}

	// [COMPATIBILITY CODE - TEMPORARY]
	// 为旧版备份数据做向下兼容（在旧版本中 tags/envs 还是直接存储在 tasks.json 中）。
	// 此段代码将旧数据迁移到新的 data_relations 和 data_storages 中，确保旧备份包能正常恢复。
	// 由于新版本的备份中 tasks.json 已不再包含这些字段，未来某次大版本更新后，这段兼容代码将被移除。
	for _, t := range batch {
		if t.Tags != "" {
			tags := strings.Split(t.Tags, ",")
			for _, tag := range tags {
				tag = strings.TrimSpace(tag)
				if tag == "" {
					continue
				}
				var storage models.DataStorage
				res := tx.Where("type = ? AND name = ?", constant.RelationTypeTaskTag, tag).Limit(1).Find(&storage)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected == 0 {
					storage = models.DataStorage{
						ID:        xid.New().String(),
						Type:      constant.RelationTypeTaskTag,
						Name:      tag,
						CreatedAt: models.Now(),
						UpdatedAt: models.Now(),
					}
					if err := tx.Create(&storage).Error; err != nil {
						return err
					}
				}

				var count int64
				if err := tx.Model(&models.DataRelation{}).Where("data_id = ? AND relate_id = ? AND type = ?", t.ID, storage.ID, constant.RelationTypeTaskTag).Count(&count).Error; err != nil {
					return err
				}
				if count == 0 {
					relation := models.DataRelation{
						ID:        xid.New().String(),
						DataID:    t.ID,
						RelateID:  storage.ID,
						Type:      constant.RelationTypeTaskTag,
						CreatedAt: models.Now(),
						UpdatedAt: models.Now(),
					}
					if err := tx.Create(&relation).Error; err != nil {
						return err
					}
				}
			}
		}

		if string(t.Envs) != "" {
			envs := strings.Split(string(t.Envs), ",")
			for _, envID := range envs {
				envID = strings.TrimSpace(envID)
				if envID == "" {
					continue
				}
				var count int64
				if err := tx.Model(&models.DataRelation{}).Where("data_id = ? AND relate_id = ? AND type = ?", t.ID, envID, constant.RelationTypeTaskEnv).Count(&count).Error; err != nil {
					return err
				}
				if count == 0 {
					relation := models.DataRelation{
						ID:        xid.New().String(),
						DataID:    t.ID,
						RelateID:  envID,
						Type:      constant.RelationTypeTaskEnv,
						CreatedAt: models.Now(),
						UpdatedAt: models.Now(),
					}
					if err := tx.Create(&relation).Error; err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// 将被覆盖的脚本保留到数据库事务结束，任一写入或提交失败则逆序还原。
type scriptChange struct{ name, original string }
type scriptRestore struct {
	root    *os.Root
	changes []scriptChange
}

func (s *scriptRestore) finish(committed bool) error {
	if s.root == nil {
		return nil
	}
	defer s.root.Close()
	var result error
	for i := len(s.changes) - 1; i >= 0; i-- {
		change := s.changes[i]
		if committed {
			if change.original != "" {
				result = errors.Join(result, s.root.Remove(change.original))
			}
		} else if change.original != "" {
			result = errors.Join(result, s.root.Rename(change.original, change.name))
		} else if err := s.root.Remove(change.name); err != nil && !os.IsNotExist(err) {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (s *scriptRestore) apply(files []*zip.File) error {
	dir := constant.ScriptsWorkDir
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	s.root = root
	for _, f := range files {
		name, ok := strings.CutPrefix(f.Name, "scripts/")
		if !ok || !filepath.IsLocal(name) || f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if f.FileInfo().IsDir() {
			if err := root.MkdirAll(name, 0755); err != nil {
				return err
			}
			continue
		}
		if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		if err := s.write(name, f); err != nil {
			return err
		}
	}
	return nil
}

// 每个文件完整读出后再替换，避免损坏的条目截断已有脚本。
func (s *scriptRestore) write(name string, f *zip.File) error {
	root := s.root
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	temp := filepath.Join(filepath.Dir(name), ".restore-"+xid.New().String())
	out, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, err = io.Copy(out, src)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	change := scriptChange{name: name}
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("脚本路径冲突 %s", name)
		}
		change.original = temp + ".old"
		if err := root.Rename(name, change.original); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	s.changes = append(s.changes, change)
	return root.Rename(temp, name)
}

func (s *BackupService) addDirToZip(zipWriter *zip.Writer, srcDir, prefix string) error {
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil
		}
		relPath, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		zipPath := filepath.ToSlash(filepath.Join(prefix, relPath))
		if info.IsDir() {
			if relPath != "." {
				_, err := zipWriter.Create(zipPath + "/")
				return err
			}
			return nil
		}
		w, err := zipWriter.Create(zipPath)
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = io.Copy(w, file)
		return err
	})
}

func (s *BackupService) GetBackupFile() string {
	var setting models.Setting
	res := database.DB.Where(&models.Setting{Section: BackupSection, Key: BackupFileKey}).Limit(1).Find(&setting)
	if res.Error != nil || res.RowsAffected == 0 {
		return ""
	}
	return string(setting.Value)
}

// 延时清理只处理下载时的文件，保留此后生成的备份。
func (s *BackupService) ClearBackup(filePath string) error {
	if filepath.Dir(filePath) != filepath.Clean(BackupDir) || !strings.HasPrefix(filepath.Base(filePath), "backup_") || filepath.Ext(filePath) != ".zip" {
		return fmt.Errorf("无效备份路径")
	}
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return database.DB.Where(&models.Setting{Section: BackupSection, Key: BackupFileKey}).Where("value = ?", filePath).Delete(&models.Setting{}).Error
}
