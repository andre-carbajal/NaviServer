package sdk

import (
	"fmt"
	"net/url"
	"strconv"
)

func buildAuditQuery(filter AuditLogFilter) string {
	q := url.Values{}
	if filter.Limit > 0 {
		q.Set("limit", strconv.Itoa(filter.Limit))
	}
	if filter.Offset > 0 {
		q.Set("offset", strconv.Itoa(filter.Offset))
	}
	if filter.Action != "" {
		q.Set("action", filter.Action)
	}
	if filter.Actor != "" {
		q.Set("actor", filter.Actor)
	}
	if filter.ServerID != "" {
		q.Set("server_id", filter.ServerID)
	}
	if encoded := q.Encode(); encoded != "" {
		return "?" + encoded
	}
	return ""
}

func (c *Client) ListAuditLogs(filter AuditLogFilter) (*AuditLogListResponse, error) {
	var resp AuditLogListResponse
	err := c.get("/audit-logs"+buildAuditQuery(filter), &resp)
	return &resp, err
}

func (c *Client) ListServerAuditLogs(serverID string, filter AuditLogFilter) (*AuditLogListResponse, error) {
	filter.ServerID = ""
	var resp AuditLogListResponse
	err := c.get(fmt.Sprintf("/servers/%s/audit-logs%s", url.PathEscape(serverID), buildAuditQuery(filter)), &resp)
	return &resp, err
}

func (c *Client) ListSchedules(serverID string) ([]Schedule, error) {
	var resp struct {
		Schedules []Schedule `json:"schedules"`
	}
	if err := c.get(fmt.Sprintf("/servers/%s/schedules", url.PathEscape(serverID)), &resp); err != nil {
		return nil, err
	}
	if resp.Schedules == nil {
		return []Schedule{}, nil
	}
	return resp.Schedules, nil
}

func (c *Client) CreateSchedule(serverID string, req CreateScheduleRequest) (*Schedule, error) {
	var resp struct {
		Schedule Schedule `json:"schedule"`
	}
	if err := c.post(fmt.Sprintf("/servers/%s/schedules", url.PathEscape(serverID)), req, &resp); err != nil {
		return nil, err
	}
	return &resp.Schedule, nil
}

func (c *Client) DeleteSchedule(serverID, scheduleID string) error {
	return c.delete(fmt.Sprintf("/servers/%s/schedules/%s", url.PathEscape(serverID), url.PathEscape(scheduleID)))
}

func (c *Client) RunSchedule(serverID, scheduleID string) (*ScheduleRun, error) {
	var resp struct {
		Run ScheduleRun `json:"run"`
	}
	if err := c.post(fmt.Sprintf("/servers/%s/schedules/%s/run", url.PathEscape(serverID), url.PathEscape(scheduleID)), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Run, nil
}

func (c *Client) ListWebhooks(serverID string) ([]Webhook, error) {
	path := "/webhooks"
	if serverID != "" {
		path = fmt.Sprintf("/servers/%s/webhooks", url.PathEscape(serverID))
	}
	var resp struct {
		Webhooks []Webhook `json:"webhooks"`
	}
	if err := c.get(path, &resp); err != nil {
		return nil, err
	}
	if resp.Webhooks == nil {
		return []Webhook{}, nil
	}
	return resp.Webhooks, nil
}

func (c *Client) CreateWebhook(serverID string, req CreateWebhookRequest) (*Webhook, error) {
	path := "/webhooks"
	if serverID != "" {
		path = fmt.Sprintf("/servers/%s/webhooks", url.PathEscape(serverID))
	}
	var resp struct {
		Webhook Webhook `json:"webhook"`
	}
	if err := c.post(path, req, &resp); err != nil {
		return nil, err
	}
	return &resp.Webhook, nil
}

func (c *Client) DeleteWebhook(serverID, webhookID string) error {
	path := fmt.Sprintf("/webhooks/%s", url.PathEscape(webhookID))
	if serverID != "" {
		path = fmt.Sprintf("/servers/%s/webhooks/%s", url.PathEscape(serverID), url.PathEscape(webhookID))
	}
	return c.delete(path)
}

func (c *Client) TestWebhook(serverID, webhookID string) (*WebhookDelivery, error) {
	path := fmt.Sprintf("/webhooks/%s/test", url.PathEscape(webhookID))
	if serverID != "" {
		path = fmt.Sprintf("/servers/%s/webhooks/%s/test", url.PathEscape(serverID), url.PathEscape(webhookID))
	}
	var resp struct {
		Delivery WebhookDelivery `json:"delivery"`
	}
	if err := c.post(path, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Delivery, nil
}

func (c *Client) ListTunnels() ([]TunnelView, error) {
	var resp struct {
		Tunnels []TunnelView `json:"tunnels"`
	}
	if err := c.get("/tunnels", &resp); err != nil {
		return nil, err
	}
	if resp.Tunnels == nil {
		return []TunnelView{}, nil
	}
	return resp.Tunnels, nil
}

func (c *Client) StartTunnel(tunnelID string) (*TunnelView, error) {
	var resp struct {
		Tunnel TunnelView `json:"tunnel"`
	}
	if err := c.post(fmt.Sprintf("/tunnels/%s/start", url.PathEscape(tunnelID)), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Tunnel, nil
}

func (c *Client) StopTunnel(tunnelID string) (*TunnelView, error) {
	var resp struct {
		Tunnel TunnelView `json:"tunnel"`
	}
	if err := c.post(fmt.Sprintf("/tunnels/%s/stop", url.PathEscape(tunnelID)), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Tunnel, nil
}

func (c *Client) GetSFTPSettings() (*SFTPStatus, error) {
	var status SFTPStatus
	if err := c.get("/settings/sftp", &status); err != nil {
		return nil, err
	}
	return &status, nil
}

func (c *Client) ImportEgg(content, format string) (*EggImportResult, error) {
	payload := map[string]string{
		"content": content,
	}
	if format != "" {
		payload["format"] = format
	}
	var result EggImportResult
	if err := c.post("/recipes/import-egg", payload, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
