package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/scheduler"

	"github.com/google/uuid"
)

type SchedulesHandler struct {
	*BaseHandler
}

type scheduleTaskRequest struct {
	ID                string `json:"id,omitempty"`
	SequenceOrder     int    `json:"sequence_order"`
	Action            string `json:"action"`
	Payload           string `json:"payload"`
	ContinueOnFailure bool   `json:"continue_on_failure"`
}

type scheduleRequest struct {
	Name           string                `json:"name"`
	CronExpression string                `json:"cron_expression"`
	Enabled        *bool                 `json:"enabled,omitempty"`
	OnlyWhenOnline bool                  `json:"only_when_online"`
	Tasks          []scheduleTaskRequest `json:"tasks"`
}

func validateScheduleRequest(req *scheduleRequest) (*scheduler.CronSpec, string) {
	req.Name = strings.TrimSpace(req.Name)
	req.CronExpression = strings.TrimSpace(req.CronExpression)
	if req.Name == "" {
		return nil, "name is required"
	}
	spec, err := scheduler.ParseCron(req.CronExpression)
	if err != nil {
		return nil, "invalid cron_expression: " + err.Error()
	}
	for i, t := range req.Tasks {
		if !domain.IsValidScheduleAction(t.Action) {
			return nil, "invalid task action at index " + strconv.Itoa(i)
		}
		switch t.Action {
		case domain.ScheduleActionSendCommand:
			if strings.TrimSpace(t.Payload) == "" {
				return nil, "send_command payload is required"
			}
		case domain.ScheduleActionPowerAction:
			p := strings.ToLower(strings.TrimSpace(t.Payload))
			if p != "start" && p != "stop" && p != "restart" {
				return nil, "power_action payload must be start, stop, or restart"
			}
		case domain.ScheduleActionDelay:
			sec, err := strconv.Atoi(strings.TrimSpace(t.Payload))
			if err != nil || sec < 0 || sec > 3600 {
				return nil, "delay payload must be an integer between 0 and 3600 seconds"
			}
		}
	}
	return spec, ""
}

func buildScheduleTasks(scheduleID string, reqTasks []scheduleTaskRequest) []domain.ScheduleTask {
	tasks := make([]domain.ScheduleTask, 0, len(reqTasks))
	for i, t := range reqTasks {
		order := t.SequenceOrder
		if order == 0 && i > 0 {
			order = i
		}
		id := t.ID
		if id == "" {
			id = uuid.NewString()
		}
		tasks = append(tasks, domain.ScheduleTask{
			ID:                id,
			ScheduleID:        scheduleID,
			SequenceOrder:     order,
			Action:            t.Action,
			Payload:           t.Payload,
			ContinueOnFailure: t.ContinueOnFailure,
		})
	}
	return tasks
}

func (h *SchedulesHandler) HandleListSchedules(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSchedulesManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	schedules, err := h.Store.ListSchedulesByServer(serverID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if schedules == nil {
		schedules = []domain.Schedule{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"schedules": schedules})
}

func (h *SchedulesHandler) HandleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSchedulesManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	srv, err := h.Store.GetServerByID(serverID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srv == nil {
		http.Error(w, "Server not found", http.StatusNotFound)
		return
	}

	var req scheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	spec, errMsg := validateScheduleRequest(&req)
	if errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	now := time.Now().UTC()
	var nextRun *time.Time
	if enabled {
		next := spec.Next(now)
		if !next.IsZero() {
			nextRun = &next
		}
	}

	scheduleID := uuid.NewString()
	sched := &domain.Schedule{
		ID:             scheduleID,
		ServerID:       serverID,
		Name:           req.Name,
		CronExpression: req.CronExpression,
		Enabled:        enabled,
		OnlyWhenOnline: req.OnlyWhenOnline,
		NextRunAt:      nextRun,
		LastStatus:     domain.ScheduleStatusIdle,
		Tasks:          buildScheduleTasks(scheduleID, req.Tasks),
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := h.Store.CreateSchedule(sched); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "schedule.create", "schedule", sched.ID, serverID, map[string]any{
		"name":            sched.Name,
		"cron_expression": sched.CronExpression,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"schedule": sched})
}

func (h *SchedulesHandler) HandleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	scheduleID := r.PathValue("scheduleId")
	if serverID == "" || scheduleID == "" {
		http.Error(w, "Missing server or schedule ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSchedulesManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	existing, err := h.Store.GetSchedule(scheduleID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil || existing.ServerID != serverID {
		http.Error(w, "Schedule not found", http.StatusNotFound)
		return
	}

	var req scheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	spec, errMsg := validateScheduleRequest(&req)
	if errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}

	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	var nextRun *time.Time
	if enabled {
		next := spec.Next(time.Now().UTC())
		if !next.IsZero() {
			nextRun = &next
		}
	}

	existing.Name = req.Name
	existing.CronExpression = req.CronExpression
	existing.Enabled = enabled
	existing.OnlyWhenOnline = req.OnlyWhenOnline
	existing.NextRunAt = nextRun
	existing.Tasks = buildScheduleTasks(scheduleID, req.Tasks)

	if err := h.Store.UpdateSchedule(existing); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "schedule.update", "schedule", existing.ID, serverID, map[string]any{
		"name":            existing.Name,
		"cron_expression": existing.CronExpression,
		"enabled":         existing.Enabled,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"schedule": existing})
}

func (h *SchedulesHandler) HandleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	scheduleID := r.PathValue("scheduleId")
	if serverID == "" || scheduleID == "" {
		http.Error(w, "Missing server or schedule ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSchedulesManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	existing, err := h.Store.GetSchedule(scheduleID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil || existing.ServerID != serverID {
		http.Error(w, "Schedule not found", http.StatusNotFound)
		return
	}

	if err := h.Store.DeleteSchedule(scheduleID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "schedule.delete", "schedule", scheduleID, serverID, map[string]any{
		"name": existing.Name,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
}

func (h *SchedulesHandler) HandleRunSchedule(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	scheduleID := r.PathValue("scheduleId")
	if serverID == "" || scheduleID == "" {
		http.Error(w, "Missing server or schedule ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSchedulesManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	existing, err := h.Store.GetSchedule(scheduleID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil || existing.ServerID != serverID {
		http.Error(w, "Schedule not found", http.StatusNotFound)
		return
	}

	if h.Scheduler == nil {
		http.Error(w, "Scheduler unavailable", http.StatusServiceUnavailable)
		return
	}

	run, err := h.Scheduler.TriggerManual(scheduleID)
	if err != nil {
		if strings.Contains(err.Error(), "already running") {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "schedule.run", "schedule", scheduleID, serverID, map[string]any{
		"run_id": run.ID,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"run": run})
}

func (h *SchedulesHandler) HandleListScheduleRuns(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	scheduleID := r.PathValue("scheduleId")
	if serverID == "" || scheduleID == "" {
		http.Error(w, "Missing server or schedule ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSchedulesManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	existing, err := h.Store.GetSchedule(scheduleID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil || existing.ServerID != serverID {
		http.Error(w, "Schedule not found", http.StatusNotFound)
		return
	}

	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}

	runs, err := h.Store.ListScheduleRuns(scheduleID, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if runs == nil {
		runs = []domain.ScheduleRun{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"runs": runs})
}
