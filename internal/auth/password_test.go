package auth

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
)

func TestLoadOrCreateGeneratesAndPersists(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nested", "password")

	pw, err := LoadOrCreate(file)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}

	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(pw) {
		t.Errorf("password = %q, want 16 hex chars", pw)
	}

	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read password file: %v", err)
	}
	if string(data) != pw {
		t.Errorf("file content = %q, want %q", data, pw)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatalf("stat password file: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestLoadOrCreateReusesExisting(t *testing.T) {
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("s3cret-pw\n"), 0o600); err != nil {
		t.Fatalf("write password file: %v", err)
	}

	pw, err := LoadOrCreate(file)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if pw != "s3cret-pw" {
		t.Errorf("password = %q, want %q", pw, "s3cret-pw")
	}
}

func TestLoadOrCreateEnvPriority(t *testing.T) {
	t.Setenv("CRUSH_WEB_PASSWORD", "abc123")

	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("file-password"), 0o600); err != nil {
		t.Fatalf("write password file: %v", err)
	}

	pw, err := LoadOrCreate(file)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if pw != "abc123" {
		t.Errorf("password = %q, want env value %q", pw, "abc123")
	}

	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read password file: %v", err)
	}
	if string(data) != "file-password" {
		t.Errorf("file content = %q, want %q (env must win, file untouched)", data, "file-password")
	}
}

func TestLoadOrCreateEnvDoesNotCreateFile(t *testing.T) {
	t.Setenv("CRUSH_WEB_PASSWORD", "abc123")

	file := filepath.Join(t.TempDir(), "password")
	if _, err := LoadOrCreate(file); err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("password file created despite env override")
	}
}

func TestLoadOrCreateEmptyFileErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatalf("write password file: %v", err)
	}

	if _, err := LoadOrCreate(file); err == nil {
		t.Error("LoadOrCreate with empty file: want error, got nil")
	}
}
