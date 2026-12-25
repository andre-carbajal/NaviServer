package scheduler

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/logging"

	"github.com/google/uuid"
)

type Store interface {
	GetSchedule(id string) (*domain.Schedule, error)
	ListAllEnabledSchedules() ([]domain.Schedule, error)
	UpdateScheduleRunState(id string, lastRunAt, nextRunAt *time.Time, lastStatus string) error
	CreateScheduleRun(run *domain.ScheduleRun) error
	UpdateScheduleRun(run *domain.ScheduleRun) error
}

type ServerController interface {
	IsRunning(serverID string) bool
	SendCommand(serverID, cmd string) error
	StartServer(serverID string) error
	StopServer(serverID string) error
	RestartServer(serverID string) error
}

type BackupCreator interface {
	CreateBackup(ctx context.Context, serverID, backupName, userID string, progress chan<- domain.ProgressEvent) (string, error)
}

type Scheduler struct {
	store        Store
	controller   ServerController
	backups      BackupCreator
	TickInterval time.Duration
	Sleep        func(ctx context.Context, d time.Duration) error
	OnEvent      func(event, serverID string, data map[string]any)

	mu         sync.Mutex
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	activeRuns map[string]struct{}
}

func NewScheduler(store Store, controller ServerController, backups BackupCreator) *Scheduler {
	return &Scheduler{
		store:        store,
		controller:   controller,
		backups:      backups,
		TickInterval: 15 * time.Second,
		activeRuns:   make(map[string]struct{}),
	}
}

func (s *Scheduler) Start(parent context.Context) {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	s.ctx, s.cancel = context.WithCancel(parent)
	tickInterval := s.TickInterval
	if tickInterval <= 0 {
		tickInterval = 15 * time.Second
	}
	ctx := s.ctx
	s.wg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(tickInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.Tick(ctx, time.Now().UTC())
			}
		}
	}()
}

func (s *Scheduler) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Scheduler) Tick(ctx context.Context, now time.Time) {
	if s.store == nil {
		return
	}
	schedules, err := s.store.ListAllEnabledSchedules()
	if err != nil {
		logging.Component("schedule").Error("failed to list enabled schedules", "error", err)
		return
	}

	for i := range schedules {
		sched := schedules[i]
		spec, err := ParseCron(sched.CronExpression)
		if err != nil {
			logging.Component("schedule").Warn("invalid cron expression", "schedule", sched.ID, "name", sched.Name, "error", err)
			continue
		}

		if sched.NextRunAt == nil {
			next := spec.Next(now)
			if !next.IsZero() {
				if err := s.store.UpdateScheduleRunState(sched.ID, nil, &next, ""); err != nil {
					logging.Component("schedule").Warn("failed to initialize next run time", "schedule", sched.ID, "error", err)
				}
			}
			continue
		}

		if now.Before(*sched.NextRunAt) {
			continue
		}

		if !s.tryAcquireRun(sched.ID) {
			continue
		}

		next := spec.Next(now)
		var nextPtr *time.Time
		if !next.IsZero() {
			nextPtr = &next
		}
		if err := s.store.UpdateScheduleRunState(sched.ID, nil, nextPtr, domain.ScheduleStatusRunning); err != nil {
			logging.Component("schedule").Warn("failed to update schedule running state", "schedule", sched.ID, "error", err)
		}

		run := &domain.ScheduleRun{
			ID:         uuid.NewString(),
			ScheduleID: sched.ID,
			ServerID:   sched.ServerID,
			Status:     domain.ScheduleStatusRunning,
			Trigger:    domain.ScheduleTriggerCron,
			StartedAt:  now,
		}
		if err := s.store.CreateScheduleRun(run); err != nil {
			s.releaseRun(sched.ID)
			logging.Component("schedule").Error("failed to create schedule run", "schedule", sched.ID, "error", err)
			continue
		}

		s.wg.Add(1)
		go func(sc domain.Schedule, r *domain.ScheduleRun) {
			defer s.wg.Done()
			defer s.releaseRun(sc.ID)
			s.executeRun(ctx, &sc, r)
		}(sched, run)
	}
}

