package providers

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileRemote(t *testing.T) {
	p := &Profile{
		Name: "nas",
		Type: "smb",
		Root: "share/docs",
		Options: map[string]string{
			"host": "192.168.1.10",
			"user": "andre",
		},
	}
	got := p.Remote(nil)
	want := `:smb,host=192.168.1.10,user=andre:share/docs`
	if got != want {
		t.Fatalf("Remote() = %q, want %q", got, want)
	}
}

func TestProfileRemoteEscapesValues(t *testing.T) {
	p := &Profile{
		Name: "x",
		Type: "sftp",
		Options: map[string]string{
			"descr": "a,b'c=d",
		},
	}
	got := p.Remote(nil)
	if !strings.Contains(got, "descr='a,b''c=d'") {
		t.Fatalf("value not escaped: %q", got)
	}
}

func TestProfileRemoteObscuresPasswords(t *testing.T) {
	p := &Profile{Name: "r", Type: "sftp", Options: map[string]string{"host": "h"}}
	got := p.Remote(map[string]string{"pass": "secret123"})
	// sftp backend marks "pass" as IsPassword → must be obscured, not literal
	if strings.Contains(got, "secret123") {
		t.Fatalf("plaintext password leaked into remote: %q", got)
	}
	if !strings.Contains(got, "pass=") {
		t.Fatalf("pass option missing: %q", got)
	}
	// non-password secrets must NOT be obscured
	got2 := p.Remote(map[string]string{"pass": "secret123", "shell_type": "unix"})
	if !strings.Contains(got2, "shell_type=unix") {
		t.Fatalf("non-password secret should stay literal: %q", got2)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	s := NewStoreAt(filepath.Join(t.TempDir(), "connections.json"))

	p := &Profile{Name: "b", Type: "drive", Root: "docs", Secrets: map[string]bool{"token": true}}
	if err := s.Put(p); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(&Profile{Name: "a", Type: "mega"}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "a" || list[1].Name != "b" {
		t.Fatalf("unexpected list: %+v", list)
	}

	got, err := s.Get("b")
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != "drive" || got.Root != "docs" || !got.Secrets["token"] {
		t.Fatalf("unexpected profile: %+v", got)
	}

	if _, err := s.Get("nope"); err == nil {
		t.Fatal("expected error for missing profile")
	}

	if err := s.Delete("b"); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List()
	if len(list) != 1 {
		t.Fatalf("expected 1 profile after delete, got %d", len(list))
	}
}

func TestStorePutValidates(t *testing.T) {
	s := NewStoreAt(filepath.Join(t.TempDir(), "c.json"))
	if err := s.Put(&Profile{Type: "sftp"}); err == nil {
		t.Fatal("expected error: missing name")
	}
	if err := s.Put(&Profile{Name: "x"}); err == nil {
		t.Fatal("expected error: missing type")
	}
}
