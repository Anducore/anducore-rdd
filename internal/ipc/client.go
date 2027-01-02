package ipc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/anducore/anducore-rdd/internal/mount"
	"github.com/anducore/anducore-rdd/internal/updater"
)

// Client talks to a running daemon.
type Client struct {
	base  string
	token string
	hc    *http.Client
}

// ErrDaemonNotRunning is returned when daemon.json is absent.
var ErrDaemonNotRunning = fmt.Errorf("rdd-daemon not running (start it with: rdd-daemon serve)")

// Dial reads daemon.json and returns a client for the running daemon.
func Dial() (*Client, error) {
	path, err := daemonInfoPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrDaemonNotRunning
		}
		return nil, err
	}
	var info DaemonInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, fmt.Errorf("corrupt daemon info: %w", err)
	}
	return &Client{
		base:  "http://" + info.Addr,
		token: info.Token,
		hc:    &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// DialOrSpawn dials a running daemon, spawning `rdd-daemon serve`
// (detached, per-user dev mode) if none is found. A stale daemon.json
// from a dead daemon is removed and respawned.
func DialOrSpawn() (*Client, error) {
	if c, err := Dial(); err == nil {
		if _, err := c.Status(); err == nil {
			return c, nil
		}
		// stale daemon.json — dead daemon; drop and respawn
		if p, err := daemonInfoPath(); err == nil {
			os.Remove(p)
		}
	}
	if err := spawnDaemon(); err != nil {
		return nil, err
	}
	if err := waitForDaemon(8 * time.Second); err != nil {
		return nil, err
	}
	return Dial()
}

func (c *Client) do(method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("daemon unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e ErrorResponse
		json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return fmt.Errorf("daemon: %s", e.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// Status queries daemon health and mounts.
func (c *Client) Status() (*StatusResponse, error) {
	var out StatusResponse
	if err := c.do("GET", "/v1/status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Mounts lists active mounts.
func (c *Client) Mounts() ([]mount.Info, error) {
	var out []mount.Info
	if err := c.do("GET", "/v1/mounts", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Mount asks the daemon to mount.
func (c *Client) Mount(req MountRequest) (*mount.Info, error) {
	var out MountResponse
	if err := c.do("POST", "/v1/mounts", req, &out); err != nil {
		return nil, err
	}
	return &out.Mount, nil
}

// Unmount tears down a mount by id.
func (c *Client) Unmount(id string) error {
	return c.do("DELETE", "/v1/mounts/"+id, nil, nil)
}

// Connections lists saved profiles (secrets redacted).
func (c *Client) Connections() ([]ConnectionResponse, error) {
	var out []ConnectionResponse
	if err := c.do("GET", "/v1/connections", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveConnection creates/updates a profile; secrets go to the OS vault.
func (c *Client) SaveConnection(name string, req ConnectionRequest) (*ConnectionResponse, error) {
	var out ConnectionResponse
	if err := c.do("PUT", "/v1/connections/"+name, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteConnection removes a profile and its vault secrets.
func (c *Client) DeleteConnection(name string) error {
	return c.do("DELETE", "/v1/connections/"+name, nil, nil)
}

// UpdateStatus forces a fresh release check and returns the result.
func (c *Client) UpdateStatus() (*updater.Info, error) {
	var out updater.Info
	if err := c.do("GET", "/v1/update", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ApplyUpdate asks the daemon to stage the update and restart itself.
// The daemon exits right after a successful response.
func (c *Client) ApplyUpdate() error {
	return c.do("POST", "/v1/update", nil, nil)
}

// Backends lists registered rclone backends with their option metadata.
func (c *Client) Backends() ([]BackendInfo, error) {
	var out []BackendInfo
	if err := c.do("GET", "/v1/backends", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
