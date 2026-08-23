package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// client is a thin wrapper around Syncthing's REST config API
// (https://docs.syncthing.net/dev/rest.html), scoped to the two
// sub-resources this provider manages: folders and devices. Auth is a
// single static X-API-Key header - no session/OAuth handling needed.
type client struct {
	endpoint   string
	apiKey     string
	httpClient *http.Client
}

func newClient(endpoint, apiKey string) *client {
	return &client{
		endpoint:   endpoint,
		apiKey:     apiKey,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *client) do(method, path string, body any, out any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, c.endpoint+path, reqBody)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("X-API-Key", c.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s returned %d: %s", method, path, resp.StatusCode, string(respBody))
	}

	if out != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("decode response from %s %s: %w", method, path, err)
		}
	}
	return nil
}

// --- Folders ---

type folderDevice struct {
	DeviceID string `json:"deviceID"`
}

type folder struct {
	ID               string         `json:"id"`
	Label            string         `json:"label"`
	Path             string         `json:"path"`
	Type             string         `json:"type"`
	Devices          []folderDevice `json:"devices"`
	FSWatcherEnabled bool           `json:"fsWatcherEnabled"`
	RescanIntervalS  int64          `json:"rescanIntervalS"`
	IgnoreDelete     bool           `json:"ignoreDelete"`
	IgnorePerms      bool           `json:"ignorePerms"`
}

func (c *client) getFolder(id string) (*folder, error) {
	var f folder
	if err := c.do(http.MethodGet, "/rest/config/folders/"+id, nil, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func (c *client) createFolder(f *folder) error {
	// Syncthing's folder collection endpoint appends a new folder; existing
	// IDs are rejected. Since every folder this provider manages has an
	// explicit, caller-chosen id, POST to the collection is equivalent to
	// "create with this id".
	return c.do(http.MethodPost, "/rest/config/folders", f, nil)
}

func (c *client) updateFolder(f *folder) error {
	return c.do(http.MethodPut, "/rest/config/folders/"+f.ID, f, nil)
}

func (c *client) deleteFolder(id string) error {
	return c.do(http.MethodDelete, "/rest/config/folders/"+id, nil, nil)
}

// --- Devices ---

type device struct {
	DeviceID    string   `json:"deviceID"`
	Name        string   `json:"name"`
	Addresses   []string `json:"addresses"`
	Introducer  bool     `json:"introducer"`
	Compression string   `json:"compression"`
	Paused      bool     `json:"paused"`
}

func (c *client) getDevice(id string) (*device, error) {
	var d device
	if err := c.do(http.MethodGet, "/rest/config/devices/"+id, nil, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *client) createDevice(d *device) error {
	return c.do(http.MethodPost, "/rest/config/devices", d, nil)
}

func (c *client) updateDevice(d *device) error {
	return c.do(http.MethodPut, "/rest/config/devices/"+d.DeviceID, d, nil)
}

func (c *client) deleteDevice(id string) error {
	return c.do(http.MethodDelete, "/rest/config/devices/"+id, nil, nil)
}
