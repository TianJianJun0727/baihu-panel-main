package controllers

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/services/tasks"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type webhookSettings struct{}

func (webhookSettings) Get(string, string) string { return "" }

func taskTestRouter(t *testing.T) (*gin.Engine, *TaskController, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	old, oldDir := database.DB, constant.ScriptsWorkDir
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "test.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	database.DB, constant.ScriptsWorkDir = db, dir
	t.Cleanup(func() {
		database.DB, constant.ScriptsWorkDir = old, oldDir
		sql, _ := db.DB()
		sql.Close()
	})
	if err = db.AutoMigrate(&models.Task{}, &models.TaskLog{}, &models.DataRelation{}, &models.Setting{}); err != nil {
		t.Fatal(err)
	}
	ts := tasks.NewTaskService()
	es := tasks.NewExecutorService(ts, tasks.NewTaskLogService(nil), webhookSettings{}, nil)
	t.Cleanup(es.Stop)
	tc := &TaskController{taskService: ts, executorService: es}
	r := gin.New()
	r.POST("/tasks", tc.CreateTask)
	r.PUT("/tasks/:id", tc.UpdateTask)
	r.PATCH("/tasks/:id", tc.ToggleTask)
	r.POST("/tasks/:id/webhook-secret", tc.RotateWebhookSecret)
	r.POST("/webhook/tasks/:id/trigger", tc.TriggerWebhook)
	return r, tc, dir
}

func TestTaskEdits(t *testing.T) {
	r, tc, _ := taskTestRouter(t)
	es := tc.executorService
	write := func(method, path, body string, want int) models.Task {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d: %s", method, w.Code, want, w.Body.String())
		}
		var response struct{ Data models.Task }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Data
	}
	write("POST", "/tasks", `{"name":"bad","command":"true","trigger_type":"other"}`, 400)
	task := write("POST", "/tasks", `{"name":"first","command":"echo original","enabled":false,"schedule":"0 0 0 1 1 *"}`, 200)
	if task.ID == "" || task.Enabled == nil || *task.Enabled || es.GetScheduledCount() != 0 {
		t.Fatalf("disabled task scheduled: %+v", task)
	}
	path := "/tasks/" + task.ID
	write("PUT", path, `{"name":"first","command":"  "}`, 400)
	write("PUT", path, `{"name":"first","command":"echo updated","enabled":true}`, 200)
	pinned := write("PATCH", path, `{"pin_type":"top"}`, 200)
	if pinned.Command != "echo updated" || pinned.PinType != "top" || pinned.Enabled == nil || !*pinned.Enabled {
		t.Fatalf("pin overwrote task: %+v", pinned)
	}
	edited := write("PUT", path, `{"name":"first","command":"echo again"}`, 200)
	if edited.PinType != "top" || edited.Enabled == nil || !*edited.Enabled {
		t.Fatal("edit reset flags")
	}
	write("PATCH", path, `{"pin_type":"other"}`, 400)

	// 测试库没有标签存储表，关联写入失败时命令也应回滚。
	write("PUT", path, `{"name":"first","command":"echo rollback","tags":"missing"}`, 500)
	if saved := tc.taskService.GetTaskByID(task.ID); saved == nil || saved.Command != "echo again" {
		t.Fatalf("partial update: %+v", saved)
	}
}

