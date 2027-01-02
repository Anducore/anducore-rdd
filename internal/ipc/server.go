package ipc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/rclone/rclone/fs"

	"sync"
	"sync/atomic"

	"github.com/anducore/anducore-rdd/internal/config"
	"github.com/anducore/anducore-rdd/internal/mount"
	"github.com/anducore/anducore-rdd/internal/providers"
	"github.com/anducore/anducore-rdd/internal/updater"
	"github.com/anducore/anducore-rdd/internal/vault"
	"github.com/anducore/anducore-rdd/internal/version"
)

// Version is reported via /v1/status; overridden at link time.
var Version = version.Version

// Server is the daemon-side IPC endpoint.
type Server struct {
	mgr        *mount.Manager
	store      *providers.Store
	srv        *http.Server
	ln         net.Listener
	token      string
	system     bool   // machine-wide mode ("local disk"): daemon.json in SystemDir
	mountsFile string // persisted mounts remounted on start

	updMu      sync.Mutex
	upd        *updater.Info // last update check result (nil: never checked)
	updFile    string        // cached check state (update.json)
	updDir     string        // staging area for downloads
	updPending atomic.Bool   // an apply is in flight; daemon exits soon
	updExit    func()        // test seam for the post-apply exit
}

// NewServer builds the API server over the given mount manager and
// connection store.
func NewServer(mgr *mount.Manager, store *providers.Store) *Server {
	s := &Server{mgr: mgr, store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", s.hStatus)
	mux.HandleFunc("GET /v1/mounts", s.hListMounts)
	mux.HandleFunc("POST /v1/mounts", s.hMount)
	mux.HandleFunc("DELETE /v1/mounts/{id}", s.hUnmount)
	mux.HandleFunc("GET /v1/connections", s.hListConns)
	mux.HandleFunc("PUT /v1/connections/{name}", s.hPutConn)
	mux.HandleFunc("DELETE /v1/connections/{name}", s.hDelConn)
	mux.HandleFunc("GET /v1/backends", s.hBackends)
	mux.HandleFunc("GET /v1/update", s.hUpdateStatus)
	mux.HandleFunc("POST /v1/update", s.hUpdateApply)
	s.srv = &http.Server{Handler: s.auth(mux), ReadHeaderTimeout: 10 * time.Second}
	return s
}

// Listen binds 127.0.0.1 on a random port and writes daemon.json.
func (s *Server) Listen() error {
	tok := make([]byte, 24)
	if _, err := rand.Read(tok); err != nil {
		return err
	}
	s.token = hex.EncodeToString(tok)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.ln = ln

	info := DaemonInfo{
		Addr:    ln.Addr().String(),
		Token:   s.token,
		PID:     os.Getpid(),
		Version: Version,
	}
	path, err := s.daemonInfoPath()
	if err != nil {
		ln.Close()
		return err
	}
	data, _ := json.Marshal(info)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		ln.Close()
		return fmt.Errorf("write daemon info: %w", err)
	}
	return nil
}

// Addr returns the bound address after Listen.
func (s *Server) Addr() string {
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Handler returns the authenticated HTTP handler (tests).
func (s *Server) Handler() http.Handler { return s.srv.Handler }

// SetToken overrides the auth token (tests).
func (s *Server) SetToken(t string) { s.token = t }

// SetSystemMode makes the daemon write daemon.json to the machine-wide
// dir (ProgramData) instead of the per-user dir — for the system service.
func (s *Server) SetSystemMode(v bool) { s.system = v }

// SetMountsFile enables mount persistence: requests with persist=true are
// appended here and remounted on the next daemon start.
func (s *Server) SetMountsFile(path string) { s.mountsFile = path }

// SetUpdateCheck enables release checking: cached state at file,
// download staging under dir, and a periodic check in Serve.
func (s *Server) SetUpdateCheck(file, dir string) {
	s.updFile = file
	s.updDir = dir
	s.updExit = func() { os.Exit(0) }
	if data, err := os.ReadFile(file); err == nil {
		var info updater.Info
		if json.Unmarshal(data, &info) == nil {
			s.upd = &info
		}
	}
}

// updateInfo returns the last known check state (may be nil).
func (s *Server) updateInfo() *updater.Info {
	s.updMu.Lock()
	defer s.updMu.Unlock()
	return s.upd
}

// checkUpdate queries GitHub once and caches the result.
func (s *Server) checkUpdate(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	info, err := updater.Fetch(ctx, Version)
	if err != nil {
		info = &updater.Info{CheckedAt: time.Now(), Err: err.Error()}
	}
	s.updMu.Lock()
	s.upd = info
	s.updMu.Unlock()
	if s.updFile != "" {
		data, _ := json.Marshal(info)
		os.WriteFile(s.updFile, data, 0o600)
	}
}

// updateLoop checks at start then every updater.CheckInterval.
func (s *Server) updateLoop(ctx context.Context) {
	if s.updFile == "" {
		return
	}
	s.checkUpdate(ctx)
	t := time.NewTicker(updater.CheckInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.checkUpdate(ctx)
		}
	}
}

