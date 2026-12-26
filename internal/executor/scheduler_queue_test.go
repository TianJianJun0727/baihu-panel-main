package executor

import (
	"context"
	"io"
	"testing"
	"time"
)

func TestQueueAdmission(t *testing.T) {
	s := NewScheduler(SchedulerConfig{WorkerCount: 1, QueueSize: 1, RateInterval: time.Millisecond}, nil)
	ran := make(chan string, 2)
	s.SetExecutor(func(_ context.Context, req *ExecutionRequest, _, _ io.Writer) (*Result, error) {
		ran <- req.TaskID
		return &Result{Status: string(TaskStatusSuccess)}, nil
	})
	req := &ExecutionRequest{SingleInstance: true, TaskID: "first"}
	if err := s.Enqueue(req); err != nil {
		t.Fatal(err)
	}
	if !s.IsPending("first") {
		t.Fatal("queued task not marked pending")
	}
	if s.Enqueue(&ExecutionRequest{TaskID: "overflow"}) == nil || s.IsPending("overflow") {
		t.Fatal("full queue admitted a task")
	}
	s.Start()
	defer s.Stop()
	select {
	case id := <-ran:
		if id != "first" {
			t.Fatal(id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queued task never executed")
	}
	deadline := time.Now().Add(time.Second)
	for s.IsPending("first") && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if s.IsPending("first") {
		t.Fatal("completed task still pending")
	}
	s.Stop()
	if s.Enqueue(req) == nil {
		t.Fatal("stopped scheduler admitted a task")
	}
}

func TestSingleInstanceIncludesQueuedTasks(t *testing.T) {
	s := NewScheduler(SchedulerConfig{QueueSize: 2}, nil)
	defer s.Stop()
	for i := 0; i < 2; i++ {
		err := s.Enqueue(&ExecutionRequest{TaskID: "same", SingleInstance: true})
		if (err == nil) != (i == 0) {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
}
