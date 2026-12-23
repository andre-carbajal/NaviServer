package domain

import "time"

const (
	ScheduleStatusIdle    = "idle"
	ScheduleStatusRunning = "running"
	ScheduleStatusSuccess = "success"
	ScheduleStatusFailed  = "failed"
	ScheduleStatusSkipped = "skipped"

	ScheduleTriggerCron   = "cron"
	ScheduleTriggerManual = "manual"

	ScheduleActionSendCommand  = "send_command"
	ScheduleActionPowerAction  = "power_action"
	ScheduleActionCreateBackup = "create_backup"
	ScheduleActionDelay        = "delay"
)

func IsValidScheduleAction(action string) bool {
	switch action {
	case ScheduleActionSendCommand, ScheduleActionPowerAction, ScheduleActionCreateBackup, ScheduleActionDelay:
		return true
	default:
		return false
	}
}

type Schedule struct {
	ID             string         `json:"id"`
	ServerID       string         `json:"server_id"`
	Name           string         `json:"name"`
	CronExpression string         `json:"cron_expression"`
	Enabled        bool           `json:"enabled"`
	OnlyWhenOnline bool           `json:"only_when_online"`
	LastRunAt      *time.Time     `json:"last_run_at"`
	NextRunAt      *time.Time     `json:"next_run_at"`
	LastStatus     string         `json:"last_status"`
	Tasks          []ScheduleTask `json:"tasks"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type ScheduleTask struct {
	ID                string `json:"id"`
	ScheduleID        string `json:"schedule_id"`
	SequenceOrder     int    `json:"sequence_order"`
	Action            string `json:"action"`
	Payload           string `json:"payload"`
	ContinueOnFailure bool   `json:"continue_on_failure"`
}

type ScheduleRun struct {
	ID            string     `json:"id"`
	ScheduleID    string     `json:"schedule_id"`
	ServerID      string     `json:"server_id"`
	Status        string     `json:"status"`
	Trigger       string     `json:"trigger"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	ErrorMessage  string     `json:"error_message"`
	TasksExecuted int        `json:"tasks_executed"`
}
