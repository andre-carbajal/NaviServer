package scheduler

import (
	"context"
	"time"

	"naviserver/internal/domain"

	"github.com/google/uuid"
)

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
