package controllers

import (
	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/services"
	"github.com/engigu/baihu-panel/internal/utils"
	"github.com/gin-gonic/gin"
)

type DataController struct {
	dataService    *services.DataService
	taskController *TaskController
}

func NewDataController(tc *TaskController) *DataController {
	return &DataController{
		dataService:    services.NewDataService(),
		taskController: tc,
	}
}

// ExportBusinessData 导出业务数据
func (dc *DataController) ExportBusinessData(c *gin.Context) {
	var req struct {
		TaskIDs []string `json:"task_ids"`
		EnvIDs  []string `json:"env_ids"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, err.Error())
		return
	}

	exportData := dc.dataService.ExportBusinessData(req.TaskIDs, req.EnvIDs)
	utils.Success(c, exportData)
}

// ImportBusinessData 导入业务数据
func (dc *DataController) ImportBusinessData(c *gin.Context) {
	var req models.ExportData
	input := struct {
		*models.ExportData
		Tasks []services.ImportedTask `json:"tasks"`
	}{ExportData: &req}
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.BadRequest(c, err.Error())
		return
	}

	if req.Version == "" {
		utils.BadRequest(c, "无效的导入数据格式")
		return
	}

	for _, item := range input.Tasks {
		if err := item.Validate(); err != nil {
			utils.BadRequest(c, err.Error())
			return
		}
		if item.ID == "" {
			utils.BadRequest(c, "导入任务缺少 ID")
			return
		}
		if item.TriggerType == "" {
			item.TriggerType = constant.TriggerTypeCron
		}
		if item.TriggerType == constant.TriggerTypeCron && item.Schedule != "" {
			if err := dc.taskController.executorService.ValidateCron(item.Schedule); err != nil {
				utils.BadRequest(c, "无效的cron表达式: "+err.Error())
				return
			}
		}
		req.Tasks = append(req.Tasks, item.Task)
	}
	if err := dc.dataService.ImportBusinessData(&req); err != nil {
		utils.ServerError(c, "导入失败: "+err.Error())
		return
	}

	// 数据提交成功后才替换调度，避免导入失败导致已有任务停跑。
	executor := dc.taskController.executorService
	for i := range req.Tasks {
		task := &req.Tasks[i]
		executor.RemoveCronTask(task.ID)
		executor.GetScheduler().StopTask(task.ID)
		if utils.DerefBool(task.Enabled, true) {
			executor.AddCronTask(task)
		}
	}

	utils.SuccessMsg(c, "导入成功")
}
