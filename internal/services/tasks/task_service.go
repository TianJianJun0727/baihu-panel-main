package tasks

import (
	"encoding/json"
	"strings"

	"gorm.io/gorm"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/models/vo"
	"github.com/engigu/baihu-panel/internal/services/relation"
	"github.com/engigu/baihu-panel/internal/utils"
)

// TaskParam 任务创建与更新参数传输对象
type TaskParam struct {
	Name          string
	Remark        string
	Command       string
	PreCommand    string
	PostCommand   string
	Tags          string
	Type          string
	UnifiedConfig string
	Schedule      string
	Timeout       int
	WorkDir       string
	CleanConfig   string
	Envs          string
	Languages     models.TaskLanguages
	WebhookDelay  int
	TriggerType   string
	RetryCount    int
	RetryInterval int
	RandomRange   int
	SourceID      string
	PinType       string
	Enabled       *bool
}

type TaskService struct {
}

func NewTaskService() *TaskService {
	return &TaskService{}
}

func (ts *TaskService) GetTaskBySourceID(sourceID string) *models.Task {
	var task models.Task
	res := database.DB.Where("source_id = ?", sourceID).Limit(1).Find(&task)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil
	}
	ts.loadTagsAndEnvs([]models.Task{task})

	return &task
}

func (ts *TaskService) CreateTask(p *TaskParam) (*models.Task, error) {
	if p.Type == "" {
		p.Type = "task"
	}
	if p.TriggerType == "" {
		p.TriggerType = constant.TriggerTypeCron
	}
	if p.PinType == "" {
		p.PinType = constant.PinTypeNone
	}
	workDir := constant.NormalizeScriptPath(p.WorkDir)
	task := &models.Task{
		ID:            utils.GenerateID(),
		Name:          p.Name,
		Remark:        p.Remark,
		Command:       models.BigText(p.Command),
		PreCommand:    models.BigText(p.PreCommand),
		PostCommand:   models.BigText(p.PostCommand),
		PinType:       p.PinType,
		Tags:          p.Tags,
		Type:          p.Type,
		TriggerType:   p.TriggerType,
		WebhookDelay:  p.WebhookDelay,
		UnifiedConfig: models.BigText(p.UnifiedConfig),
		Schedule:      p.Schedule,
		Timeout:       p.Timeout,
		WorkDir:       workDir,
		CleanConfig:   p.CleanConfig,
		Envs:          models.BigText(p.Envs),
		Languages:     p.Languages,
		Enabled:       utils.BoolPtr(utils.DerefBool(p.Enabled, true)),
		RetryCount:    p.RetryCount,
		RetryInterval: p.RetryInterval,
		RandomRange:   p.RandomRange,
		SourceID:      p.SourceID,
		CreatedAt:     models.Now(),
		UpdatedAt:     models.Now(),
	}
	if p.TriggerType != constant.TriggerTypeCron {
		task.NextRun = nil
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Select("*").Create(task).Error; err != nil {
			return err
		}
		return saveTaskRelations(tx, task.ID, p)
	})
	return task, err
}

func saveTaskRelations(tx *gorm.DB, id string, p *TaskParam) error {
	if err := relation.DataRelation.SaveTagsTx(tx, id, constant.RelationTypeTaskTag, p.Tags); err != nil {
		return err
	}
	return relation.DataRelation.SaveRelationsTx(tx, id, constant.RelationTypeTaskEnv, p.Envs)
}

func (ts *TaskService) GetTasks() []models.Task {
	var tasks []models.Task
	database.DB.Find(&tasks)
	ts.loadTagsAndEnvs(tasks)
	return tasks
}

