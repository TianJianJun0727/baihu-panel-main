package controllers

import (
	"testing"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/services/tasks"
)

func TestTaskLogListMatchesFailureDetail(t *testing.T) {
	taskTestRouter(t)
	log := models.TaskLog{ID: "failed", TaskID: "deleted", TaskName: "original", Status: constant.TaskStatusFailed, ExitCode: 7, Output: "test output", Error: "exit status 7", CreatedAt: models.Now()}
	if err := database.DB.Create(&log).Error; err != nil {
		t.Fatal(err)
	}
	service := tasks.NewTaskLogService(nil)
	rows, total := service.GetLogsWithPagination(1, 10, log.TaskID, "", log.Status, "")
	if total != 1 || len(rows) != 1 {
		t.Fatal("failed task log missing")
	}
	detail, err := service.GetLogDetailByID(log.ID)
	if err != nil {
		t.Fatal(err)
	}
	row := rows[0]
	if row.ExitCode != 7 || row.ExitCode != detail.ExitCode || row.TaskName != detail.TaskName || !row.TaskDeleted {
		t.Fatalf("unexpected list entry: %+v", row)
	}
	if row.Output != "" || row.Error != "" || detail.Output == "" || detail.Error == "" {
		t.Fatal("log output and error must be detail-only")
	}
}
