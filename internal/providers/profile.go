package providers

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/obscure"

	"github.com/anducore/anducore-rdd/internal/config"
)

// Profile is a named remote storage connection.
// Secrets are never stored here — only the names of vault keys.
type Profile struct {
	Name    string            `json:"name"`
	Type    string            `json:"type"`           // rclone backend: sftp, smb, drive, onedrive, ...
	Root    string            `json:"root,omitempty"` // path inside the remote
	Options map[string]string `json:"options,omitempty"`
	Secrets map[string]bool   `json:"secrets,omitempty"` // secret option names held in the vault
}

// Remote builds the rclone remote spec for this profile.
// secrets supplies the decrypted secret values (from the vault);
// fields the backend marks as passwords are obscured automatically.
func (p *Profile) Remote(secrets map[string]string) string {
	var b strings.Builder
	b.WriteByte(':')
	b.WriteString(p.Type)
	for _, k := range sortedKeys(p.Options) {
		b.WriteByte(',')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(escapeValue(p.Options[k]))
	}
	pwFields := passwordFields(p.Type)
	for _, k := range sortedKeys(secrets) {
		v := secrets[k]
		if pwFields[k] {
			v = obscure.MustObscure(v)
		}
		b.WriteByte(',')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(escapeValue(v))
	}
	b.WriteByte(':')
	b.WriteString(p.Root)
	return b.String()
}

// passwordFields returns the backend option names marked IsPassword.
func passwordFields(backendType string) map[string]bool {
	out := map[string]bool{}
	ri, err := fs.Find(backendType)
	if err != nil {
		return out
	}
	for i := range ri.Options {
		if ri.Options[i].IsPassword {
			out[ri.Options[i].Name] = true
		}
	}
	return out
}

// escapeValue quotes a value per rclone connection-string syntax:
// values containing , ' or = are wrapped in single quotes, ' escaped as ”.
func escapeValue(v string) string {
	if !strings.ContainsAny(v, ":,/='\"") && strings.TrimSpace(v) == v {
		return v
	}
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Store persists profiles in a JSON file under the config dir.
type Store struct {
	path string
	mu   sync.Mutex
}

// NewStore loads (or prepares) the profile store.
func NewStore() (*Store, error) {
	path, err := config.File("connections.json")
	if err != nil {
		return nil, err
	}
	return NewStoreAt(path), nil
}

// NewStoreAt creates a store at an explicit path (tests, custom configs).
func NewStoreAt(path string) *Store {
	return &Store{path: path}
}

func (s *Store) read() (map[string]*Profile, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]*Profile{}, nil
	}
	if err != nil {
		return nil, err
	}
	var list []*Profile
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("connections file corrupted: %w", err)
	}
	out := make(map[string]*Profile, len(list))
	for _, p := range list {
		out[p.Name] = p
	}
	return out, nil
}

func (s *Store) write(all map[string]*Profile) error {
	list := make([]*Profile, 0, len(all))
	for _, p := range all {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// List returns all profiles sorted by name.
func (s *Store) List() ([]Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return nil, err
	}
	out := make([]Profile, 0, len(all))
	for _, p := range all {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get returns one profile by name.
func (s *Store) Get(name string) (*Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return nil, err
	}
	p, ok := all[name]
	if !ok {
		return nil, fmt.Errorf("connection %q not found", name)
	}
	return p, nil
}

// Put creates or replaces a profile.
func (s *Store) Put(p *Profile) error {
	if p.Name == "" || p.Type == "" {
		return errors.New("connection requires name and type")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return err
	}
	all[p.Name] = p
	return s.write(all)
}

// Delete removes a profile. Missing names are not an error.
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return err
	}
	delete(all, name)
	return s.write(all)
}
