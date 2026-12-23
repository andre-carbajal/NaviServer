package storage

import (
	"errors"
	"sort"
	"time"

	"naviserver/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ScheduleRecord struct {
	ID             string `gorm:"primaryKey"`
	ServerID       string `gorm:"index;not null"`
	Name           string `gorm:"not null"`
	CronExpression string `gorm:"not null"`
	Enabled        bool   `gorm:"not null;default:true"`
	OnlyWhenOnline bool   `gorm:"not null;default:false"`
	LastRunAt      *time.Time
	NextRunAt      *time.Time `gorm:"index"`
	LastStatus     string     `gorm:"not null;default:'idle'"`
	CreatedAt      time.Time  `gorm:"not null"`
	UpdatedAt      time.Time  `gorm:"not null"`
}

func (ScheduleRecord) TableName() string {
	return "schedules"
}

type ScheduleTaskRecord struct {
	ID                string `gorm:"primaryKey"`
	ScheduleID        string `gorm:"index;not null"`
	SequenceOrder     int    `gorm:"not null;default:0"`
	Action            string `gorm:"not null"`
	Payload           string `gorm:"not null;default:''"`
	ContinueOnFailure bool   `gorm:"not null;default:false"`
}

func (ScheduleTaskRecord) TableName() string {
	return "schedule_tasks"
}

type ScheduleRunRecord struct {
	ID            string     `gorm:"primaryKey"`
	ScheduleID    string     `gorm:"index;not null"`
	ServerID      string     `gorm:"index;not null"`
	Status        string     `gorm:"not null"`
	Trigger       string     `gorm:"not null"`
	StartedAt     time.Time  `gorm:"index;not null"`
	FinishedAt    *time.Time
	ErrorMessage  string `gorm:"not null;default:''"`
	TasksExecuted int    `gorm:"not null;default:0"`
}

func (ScheduleRunRecord) TableName() string {
	return "schedule_runs"
}

func (s *GormStore) CreateSchedule(sched *domain.Schedule) error {
	now := time.Now().UTC()
	if sched.ID == "" {
		sched.ID = uuid.NewString()
	}
	if sched.LastStatus == "" {
		sched.LastStatus = domain.ScheduleStatusIdle
	}
	if sched.CreatedAt.IsZero() {
		sched.CreatedAt = now
	}
	sched.UpdatedAt = now

	return s.db.Transaction(func(tx *gorm.DB) error {
		rec := &ScheduleRecord{
			ID:             sched.ID,
			ServerID:       sched.ServerID,
			Name:           sched.Name,
			CronExpression: sched.CronExpression,
			Enabled:        sched.Enabled,
			OnlyWhenOnline: sched.OnlyWhenOnline,
			LastRunAt:      sched.LastRunAt,
			NextRunAt:      sched.NextRunAt,
			LastStatus:     sched.LastStatus,
			CreatedAt:      sched.CreatedAt,
			UpdatedAt:      sched.UpdatedAt,
		}
		if err := tx.Create(rec).Error; err != nil {
			return err
		}

		for i := range sched.Tasks {
			if sched.Tasks[i].ID == "" {
				sched.Tasks[i].ID = uuid.NewString()
			}
			sched.Tasks[i].ScheduleID = sched.ID
			taskRec := &ScheduleTaskRecord{
				ID:                sched.Tasks[i].ID,
				ScheduleID:        sched.ID,
				SequenceOrder:     sched.Tasks[i].SequenceOrder,
				Action:            sched.Tasks[i].Action,
				Payload:           sched.Tasks[i].Payload,
				ContinueOnFailure: sched.Tasks[i].ContinueOnFailure,
			}
			if err := tx.Create(taskRec).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GormStore) GetSchedule(id string) (*domain.Schedule, error) {
	var rec ScheduleRecord
	if err := s.db.First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	tasks, err := s.listTasksForSchedules([]string{rec.ID})
	if err != nil {
		return nil, err
	}
	return scheduleRecordToDomain(rec, tasks[rec.ID]), nil
}

func (s *GormStore) ListSchedulesByServer(serverID string) ([]domain.Schedule, error) {
	var recs []ScheduleRecord
	if err := s.db.Where("server_id = ?", serverID).Order("created_at asc").Find(&recs).Error; err != nil {
		return nil, err
	}
	return s.hydrateSchedules(recs)
}

func (s *GormStore) ListAllEnabledSchedules() ([]domain.Schedule, error) {
	var recs []ScheduleRecord
	if err := s.db.Where("enabled = ?", true).Order("created_at asc").Find(&recs).Error; err != nil {
		return nil, err
	}
	return s.hydrateSchedules(recs)
}

func (s *GormStore) hydrateSchedules(recs []ScheduleRecord) ([]domain.Schedule, error) {
	if len(recs) == 0 {
		return []domain.Schedule{}, nil
	}
	ids := make([]string, len(recs))
	for i, r := range recs {
		ids[i] = r.ID
	}
	taskMap, err := s.listTasksForSchedules(ids)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Schedule, 0, len(recs))
	for _, r := range recs {
		out = append(out, *scheduleRecordToDomain(r, taskMap[r.ID]))
	}
	return out, nil
}

func (s *GormStore) listTasksForSchedules(scheduleIDs []string) (map[string][]domain.ScheduleTask, error) {
	result := make(map[string][]domain.ScheduleTask, len(scheduleIDs))
	if len(scheduleIDs) == 0 {
		return result, nil
	}
	var recs []ScheduleTaskRecord
	if err := s.db.Where("schedule_id IN ?", scheduleIDs).Order("sequence_order asc").Find(&recs).Error; err != nil {
		return nil, err
	}
	for _, r := range recs {
		result[r.ScheduleID] = append(result[r.ScheduleID], domain.ScheduleTask{
			ID:                r.ID,
			ScheduleID:        r.ScheduleID,
			SequenceOrder:     r.SequenceOrder,
			Action:            r.Action,
			Payload:           r.Payload,
			ContinueOnFailure: r.ContinueOnFailure,
		})
	}
	for id := range result {
		sort.Slice(result[id], func(i, j int) bool {
			return result[id][i].SequenceOrder < result[id][j].SequenceOrder
		})
	}
	return result, nil
}

func scheduleRecordToDomain(rec ScheduleRecord, tasks []domain.ScheduleTask) *domain.Schedule {
	if tasks == nil {
		tasks = []domain.ScheduleTask{}
	}
	status := rec.LastStatus
	if status == "" {
		status = domain.ScheduleStatusIdle
	}
	return &domain.Schedule{
		ID:             rec.ID,
		ServerID:       rec.ServerID,
		Name:           rec.Name,
		CronExpression: rec.CronExpression,
		Enabled:        rec.Enabled,
		OnlyWhenOnline: rec.OnlyWhenOnline,
		LastRunAt:      rec.LastRunAt,
		NextRunAt:      rec.NextRunAt,
		LastStatus:     status,
		Tasks:          tasks,
		CreatedAt:      rec.CreatedAt,
		UpdatedAt:      rec.UpdatedAt,
	}
}

func (s *GormStore) UpdateSchedule(sched *domain.Schedule) error {
	sched.UpdatedAt = time.Now().UTC()
	return s.db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"name":             sched.Name,
			"cron_expression":  sched.CronExpression,
			"enabled":          sched.Enabled,
			"only_when_online": sched.OnlyWhenOnline,
			"next_run_at":      sched.NextRunAt,
			"updated_at":       sched.UpdatedAt,
		}
		res := tx.Model(&ScheduleRecord{}).Where("id = ?", sched.ID).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("schedule not found")
		}

		if err := tx.Delete(&ScheduleTaskRecord{}, "schedule_id = ?", sched.ID).Error; err != nil {
			return err
		}
		for i := range sched.Tasks {
			if sched.Tasks[i].ID == "" {
				sched.Tasks[i].ID = uuid.NewString()
			}
			sched.Tasks[i].ScheduleID = sched.ID
			taskRec := &ScheduleTaskRecord{
				ID:                sched.Tasks[i].ID,
				ScheduleID:        sched.ID,
				SequenceOrder:     sched.Tasks[i].SequenceOrder,
				Action:            sched.Tasks[i].Action,
				Payload:           sched.Tasks[i].Payload,
				ContinueOnFailure: sched.Tasks[i].ContinueOnFailure,
			}
			if err := tx.Create(taskRec).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GormStore) UpdateScheduleRunState(id string, lastRunAt, nextRunAt *time.Time, lastStatus string) error {
	updates := map[string]any{
		"updated_at": time.Now().UTC(),
	}
	if lastRunAt != nil {
		updates["last_run_at"] = lastRunAt
	}
	if nextRunAt != nil {
		updates["next_run_at"] = nextRunAt
	}
	if lastStatus != "" {
		updates["last_status"] = lastStatus
	}
	return s.db.Model(&ScheduleRecord{}).Where("id = ?", id).Updates(updates).Error
}

func (s *GormStore) DeleteSchedule(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&ScheduleTaskRecord{}, "schedule_id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Delete(&ScheduleRunRecord{}, "schedule_id = ?", id).Error; err != nil {
			return err
		}
		res := tx.Delete(&ScheduleRecord{}, "id = ?", id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("schedule not found")
		}
		return nil
	})
}