func (s *Scheduler) TriggerManual(scheduleID string) (*domain.ScheduleRun, error) {
	if s.store == nil {
		return nil, fmt.Errorf("scheduler store unavailable")
	}
	sched, err := s.store.GetSchedule(scheduleID)
	if err != nil {
		return nil, err
	}
	if sched == nil {
		return nil, fmt.Errorf("schedule not found")
	}

	if !s.tryAcquireRun(sched.ID) {
		return nil, fmt.Errorf("schedule is already running")
	}

	now := time.Now().UTC()
	run := &domain.ScheduleRun{
		ID:         uuid.NewString(),
		ScheduleID: sched.ID,
		ServerID:   sched.ServerID,
		Status:     domain.ScheduleStatusRunning,
		Trigger:    domain.ScheduleTriggerManual,
		StartedAt:  now,
	}
	if err := s.store.CreateScheduleRun(run); err != nil {
		s.releaseRun(sched.ID)
		return nil, err
	}

	_ = s.store.UpdateScheduleRunState(sched.ID, nil, nil, domain.ScheduleStatusRunning)

	s.mu.Lock()
	runCtx := s.ctx
	s.mu.Unlock()
	if runCtx == nil {
		runCtx = context.Background()
	}

	s.wg.Add(1)
	go func(sc domain.Schedule, r *domain.ScheduleRun) {
		defer s.wg.Done()
		defer s.releaseRun(sc.ID)
		s.executeRun(runCtx, &sc, r)
	}(*sched, run)

	return run, nil
}

// ExecuteSync runs a schedule synchronously and returns the resulting ScheduleRun.
// Useful for deterministic testing.
func (s *Scheduler) ExecuteSync(ctx context.Context, sched *domain.Schedule, trigger string) *domain.ScheduleRun {
	now := time.Now().UTC()
	run := &domain.ScheduleRun{
		ID:         uuid.NewString(),
		ScheduleID: sched.ID,
		ServerID:   sched.ServerID,
		Status:     domain.ScheduleStatusRunning,
		Trigger:    trigger,
		StartedAt:  now,
	}
	if s.store != nil {
		_ = s.store.CreateScheduleRun(run)
	}
	s.executeRun(ctx, sched, run)
	return run
}

