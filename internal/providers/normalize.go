package providers

import (
	"regexp"
	"sort"
	"strings"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/obscure"
	"github.com/rclone/rclone/fs/fspath"
)

// NormalizeRemote fixes up a raw remote spec before fs.NewFs:
// plaintext values in backend password fields are obscured, which is
// what rclone's connection-string format expects. Already-obscured
// values and named remotes ("name:path") pass through untouched.
//
// Lets users write `:sftp,host=h,user=u,pass=secret:` instead of
// pre-obscuring the password manually.
func NormalizeRemote(remote string) string {
	parsed, err := fspath.Parse(remote)
	if err != nil || parsed.Config == nil {
		return remote
	}
	backend := parsed.Name
	if !strings.HasPrefix(backend, ":") {
		return remote // named remote — config lives in the config file
	}
	backend = backend[1:]
	ri, err := fs.Find(backend)
	if err != nil {
		return remote
	}

	changed := false
	for i := range ri.Options {
		o := &ri.Options[i]
		if !o.IsPassword {
			continue
		}
		v, ok := parsed.Config.Get(o.Name)
		if !ok || v == "" {
			continue
		}
		if _, err := obscure.Reveal(v); err == nil {
			continue // already obscured
		}
		parsed.Config.Set(o.Name, obscure.MustObscure(v))
		changed = true
	}

	// SFTP without any host-key validation is MITM-prone; default to
	// pin_host_key (trust-on-first-use) when the user gave no validation.
	if backend == "sftp" {
		_, kh := parsed.Config.Get("known_hosts_file")
		_, hk := parsed.Config.Get("host_keys")
		_, ph := parsed.Config.Get("pin_host_key")
		if !kh && !hk && !ph {
			parsed.Config.Set("pin_host_key", "true")
			changed = true
		}
	}
	if !changed {
		return remote
	}
	return serialize(parsed, backend)
}

// SealRemote returns remote safe for at-rest storage: IsPassword fields
// obscured (as backends expect) and Sensitive (non-password) fields also
// obscured so secrets like S3 keys never sit plaintext on disk.
// Use UnsealRemote before handing the remote to fs.NewFs.
// Same security model as rclone.conf.
func SealRemote(remote string) string {
	return sealWalk(remote, func(v string) string {
		if _, err := obscure.Reveal(v); err == nil {
			return v // already sealed — keep idempotent
		}
		return obscure.MustObscure(v)
	})
}

// UnsealRemote reverses SealRemote for fields the backend needs in
// plaintext (Sensitive but not IsPassword). IsPassword fields stay
// obscured — rclone reveals them internally.
func UnsealRemote(remote string) string {
	return sealWalk(remote, func(v string) string {
		if r, err := obscure.Reveal(v); err == nil {
			return r
		}
		return v
	})
}

// credRe matches Sensitive option names that hold actual secrets —
// rclone also marks host/user/domain as Sensitive, which are safe to show.
var credRe = regexp.MustCompile(`(?i)(pass|secret|key|token|credential|private)`)

// credField reports whether the option holds a credential worth
// masking in displays (Sensitive name match or real password field).
func credField(o *fs.Option) bool {
	return o.IsPassword || (o.Sensitive && credRe.MatchString(o.Name))
}

func sealWalk(remote string, transform func(string) string) string {
	parsed, err := fspath.Parse(remote)
	if err != nil || parsed.Config == nil {
		return remote
	}
	backend := parsed.Name
	if !strings.HasPrefix(backend, ":") {
		return remote
	}
	backend = backend[1:]
	ri, err := fs.Find(backend)
	if err != nil {
		return remote
	}
	changed := false
	for i := range ri.Options {
		o := &ri.Options[i]
		v, ok := parsed.Config.Get(o.Name)
		if !ok || v == "" || o.IsPassword || !credField(o) {
			continue
		}
		nv := transform(v)
		if nv != v {
			parsed.Config.Set(o.Name, nv)
			changed = true
		}
	}
	if !changed {
		return remote
	}
	return serialize(parsed, backend)
}

func serialize(parsed fspath.Parsed, backend string) string {
	var b strings.Builder
	b.WriteByte(':')
	b.WriteString(backend)
	keys := make([]string, 0, len(parsed.Config))
	for k := range parsed.Config {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, _ := parsed.Config.Get(k)
		b.WriteByte(',')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(escapeValue(v))
	}
	b.WriteByte(':')
	b.WriteString(parsed.Path)
	return b.String()
}

// RedactRemote returns remote with all sensitive option values
// (IsPassword or Sensitive backend fields) replaced by "***".
// Safe for logs, listings and the UI.
func RedactRemote(remote string) string {
	parsed, err := fspath.Parse(remote)
	if err != nil || parsed.Config == nil {
		return remote
	}
	backend := strings.TrimPrefix(parsed.Name, ":")
	ri, err := fs.Find(backend)
	if err != nil {
		return remote
	}
	for i := range ri.Options {
		o := &ri.Options[i]
		if !credField(o) {
			continue
		}
		if _, ok := parsed.Config.Get(o.Name); ok {
			parsed.Config.Set(o.Name, "***")
		}
	}
	return serialize(parsed, backend)
}