func (s *GormStore) CreateScheduleRun(run *domain.ScheduleRun) error {
	if run.ID == "" {
		run.ID = uuid.NewString()
	}
	if run.StartedAt.IsZero() {
		run.StartedAt = time.Now().UTC()
	}
	rec := &ScheduleRunRecord{
		ID:            run.ID,
		ScheduleID:    run.ScheduleID,
		ServerID:      run.ServerID,
		Status:        run.Status,
		Trigger:       run.Trigger,
		StartedAt:     run.StartedAt,
		FinishedAt:    run.FinishedAt,
		ErrorMessage:  run.ErrorMessage,
		TasksExecuted: run.TasksExecuted,
	}
	return s.db.Create(rec).Error
}

func (s *GormStore) UpdateScheduleRun(run *domain.ScheduleRun) error {
	return s.db.Model(&ScheduleRunRecord{}).Where("id = ?", run.ID).Updates(map[string]any{
		"status":         run.Status,
		"finished_at":    run.FinishedAt,
		"error_message":  run.ErrorMessage,
		"tasks_executed": run.TasksExecuted,
	}).Error
}

func (s *GormStore) ListScheduleRuns(scheduleID string, limit int) ([]domain.ScheduleRun, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var recs []ScheduleRunRecord
	if err := s.db.Where("schedule_id = ?", scheduleID).Order("started_at desc").Limit(limit).Find(&recs).Error; err != nil {
		return nil, err
	}
	runs := make([]domain.ScheduleRun, 0, len(recs))
	for _, r := range recs {
		runs = append(runs, domain.ScheduleRun{
			ID:            r.ID,
			ScheduleID:    r.ScheduleID,
			ServerID:      r.ServerID,
			Status:        r.Status,
			Trigger:       r.Trigger,
			StartedAt:     r.StartedAt,
			FinishedAt:    r.FinishedAt,
			ErrorMessage:  r.ErrorMessage,
			TasksExecuted: r.TasksExecuted,
		})
	}
	return runs, nil
}
