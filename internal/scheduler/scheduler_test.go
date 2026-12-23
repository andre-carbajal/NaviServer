package scheduler

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

func TestParseCronAndNext(t *testing.T) {
	base := time.Date(2026, 3, 15, 10, 30, 45, 0, time.UTC) // Sunday

	tests := []struct {
		expr string
		want time.Time
	}{
		{"* * * * *", time.Date(2026, 3, 15, 10, 31, 0, 0, time.UTC)},
		{"*/15 * * * *", time.Date(2026, 3, 15, 10, 45, 0, 0, time.UTC)},
		{"0 12 * * *", time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)},
		{"5-10/2 11 * * *", time.Date(2026, 3, 15, 11, 5, 0, 0, time.UTC)},
		{"0,30 11,12 * * *", time.Date(2026, 3, 15, 11, 0, 0, 0, time.UTC)},
		{"@hourly", time.Date(2026, 3, 15, 11, 0, 0, 0, time.UTC)},
		{"@daily", time.Date(2026, 3, 16, 0, 0, 0, 0, time.UTC)},
		{"@weekly", time.Date(2026, 3, 22, 0, 0, 0, 0, time.UTC)},
		{"0 0 * * 7", time.Date(2026, 3, 22, 0, 0, 0, 0, time.UTC)},
	}

	for _, tc := range tests {
		spec, err := ParseCron(tc.expr)
		if err != nil {
			t.Fatalf("ParseCron(%q) unexpected error: %v", tc.expr, err)
		}
		got := spec.Next(base)
		if !got.Equal(tc.want) {
			t.Errorf("ParseCron(%q).Next(%v) = %v, want %v", tc.expr, base, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"* * *",
		"* * * * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * * 13 *",
		"* * * * 8",
		"*/0 * * * *",
		"10-5 * * * *",
		"abc * * * *",
	}
	for _, expr := range invalid {
		if _, err := ParseCron(expr); err == nil {
			t.Errorf("ParseCron(%q) expected error, got nil", expr)
		}
	}
}

type fakeController struct {
	mu      sync.Mutex
	running bool
	actions []string
	failCmd string
}

func (f *fakeController) IsRunning(string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running
}

func (f *fakeController) SendCommand(_ string, cmd string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, "cmd:"+cmd)
	if f.failCmd != "" && cmd == f.failCmd {
		return errors.New("command failed")
	}
	return nil
}

func (f *fakeController) StartServer(string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, "power:start")
	return nil
}

func (f *fakeController) StopServer(string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, "power:stop")
	return nil
}

func (f *fakeController) RestartServer(string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, "power:restart")
	return nil
}

type fakeBackupCreator struct {
	mu      sync.Mutex
	backups []string
	err     error
}

func (f *fakeBackupCreator) CreateBackup(_ context.Context, _ string, name, _ string, _ chan<- domain.ProgressEvent) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.backups = append(f.backups, name)
	return name + ".zip", f.err
}