// daemonInfoPath picks the per-user or machine-wide discovery file.
func (s *Server) daemonInfoPath() (string, error) {
	if s.system {
		return config.SystemFile("daemon.json")
	}
	return daemonInfoPath()
}

// Serve runs until ctx is cancelled, then unmounts everything and
// removes daemon.json.
func (s *Server) Serve(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		s.srv.Shutdown(shCtx)
	}()
	go s.remountSaved()
	go s.updateLoop(ctx)
	err := s.srv.Serve(s.ln)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	if p, perr := s.daemonInfoPath(); perr == nil {
		os.Remove(p)
	}
	for _, m := range s.mgr.List() {
		if uerr := s.mgr.Unmount(m.ID); uerr != nil {
			log.Printf("unmount %s on shutdown: %v", m.ID, uerr)
		}
	}
	return err
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+s.token {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func daemonInfoPath() (string, error) { return config.File("daemon.json") }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, ErrorResponse{Error: msg})
}

func (s *Server) hStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, StatusResponse{
		Version: Version,
		PID:     os.Getpid(),
		Mounts:  s.mgr.List(),
		Update:  s.updateInfo(),
	})
}

// hUpdateStatus forces a fresh check and returns the result.
func (s *Server) hUpdateStatus(w http.ResponseWriter, r *http.Request) {
	s.checkUpdate(r.Context())
	writeJSON(w, http.StatusOK, s.updateInfo())
}

// hUpdateApply stages the new release and exits so the helper can
// swap binaries and restart the daemon.
func (s *Server) hUpdateApply(w http.ResponseWriter, r *http.Request) {
	info := s.updateInfo()
	if info == nil || !info.Available {
		s.checkUpdate(r.Context())
		info = s.updateInfo()
	}
	if info == nil || !info.Available {
		writeError(w, http.StatusConflict, "no update available")
		return
	}
	if s.updDir == "" {
		writeError(w, http.StatusNotImplemented, "updates not configured on this daemon")
		return
	}
	if s.updPending.CompareAndSwap(false, true) {
		args := []string{"serve"}
		if s.system {
			args = append(args, "--system")
		}
		if err := updater.Apply(r.Context(), info, s.updDir, args); err != nil {
			s.updPending.Store(false)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{
			"status":  "updating",
			"version": info.Latest,
		})
		exit := s.updExit
		go func() {
			time.Sleep(500 * time.Millisecond)
			exit()
		}()
		return
	}
	writeError(w, http.StatusConflict, "update already in progress")
}

func (s *Server) hListMounts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.mgr.List())
}

