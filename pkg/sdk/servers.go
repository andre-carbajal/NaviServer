package sdk

import (
	"fmt"
	"net/url"
)

func (c *Client) ListServers() ([]Server, error) {
	var servers []Server
	err := c.get("/servers", &servers)
	return servers, err
}

func (c *Client) GetServer(id string) (*Server, error) {
	var server Server
	err := c.get("/servers/"+id, &server)
	return &server, err
}

func (c *Client) CreatePluginServer(req map[string]any) (*OperationAccepted, error) {
	var operation OperationAccepted
	err := c.post("/plugin-servers", req, &operation)
	return &operation, err
}

func (c *Client) GetRecipeTerms(ref RecipeRef) ([]ConsentRequirement, error) {
	path := fmt.Sprintf("/recipes/%s/%s/terms?digest=%s", url.PathEscape(ref.ID), url.PathEscape(ref.Version), url.QueryEscape(ref.Digest))
	var terms []ConsentRequirement
	err := c.get(path, &terms)
	return terms, err
}

func (c *Client) CreateRecipeServer(request RecipeProvisionRequest) (*OperationAccepted, error) {
	var operation OperationAccepted
	err := c.post("/plugin-servers", request, &operation)
	return &operation, err
}

func (c *Client) GetPluginJob(id string) (*PluginJob, error) {
	var job PluginJob
	err := c.get(fmt.Sprintf("/plugin-jobs/%s", url.PathEscape(id)), &job)
	return &job, err
}

func (c *Client) CancelPluginJob(id string) error {
	return c.deleteAccepted(fmt.Sprintf("/plugin-jobs/%s", url.PathEscape(id)))
}

func (c *Client) StartServer(id string) error {
	return c.post(fmt.Sprintf("/servers/%s/start", id), nil, nil)
}

func (c *Client) AcceptConsent(id string) error {
	return c.post(fmt.Sprintf("/servers/%s/consent", id), map[string]bool{"accepted": true}, nil)
}

func (c *Client) StopServer(id string) error {
	return c.post(fmt.Sprintf("/servers/%s/stop", id), nil, nil)
}

func (c *Client) DeleteServer(id string) error {
	return c.delete(fmt.Sprintf("/servers/%s", id))
}

func (c *Client) GetServerStats() (map[string]ServerStats, error) {
	var stats map[string]ServerStats
	err := c.get("/servers-stats", &stats)
	return stats, err
}

func (c *Client) CheckUpdates() (*UpdateInfo, error) {
	var info UpdateInfo
	err := c.get("/updates", &info)
	return &info, err
}

func (c *Client) GetPortRange() (*PortRange, error) {
	var pr PortRange
	err := c.get("/settings/port-range", &pr)
	return &pr, err
}

func (c *Client) SetPortRange(start, end int) error {
	payload := map[string]int{
		"start": start,
		"end":   end,
	}
	return c.put("/settings/port-range", payload)
}