func (s *Scheduler) executeRun(ctx context.Context, sched *domain.Schedule, run *domain.ScheduleRun) {
	schedLog := logging.Component("schedule")
	schedLog.Info("schedule run started", "schedule", sched.ID, "name", sched.Name, "server", sched.ServerID, "trigger", run.Trigger)
	finished := func(status, errMsg string, tasksExecuted int) {
		now := time.Now().UTC()
		run.Status = status
		run.FinishedAt = &now
		run.ErrorMessage = errMsg
		run.TasksExecuted = tasksExecuted

		if s.store != nil {
			if err := s.store.UpdateScheduleRun(run); err != nil {
				schedLog.Warn("failed to update schedule run record", "schedule", sched.ID, "run", run.ID, "error", err)
			}
			var nextPtr *time.Time
			if sched.Enabled {
				if spec, err := ParseCron(sched.CronExpression); err == nil {
					next := spec.Next(now)
					if !next.IsZero() {
						nextPtr = &next
					}
				}
			}
			schedStatus := status
			if schedStatus == domain.ScheduleStatusSkipped {
				schedStatus = domain.ScheduleStatusIdle
			}
			if err := s.store.UpdateScheduleRunState(sched.ID, &now, nextPtr, schedStatus); err != nil {
				schedLog.Warn("failed to update schedule run state", "schedule", sched.ID, "error", err)
			}
		}

		switch status {
		case domain.ScheduleStatusFailed:
			schedLog.Error("schedule run failed", "schedule", sched.ID, "name", sched.Name, "tasks", tasksExecuted, "error", errMsg)
		case domain.ScheduleStatusSkipped:
			schedLog.Info("schedule run skipped", "schedule", sched.ID, "name", sched.Name, "reason", errMsg)
		default:
			schedLog.Info("schedule run completed", "schedule", sched.ID, "name", sched.Name, "tasks", tasksExecuted)
		}

		if s.OnEvent != nil {
			switch status {
			case domain.ScheduleStatusSuccess:
				s.OnEvent(domain.WebhookEventScheduleCompleted, sched.ServerID, map[string]any{
					"schedule_id":    sched.ID,
					"schedule_name":  sched.Name,
					"run_id":         run.ID,
					"trigger":        run.Trigger,
					"tasks_executed": tasksExecuted,
				})
			case domain.ScheduleStatusFailed:
				s.OnEvent(domain.WebhookEventScheduleFailed, sched.ServerID, map[string]any{
					"schedule_id":    sched.ID,
					"schedule_name":  sched.Name,
					"run_id":         run.ID,
					"trigger":        run.Trigger,
					"tasks_executed": tasksExecuted,
					"error":          errMsg,
				})
			}
		}
	}

	if sched.OnlyWhenOnline && (s.controller == nil || !s.controller.IsRunning(sched.ServerID)) {
		finished(domain.ScheduleStatusSkipped, "server is offline", 0)
		return
	}

	tasks := make([]domain.ScheduleTask, len(sched.Tasks))
	copy(tasks, sched.Tasks)
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].SequenceOrder < tasks[j].SequenceOrder
	})

	tasksExecuted := 0
	var warnings []string

	for _, task := range tasks {
		if err := ctx.Err(); err != nil {
			finished(domain.ScheduleStatusFailed, err.Error(), tasksExecuted)
			return
		}

		err := s.executeTask(ctx, sched.ServerID, task)
		tasksExecuted++
		if err != nil {
			if !task.ContinueOnFailure {
				finished(domain.ScheduleStatusFailed, err.Error(), tasksExecuted)
				return
			}
			warnings = append(warnings, err.Error())
		}
	}

	finished(domain.ScheduleStatusSuccess, strings.Join(warnings, "; "), tasksExecuted)
}

func (s *Scheduler) executeTask(ctx context.Context, serverID string, task domain.ScheduleTask) error {
	switch task.Action {
	case domain.ScheduleActionSendCommand:
		if s.controller == nil {
			return fmt.Errorf("server controller unavailable")
		}
		if strings.TrimSpace(task.Payload) == "" {
			return fmt.Errorf("command payload is empty")
		}
		return s.controller.SendCommand(serverID, task.Payload)

	case domain.ScheduleActionPowerAction:
		if s.controller == nil {
			return fmt.Errorf("server controller unavailable")
		}
		switch strings.ToLower(strings.TrimSpace(task.Payload)) {
		case "start":
			return s.controller.StartServer(serverID)
		case "stop":
			return s.controller.StopServer(serverID)
		case "restart":
			return s.controller.RestartServer(serverID)
		default:
			return fmt.Errorf("invalid power action: %q", task.Payload)
		}

	case domain.ScheduleActionCreateBackup:
		if s.backups == nil {
			return fmt.Errorf("backup manager unavailable")
		}
		_, err := s.backups.CreateBackup(ctx, serverID, strings.TrimSpace(task.Payload), "schedule", nil)
		return err

	case domain.ScheduleActionDelay:
		seconds, err := strconv.Atoi(strings.TrimSpace(task.Payload))
		if err != nil || seconds < 0 {
			return fmt.Errorf("invalid delay seconds: %q", task.Payload)
		}
		dur := time.Duration(seconds) * time.Second
		if s.Sleep != nil {
			return s.Sleep(ctx, dur)
		}
		if dur == 0 {
			return nil
		}
		timer := time.NewTimer(dur)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}

	default:
		return fmt.Errorf("unsupported task action: %q", task.Action)
	}
}

func (s *Scheduler) tryAcquireRun(scheduleID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.activeRuns[scheduleID]; exists {
		return false
	}
	s.activeRuns[scheduleID] = struct{}{}
	return true
}

func (s *Scheduler) releaseRun(scheduleID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.activeRuns, scheduleID)
}