func (s *Server) hMount(w http.ResponseWriter, r *http.Request) {
	var req MountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if err := req.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := s.doMount(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Persist {
		s.saveMount(req)
	}
	writeJSON(w, http.StatusCreated, MountResponse{Mount: info})
}

func (s *Server) hUnmount(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.mgr.Unmount(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.dropMount(id)
	w.WriteHeader(http.StatusNoContent)
}

// validate checks a MountRequest for required fields (HTTP 400-level).
func (req *MountRequest) validate() error {
	if req.MountPoint == "" {
		return errors.New("mountpoint required")
	}
	if req.Remote == "" && req.Connection == "" {
		return errors.New("remote or connection required")
	}
	return nil
}

// doMount resolves the request into a mount.Spec and mounts it.
// Call validate() first for client-facing error codes.
func (s *Server) doMount(ctx context.Context, req MountRequest) (mount.Info, error) {
	spec := mount.Spec{
		ID:          req.ID,
		MountPoint:  req.MountPoint,
		VolumeName:  req.VolumeName,
		ReadOnly:    req.ReadOnly,
		NetworkMode: req.NetworkMode,
		CacheMode:   req.CacheMode,
	}
	if req.Remote != "" {
		spec.Remote = req.Remote
	} else {
		remote, err := s.remoteFor(req.Connection)
		if err != nil {
			return mount.Info{}, err
		}
		spec.Remote = remote
	}
	if spec.ID == "" {
		spec.ID = spec.MountPoint
	}
	return s.mgr.Mount(ctx, spec)
}

// remountSaved re-applies persisted mounts at daemon start. Failures are
// logged but kept in the file so the next start retries.
func (s *Server) remountSaved() {
	if s.mountsFile == "" {
		return
	}
	data, err := os.ReadFile(s.mountsFile)
	if err != nil {
		return
	}
	var reqs []MountRequest
	if err := json.Unmarshal(data, &reqs); err != nil {
		log.Printf("corrupt mounts file %s: %v", s.mountsFile, err)
		return
	}
	for _, req := range reqs {
		if err := req.validate(); err != nil {
			log.Printf("remount %q skipped: %v", req.ID, err)
			continue
		}
		if _, err := s.doMount(context.Background(), req); err != nil {
			log.Printf("remount %q at %q failed: %v", req.ID, req.MountPoint, err)
		}
	}
}

// saveMount appends/replaces a persisted mount request. Raw remote
// specs are sealed so embedded credentials never sit plaintext on disk
// (conn mounts only store the connection name — secrets stay in vault).
func (s *Server) saveMount(req MountRequest) {
	if s.mountsFile == "" {
		return
	}
	reqs := s.readMounts()
	id := req.ID
	if id == "" {
		id = req.MountPoint
	}
	req.ID = id
	if req.Remote != "" {
		req.Remote = providers.SealRemote(providers.NormalizeRemote(req.Remote))
	}
	out := reqs[:0]
	for _, r := range reqs {
		if r.ID != id {
			out = append(out, r)
		}
	}
	out = append(out, req)
	s.writeMounts(out)
}

// dropMount removes a persisted mount request by id.
func (s *Server) dropMount(id string) {
	if s.mountsFile == "" {
		return
	}
	reqs := s.readMounts()
	out := reqs[:0]
	for _, r := range reqs {
		if r.ID != id {
			out = append(out, r)
		}
	}
	if len(out) != len(reqs) {
		s.writeMounts(out)
	}
}

func (s *Server) readMounts() []MountRequest {
	var reqs []MountRequest
	if s.mountsFile == "" {
		return reqs
	}
	if data, err := os.ReadFile(s.mountsFile); err == nil {
		json.Unmarshal(data, &reqs)
	}
	return reqs
}

func (s *Server) writeMounts(reqs []MountRequest) {
	data, err := json.MarshalIndent(reqs, "", "  ")
	if err != nil {
		return
	}
	tmp := s.mountsFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		log.Printf("write mounts file: %v", err)
		return
	}
	os.Rename(tmp, s.mountsFile)
}

// remoteFor resolves a saved connection into a raw rclone remote spec,
// pulling secrets from the vault.
func (s *Server) remoteFor(name string) (string, error) {
	p, err := s.store.Get(name)
	if err != nil {
		return "", err
	}
	secrets := map[string]string{}
	for k := range p.Secrets {
		v, err := vault.Get(secretKey(name, k))
		if err != nil {
			return "", fmt.Errorf("connection %q: secret %q unavailable: %w", name, k, err)
		}
		secrets[k] = v
	}
	return p.Remote(secrets), nil
}

func (s *Server) hListConns(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]ConnectionResponse, 0, len(list))
	for _, p := range list {
		out = append(out, ConnectionResponse{
			Name: p.Name, Type: p.Type, Root: p.Root,
			Options: p.Options, Secrets: p.Secrets,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) hPutConn(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req ConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if req.Type == "" {
		writeError(w, http.StatusBadRequest, "type required")
		return
	}
	p := &providers.Profile{
		Name:    name,
		Type:    req.Type,
		Root:    req.Root,
		Options: req.Options,
		Secrets: map[string]bool{},
	}
	for k, v := range req.Secrets {
		if err := vault.Set(secretKey(name, k), v); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		p.Secrets[k] = true
	}
	if len(p.Secrets) == 0 {
		p.Secrets = nil
	}
	if err := s.store.Put(p); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ConnectionResponse{
		Name: p.Name, Type: p.Type, Root: p.Root,
		Options: p.Options, Secrets: p.Secrets,
	})
}

func (s *Server) hDelConn(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, err := s.store.Get(name)
	if err == nil {
		for k := range p.Secrets {
			vault.Delete(secretKey(name, k))
		}
	}
	if err := s.store.Delete(name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hBackends exposes registered rclone backends so clients (GUI) can
// build dynamic connection forms.
func (s *Server) hBackends(w http.ResponseWriter, r *http.Request) {
	out := make([]BackendInfo, 0, len(fs.Registry))
	for _, ri := range fs.Registry {
		if ri.Hide {
			continue
		}
		bi := BackendInfo{Name: ri.Name, Description: ri.Description}
		for _, o := range ri.Options {
			if o.Hide == fs.OptionHideConfigurator || o.Hide == fs.OptionHideBoth {
				continue
			}
			bo := BackendOption{
				Name:       o.Name,
				Help:       o.Help,
				Default:    o.Default,
				Required:   o.Required,
				IsPassword: o.IsPassword,
				Advanced:   o.Advanced,
				Sensitive:  o.Sensitive,
			}
			for _, ex := range o.Examples {
				bo.Examples = append(bo.Examples, ex.Value)
			}
			bi.Options = append(bi.Options, bo)
		}
		out = append(out, bi)
	}
	writeJSON(w, http.StatusOK, out)
}

// secretKey namespaces vault entries per connection.
func secretKey(conn, field string) string { return "conn." + conn + "." + field }
