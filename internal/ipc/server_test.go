package ipc

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/anducore/anducore-rdd/internal/mount"
	"github.com/anducore/anducore-rdd/internal/providers"
)

func testServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	store := providers.NewStoreAt(filepath.Join(t.TempDir(), "connections.json"))
	s := NewServer(mount.NewManager(), store)
	s.SetToken("testtoken")
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, "testtoken"
}

func authed(t *testing.T, method, url, token string, body any) *http.Response {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		rdr = bytes.NewReader(data)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestAuthRequired(t *testing.T) {
	ts, _ := testServer(t)
	resp, err := http.Get(ts.URL + "/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
}

func TestStatus(t *testing.T) {
	ts, tok := testServer(t)
	resp := authed(t, "GET", ts.URL+"/v1/status", tok, nil)
	defer resp.Body.Close()
	var st StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.Version != Version || st.PID <= 0 {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestMountValidation(t *testing.T) {
	ts, tok := testServer(t)
	// missing mountpoint
	resp := authed(t, "POST", ts.URL+"/v1/mounts", tok, MountRequest{Remote: "x"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
	// missing remote/connection
	resp = authed(t, "POST", ts.URL+"/v1/mounts", tok, MountRequest{MountPoint: "T:"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestConnectionCRUDWithoutSecrets(t *testing.T) {
	ts, tok := testServer(t)

	resp := authed(t, "PUT", ts.URL+"/v1/connections/nas", tok,
		ConnectionRequest{Type: "smb", Options: map[string]string{"host": "h"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: expected 200, got %d", resp.StatusCode)
	}

	resp = authed(t, "GET", ts.URL+"/v1/connections", tok, nil)
	defer resp.Body.Close()
	var list []ConnectionResponse
	json.NewDecoder(resp.Body).Decode(&list)
	if len(list) != 1 || list[0].Name != "nas" || list[0].Type != "smb" {
		t.Fatalf("unexpected list: %+v", list)
	}

	resp = authed(t, "DELETE", ts.URL+"/v1/connections/nas", tok, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE: expected 204, got %d", resp.StatusCode)
	}
}