func TestWebhook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX shell")
	}
	r, tc, dir := taskTestRouter(t)
	es, db := tc.executorService, database.DB
	var err error
	post := func(path, body, header, value string, want int) string {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", "private")
		req.Header.Set("X-Gitlab-Event", "Push Hook")
		if header != "" {
			req.Header.Set(header, value)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	for _, extra := range []string{`"webhook_delay":86401`, `"webhook_delay":-1`, `"type":"app"`, `"agent_id":"legacy"`} {
		post("/tasks", `{"name":"bad","command":"true","trigger_type":"webhook",`+extra+"}", "", "", 400)
	}
	command := `cat "$WEBHOOK_REQUEST_FILE" > "$WEBHOOK_REQUEST_ID.json"; echo "$WEBHOOK_REQUEST_FILE" >> paths`
	body, _ := json.Marshal(gin.H{"name": "hook", "command": command, "work_dir": dir, "trigger_type": "webhook", "webhook_delay": 1, "schedule": "* * * * *"})
	var created struct{ Data models.Task }
	if err = json.Unmarshal([]byte(post("/tasks", string(body), "", "", 200)), &created); err != nil {
		t.Fatal(err)
	}
	id := created.Data.ID
	if id == "" || created.Data.WebhookDelay != 1 || created.Data.Schedule != "" || es.GetScheduledCount() != 0 {
		t.Fatal("invalid task", created)
	}
	rotate := func() string {
		var res struct{ Data struct{ Secret string } }
		if err := json.Unmarshal([]byte(post("/tasks/"+id+"/webhook-secret", "", "", "", 200)), &res); err != nil || res.Data.Secret == "" {
			t.Fatal("missing secret")
		}
		return res.Data.Secret
	}
	url := "/webhook/tasks/" + id + "/trigger?source=test"
	post(url, "", "", "", 401)
	key := rotate()
	post(url, "", "X-Webhook-Token", "invalid", 401)
	post(url, strings.Repeat("x", 1<<20+1), "X-Webhook-Token", key, 413)
	post(url, "\xff", "X-Webhook-Token", key, 415)
	post(url, "old", "Authorization", "Bearer "+key, 202)
	oldKey := key
	key = rotate()
	post(url, "", "X-Webhook-Token", oldKey, 401)
	start := time.Now()
	var accepted struct {
		ID string `json:"execution_id"`
	}
	raw := " test\n原文 "
	if err = json.Unmarshal([]byte(post(url, raw, "X-Gitlab-Token", key, 202)), &accepted); err != nil || accepted.ID == "" {
		t.Fatal("missing execution id")
	}
	wait := func() {
		t.Helper()
		tc.webhooks.mu.Lock()
		lane := tc.webhooks.lanes[id]
		var done chan struct{}
		if lane != nil {
			done = lane.tail
		}
		tc.webhooks.mu.Unlock()
		if done != nil {
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("webhook did not finish")
			}
		}
	}
	wait()
	if time.Since(start) < time.Second {
		t.Fatal("ran early")
	}
	data, err := os.ReadFile(filepath.Join(dir, accepted.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var payload webhookRequest
	if json.Unmarshal(data, &payload) != nil || payload.Body != raw || payload.Query != "source=test" || len(payload.Headers["x-gitlab-event"]) != 1 || strings.Contains(string(data), key) || strings.Contains(string(data), "private") {
		t.Fatalf("invalid request file %s", data)
	}
	paths, err := os.ReadFile(filepath.Join(dir, "paths"))
	if err != nil || strings.Count(string(paths), "\n") != 1 {
		t.Fatalf("unexpected executions: %s %v", paths, err)
	}
	if _, err = os.Stat(strings.TrimSpace(string(paths))); !os.IsNotExist(err) {
		t.Fatal("request file leaked")
	}
	db.Model(&models.Task{}).Where("id = ?", id).Update("webhook_delay", 0)
	post(url, "now", "Authorization", "Bearer "+key, 202)
	wait()
	paths, err = os.ReadFile(filepath.Join(dir, "paths"))
	if err != nil || strings.Count(string(paths), "\n") != 2 {
		t.Fatal("immediate webhook failed")
	}
	db.Model(&models.Task{}).Where("id = ?", id).Update("enabled", false)
	post(url, "", "X-Webhook-Token", key, 403)
}

func TestWebhookQueue(t *testing.T) {
	var q webhookQueue
	hold := make(chan struct{})
	order := make(chan int, 16)
	for i := range 16 {
		if !q.submit("a", time.Now(), func() { <-hold; order <- i }) {
			t.Fatal("rejected too early")
		}
	}
	if q.submit("a", time.Now(), func() {}) {
		t.Fatal("accepted over capacity")
	}
	other := make(chan struct{})
	if !q.submit("b", time.Now(), func() { close(other) }) {
		t.Fatal("unrelated task refused")
	}
	select {
	case <-other:
	case <-time.After(time.Second):
		t.Fatal("unrelated task blocked")
	}
	close(hold)
	for i := range 16 {
		if <-order != i {
			t.Fatal("incorrect execution order")
		}
	}
}