// GetTasksWithPagination 分页获取任务列表
func (ts *TaskService) GetTasksWithPagination(page, pageSize int, name string, tags string, taskType string, sourceID string, enabled *bool, sortBy string, order string) ([]models.Task, int64) {
	var tasks []models.Task
	var total int64

	query := database.DB.Model(&models.Task{})
	if name != "" {
		query = query.Where("name LIKE ? OR remark LIKE ?", "%"+name+"%", "%"+name+"%")
	}

	// 标签筛选 (交集或并集均可，这里保留原本的逻辑为并集，但是利用数据关联表)
	if tags != "" {
		tagList := strings.Split(tags, ",")
		var validTags []string
		for _, tag := range tagList {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				validTags = append(validTags, tag)
			}
		}
		if len(validTags) > 0 {
			var storageIDs []string
			database.DB.Model(&models.DataStorage{}).Where("type = ? AND name IN ?", constant.RelationTypeTaskTag, validTags).Pluck("id", &storageIDs)

			var taskIDs []string
			if len(storageIDs) > 0 {
				database.DB.Model(&models.DataRelation{}).Where("type = ? AND relate_id IN ?", constant.RelationTypeTaskTag, storageIDs).Pluck("data_id", &taskIDs)
			}

			if len(taskIDs) > 0 {
				query = query.Where("id IN ?", taskIDs)
			} else {
				query = query.Where("1 = 0")
			}
		}
	}

	if sourceID != "" {
		query = query.Where("source_id = ?", sourceID)
	}
	if taskType != "" && taskType != "all" {
		query = query.Where("type = ?", taskType)
	}
	if enabled != nil {
		query = query.Where("enabled = ?", *enabled)
	}

	sortColumn := "created_at"
	if sortBy != "" {
		switch sortBy {
		case "name", "next_run", "last_run", "created_at", "enabled":
			sortColumn = sortBy
		}
	}
	sortOrder := "DESC"
	if strings.ToUpper(order) == "ASC" {
		sortOrder = "ASC"
	}

	query.Count(&total)
	query.Order("pin_type DESC, " + sortColumn + " " + sortOrder).Offset((page - 1) * pageSize).Limit(pageSize).Find(&tasks)
	ts.loadTagsAndEnvs(tasks)

	return tasks, total
}

func (ts *TaskService) GetTaskByID(id string) *models.Task {
	var task models.Task
	res := database.DB.Where("id = ?", id).Limit(1).Find(&task)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil
	}
	tasks := []models.Task{task}
	ts.loadTagsAndEnvs(tasks)

	return &tasks[0]
}

func (ts *TaskService) UpdateTask(id string, p *TaskParam) (*models.Task, error) {
	var task models.Task
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).Take(&task).Error; err != nil {
			return err
		}
		task.Name = p.Name
		task.Remark = p.Remark
		task.Command = models.BigText(p.Command)
		task.PreCommand = models.BigText(p.PreCommand)
		task.PostCommand = models.BigText(p.PostCommand)

		task.Schedule = p.Schedule
		task.Timeout = p.Timeout
		task.WorkDir = constant.NormalizeScriptPath(p.WorkDir)
		task.CleanConfig = p.CleanConfig

		task.Languages = p.Languages
		task.UnifiedConfig = models.BigText(p.UnifiedConfig)
		task.RetryCount = p.RetryCount
		task.RetryInterval = p.RetryInterval
		task.RandomRange = p.RandomRange
		if p.Type != "" {
			task.Type = p.Type
		}
		if p.TriggerType != "" {
			task.TriggerType = p.TriggerType
			task.WebhookDelay = p.WebhookDelay
		}
		if p.SourceID != "" {
			task.SourceID = p.SourceID
		}

		columns := []string{
			"Name", "Remark", "Command", "Tags", "Schedule", "Timeout", "WorkDir",
			"CleanConfig", "Languages",
			"RetryCount", "RetryInterval", "RandomRange", "Type",
			"TriggerType", "WebhookDelay", "UnifiedConfig", "SourceID",
			"PreCommand", "PostCommand",
		}
		if p.Enabled != nil {
			task.Enabled = p.Enabled
			columns = append(columns, "Enabled")
		}
		if p.PinType != "" {
			task.PinType = p.PinType
			columns = append(columns, "PinType")
		}
		if task.TriggerType != constant.TriggerTypeWebhook {
			task.WebhookHash = ""
			columns = append(columns, "WebhookHash")
		}
		if err := tx.Model(&task).Select(columns).Updates(&task).Error; err != nil {
			return err
		}
		return saveTaskRelations(tx, id, p)
	})
	task.Tags = p.Tags
	task.Envs = models.BigText(p.Envs)
	return &task, err
}

func (ts *TaskService) UpdateFlags(id string, enabled *bool, pin string) error {
	changes := map[string]any{}
	if enabled != nil {
		changes["enabled"] = *enabled
	}
	if pin != "" {
		changes["pin_type"] = pin
	}
	return database.DB.Model(&models.Task{}).Where("id = ?", id).Updates(changes).Error
}

func (ts *TaskService) DeleteTask(id string) bool {
	// 同时删除关联的通知推送设置
	database.DB.Where("type = ? AND data_id = ?", constant.BindingTypeTask, id).Delete(&models.NotifyBinding{})
	relation.DataRelation.CleanRelations(id, constant.RelationTypeTaskTag)
	relation.DataRelation.CleanRelations(id, constant.RelationTypeTaskEnv)

	result := database.DB.Unscoped().Where("id = ?", id).Delete(&models.Task{})
	return result.RowsAffected > 0
}