func newTestStore(t *testing.T) *storage.GormStore {
	t.Helper()
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestSchedulerTaskChainDelayAndEvents(t *testing.T) {
	store := newTestStore(t)
	ctrl := &fakeController{running: true}
	backups := &fakeBackupCreator{}

	sched := NewScheduler(store, ctrl, backups)
	var delays []time.Duration
	sched.Sleep = func(_ context.Context, d time.Duration) error {
		delays = append(delays, d)
		return nil
	}
	var events []string
	sched.OnEvent = func(ev, _ string, _ map[string]any) {
		events = append(events, ev)
	}

	s := &domain.Schedule{
		ID:             "sched-1",
		ServerID:       "srv-1",
		Name:           "Nightly Maintenance",
		CronExpression: "@daily",
		Enabled:        true,
		OnlyWhenOnline: true,
		Tasks: []domain.ScheduleTask{
			{SequenceOrder: 0, Action: domain.ScheduleActionSendCommand, Payload: "say Backing up in 5s"},
			{SequenceOrder: 1, Action: domain.ScheduleActionDelay, Payload: "5"},
			{SequenceOrder: 2, Action: domain.ScheduleActionCreateBackup, Payload: "nightly"},
			{SequenceOrder: 3, Action: domain.ScheduleActionPowerAction, Payload: "restart"},
		},
	}
	if err := store.CreateSchedule(s); err != nil {
		t.Fatal(err)
	}

	run := sched.ExecuteSync(context.Background(), s, domain.ScheduleTriggerManual)
	if run.Status != domain.ScheduleStatusSuccess {
		t.Fatalf("expected success, got %s (%s)", run.Status, run.ErrorMessage)
	}
	if run.TasksExecuted != 4 {
		t.Fatalf("expected 4 tasks executed, got %d", run.TasksExecuted)
	}
	if !reflect.DeepEqual(ctrl.actions, []string{"cmd:say Backing up in 5s", "power:restart"}) {
		t.Fatalf("unexpected controller actions: %v", ctrl.actions)
	}
	if !reflect.DeepEqual(backups.backups, []string{"nightly"}) {
		t.Fatalf("unexpected backups: %v", backups.backups)
	}
	if !reflect.DeepEqual(delays, []time.Duration{5 * time.Second}) {
		t.Fatalf("unexpected delays: %v", delays)
	}
	if !reflect.DeepEqual(events, []string{domain.WebhookEventScheduleCompleted}) {
		t.Fatalf("unexpected events: %v", events)
	}
}

func TestSchedulerOnlyWhenOnlineSkipsOfflineServer(t *testing.T) {
	store := newTestStore(t)
	ctrl := &fakeController{running: false}
	sched := NewScheduler(store, ctrl, nil)

	s := &domain.Schedule{
		ID:             "sched-offline",
		ServerID:       "srv-1",
		Name:           "Online Only",
		CronExpression: "@hourly",
		Enabled:        true,
		OnlyWhenOnline: true,
		Tasks: []domain.ScheduleTask{
			{SequenceOrder: 0, Action: domain.ScheduleActionSendCommand, Payload: "say hi"},
		},
	}
	if err := store.CreateSchedule(s); err != nil {
		t.Fatal(err)
	}

	run := sched.ExecuteSync(context.Background(), s, domain.ScheduleTriggerCron)
	if run.Status != domain.ScheduleStatusSkipped {
		t.Fatalf("expected skipped, got %s", run.Status)
	}
	if run.TasksExecuted != 0 || len(ctrl.actions) != 0 {
		t.Fatalf("expected 0 tasks executed, got %d actions=%v", run.TasksExecuted, ctrl.actions)
	}
}

func TestSchedulerContinueOnFailureBehavior(t *testing.T) {
	store := newTestStore(t)

	// Case 1: continue_on_failure = false aborts chain and emits schedule.failed
	ctrl1 := &fakeController{running: true, failCmd: "boom"}
	sched1 := NewScheduler(store, ctrl1, nil)
	var ev1 []string
	sched1.OnEvent = func(ev, _ string, _ map[string]any) { ev1 = append(ev1, ev) }

	s1 := &domain.Schedule{
		ID:             "sched-abort",
		ServerID:       "srv-1",
		Name:           "Abort On Error",
		CronExpression: "@hourly",
		Enabled:        true,
		Tasks: []domain.ScheduleTask{
			{SequenceOrder: 0, Action: domain.ScheduleActionSendCommand, Payload: "boom", ContinueOnFailure: false},
			{SequenceOrder: 1, Action: domain.ScheduleActionSendCommand, Payload: "after"},
		},
	}
	if err := store.CreateSchedule(s1); err != nil {
		t.Fatal(err)
	}
	run1 := sched1.ExecuteSync(context.Background(), s1, domain.ScheduleTriggerManual)
	if run1.Status != domain.ScheduleStatusFailed || run1.TasksExecuted != 1 {
		t.Fatalf("expected failed after 1 task, got status=%s tasks=%d", run1.Status, run1.TasksExecuted)
	}
	if !reflect.DeepEqual(ev1, []string{domain.WebhookEventScheduleFailed}) {
		t.Fatalf("expected schedule.failed, got %v", ev1)
	}

	// Case 2: continue_on_failure = true continues executing remaining tasks
	ctrl2 := &fakeController{running: true, failCmd: "boom"}
	sched2 := NewScheduler(store, ctrl2, nil)
	s2 := &domain.Schedule{
		ID:             "sched-continue",
		ServerID:       "srv-1",
		Name:           "Continue On Error",
		CronExpression: "@hourly",
		Enabled:        true,
		Tasks: []domain.ScheduleTask{
			{SequenceOrder: 0, Action: domain.ScheduleActionSendCommand, Payload: "boom", ContinueOnFailure: true},
			{SequenceOrder: 1, Action: domain.ScheduleActionSendCommand, Payload: "after"},
		},
	}
	if err := store.CreateSchedule(s2); err != nil {
		t.Fatal(err)
	}
	run2 := sched2.ExecuteSync(context.Background(), s2, domain.ScheduleTriggerManual)
	if run2.Status != domain.ScheduleStatusSuccess || run2.TasksExecuted != 2 {
		t.Fatalf("expected success with 2 tasks, got status=%s tasks=%d", run2.Status, run2.TasksExecuted)
	}
	if !reflect.DeepEqual(ctrl2.actions, []string{"cmd:boom", "cmd:after"}) {
		t.Fatalf("expected both commands attempted, got %v", ctrl2.actions)
	}
}