func (ts *TaskService) BatchDeleteTasks(ids []string) int64 {
	if len(ids) == 0 {
		return 0
	}

	// 同时删除关联的通知推送设置与孤儿标签
	database.DB.Where("type = ? AND data_id IN ?", constant.BindingTypeTask, ids).Delete(&models.NotifyBinding{})
	relation.DataRelation.CleanRelationsBatch(ids, constant.RelationTypeTaskTag)
	relation.DataRelation.CleanRelationsBatch(ids, constant.RelationTypeTaskEnv)

	result := database.DB.Unscoped().Where("id IN ?", ids).Delete(&models.Task{})

	return result.RowsAffected
}

// BatchUpdateTasks 批量更新任务配置及环境版本
func (ts *TaskService) BatchUpdateTasks(req vo.TaskBatchUpdateReq) (int64, []string, error) {
	var tasks []models.Task

	if len(req.IDs) > 0 {
		database.DB.Where("id IN ?", req.IDs).Find(&tasks)
	} else if req.Filter != nil {
		query := database.DB.Model(&models.Task{})
		if req.Filter.Type != "" {
			query = query.Where("type = ?", req.Filter.Type)
		}

		var matchedTasks []models.Task
		query.Find(&matchedTasks)

		for _, t := range matchedTasks {
			// 过滤标签
			if req.Filter.Tag != "" {
				taskTags := relation.DataRelation.LoadTags([]string{t.ID}, constant.RelationTypeTaskTag)[t.ID]
				hasTag := false
				for _, tag := range taskTags {
					if strings.EqualFold(tag, req.Filter.Tag) {
						hasTag = true
						break
					}
				}
				if !hasTag {
					continue
				}
			}

			// 过滤语言版本
			if req.Filter.HasLanguage != "" {
				hasLang := false
				for _, l := range t.Languages {
					nameMatch := strings.EqualFold(l["name"], req.Filter.HasLanguage) || strings.EqualFold(l["language"], req.Filter.HasLanguage)
					if nameMatch {
						if req.Filter.LanguageVersion == "" || l["version"] == req.Filter.LanguageVersion {
							hasLang = true
							break
						}
					}
				}
				if !hasLang {
					continue
				}
			}

			tasks = append(tasks, t)
		}
	}

	if len(tasks) == 0 {
		return 0, nil, nil
	}

	var updatedIDs []string
	fields := req.UpdateFields

	for _, task := range tasks {
		selectCols := []string{"UpdatedAt"}

		// 1. 更新环境语言
		if len(fields.Languages) > 0 {
			if fields.LanguageUpdateMode == "overwrite" {
				task.Languages = fields.Languages
				selectCols = append(selectCols, "Languages")
			} else {
				// 精准替换模式 (replace)
				newLangs := models.TaskLanguages{}
				// 将要更新的语言存入 map
				updateMap := make(map[string]string)
				for _, l := range fields.Languages {
					name := l["name"]
					if name == "" {
						name = l["language"]
					}
					if name != "" {
						updateMap[strings.ToLower(name)] = l["version"]
					}
				}

				processed := make(map[string]bool)
				for _, existing := range task.Languages {
					name := existing["name"]
					if name == "" {
						name = existing["language"]
					}
					lowerName := strings.ToLower(name)
					if newVer, exists := updateMap[lowerName]; exists {
						existing["version"] = newVer
						processed[lowerName] = true
					}
					newLangs = append(newLangs, existing)
				}

				// 追加原任务没有的新语言
				for _, l := range fields.Languages {
					name := l["name"]
					if name == "" {
						name = l["language"]
					}
					lowerName := strings.ToLower(name)
					if !processed[lowerName] {
						newLangs = append(newLangs, l)
					}
				}

				task.Languages = newLangs
				selectCols = append(selectCols, "Languages")
			}
		}

		// 2. 更新超时时间
		if fields.Timeout != nil {
			task.Timeout = *fields.Timeout
			selectCols = append(selectCols, "Timeout")
		}

		// 3. 更新前置命令
		if fields.PreCommand != nil {
			task.PreCommand = models.BigText(*fields.PreCommand)
			selectCols = append(selectCols, "PreCommand")
		}

		// 4. 更新后置命令
		if fields.PostCommand != nil {
			task.PostCommand = models.BigText(*fields.PostCommand)
			selectCols = append(selectCols, "PostCommand")
		}

		// 6. 更新标签
		if fields.Tags != nil {
			finalTags := *fields.Tags
			if fields.TagMode != nil && *fields.TagMode == "append" {
				existingTags := relation.DataRelation.LoadTags([]string{task.ID}, constant.RelationTypeTaskTag)[task.ID]
				tagSet := make(map[string]bool)
				var merged []string
				for _, t := range existingTags {
					t = strings.TrimSpace(t)
					if t != "" && !tagSet[strings.ToLower(t)] {
						tagSet[strings.ToLower(t)] = true
						merged = append(merged, t)
					}
				}
				for _, t := range strings.Split(*fields.Tags, ",") {
					t = strings.TrimSpace(t)
					if t != "" && !tagSet[strings.ToLower(t)] {
						tagSet[strings.ToLower(t)] = true
						merged = append(merged, t)
					}
				}
				finalTags = strings.Join(merged, ",")
			}
			relation.DataRelation.SaveTags(task.ID, constant.RelationTypeTaskTag, finalTags)
			task.Tags = finalTags
			selectCols = append(selectCols, "Tags")
		}

		// 7. 更新重试与随机延迟配置
		if fields.RetryCount != nil {
			task.RetryCount = *fields.RetryCount
			selectCols = append(selectCols, "RetryCount")
		}
		if fields.RetryInterval != nil {
			task.RetryInterval = *fields.RetryInterval
			selectCols = append(selectCols, "RetryInterval")
		}
		if fields.RandomRange != nil {
			task.RandomRange = *fields.RandomRange
			selectCols = append(selectCols, "RandomRange")
		}
		if fields.CleanConfig != nil {
			task.CleanConfig = *fields.CleanConfig
			selectCols = append(selectCols, "CleanConfig")
		}

		// 8. 更新环境变量关联
		if fields.Envs != nil {
			relation.DataRelation.SaveRelations(task.ID, constant.RelationTypeTaskEnv, *fields.Envs)
			task.Envs = models.BigText(*fields.Envs)
		}

		// 9. 批量更新 UnifiedConfigPatch (如全量环境变量注入 task_all_envs 等)
		if len(fields.UnifiedConfigPatch) > 0 {
			var currentConfig map[string]any
			if len(task.UnifiedConfig) > 0 {
				_ = json.Unmarshal([]byte(task.UnifiedConfig), &currentConfig)
			}
			if currentConfig == nil {
				currentConfig = make(map[string]any)
			}
			for k, v := range fields.UnifiedConfigPatch {
				if subPatch, ok := v.(map[string]any); ok {
					subExisting, _ := currentConfig[k].(map[string]any)
					if subExisting == nil {
						subExisting = make(map[string]any)
					}
					for subK, subV := range subPatch {
						subExisting[subK] = subV
					}
					currentConfig[k] = subExisting
				} else {
					currentConfig[k] = v
				}
			}
			if b, err := json.Marshal(currentConfig); err == nil {
				task.UnifiedConfig = models.BigText(b)
				selectCols = append(selectCols, "UnifiedConfig")
			}
		}

		database.DB.Model(&task).Select(selectCols).Updates(&task)
		updatedIDs = append(updatedIDs, task.ID)
	}

	return int64(len(updatedIDs)), updatedIDs, nil
}

// GetAllTags 获取所有任务标签
func (ts *TaskService) GetAllTags() ([]string, error) {
	return relation.DataRelation.GetAllTags(constant.RelationTypeTaskTag)
}

func (ts *TaskService) loadTagsAndEnvs(tasks []models.Task) {
	if len(tasks) == 0 {
		return
	}
	taskIDs := make([]string, len(tasks))
	for i, t := range tasks {
		taskIDs[i] = t.ID
	}

	tagsMap := relation.DataRelation.LoadTags(taskIDs, constant.RelationTypeTaskTag)
	envsMap := relation.DataRelation.LoadRelations(taskIDs, constant.RelationTypeTaskEnv)

	for i, t := range tasks {
		if tags, ok := tagsMap[t.ID]; ok {
			tasks[i].Tags = strings.Join(tags, ",")
		} else {
			tasks[i].Tags = ""
		}

		if envs, ok := envsMap[t.ID]; ok {
			tasks[i].Envs = models.BigText(strings.Join(envs, ","))
		} else {
			tasks[i].Envs = models.BigText("")
		}
	}
}
