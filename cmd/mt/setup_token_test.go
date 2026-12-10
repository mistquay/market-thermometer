package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type fakeHashLoader string

func (f fakeHashLoader) LoadAdminPasswordHash(context.Context) (string, error) { return string(f), nil }

func TestPrepareSetupTokenWritesAndCleansFile(t *testing.T) {
	dir := t.TempDir()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	token, path := prepareSetupToken(t.Context(), fakeHashLoader(""), "", dir, "127.0.0.1:8080")
	if len(token) != 32 || path != filepath.Join(dir, setupTokenFileName) {
		t.Fatalf("token=%d chars path=%q", len(token), path)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != token+"\n" {
		t.Fatalf("token file = %q, %v", b, err)
	}
	if bytes.Contains(logs.Bytes(), []byte(token)) {
		t.Fatal("setup token must never be written to the log")
	}
	if !bytes.Contains(logs.Bytes(), []byte(path)) {
		t.Fatal("log should point to the setup-token file")
	}
	logs.Reset()
	if again, _ := prepareSetupToken(t.Context(), fakeHashLoader(""), "", dir, "127.0.0.1:8080"); again != token {
		t.Fatal("restart before the password is set must reuse the existing token")
	}
	if bytes.Contains(logs.Bytes(), []byte(token)) {
		t.Fatal("reused setup token must never be written to the log")
	}
	if tok, p := prepareSetupToken(t.Context(), fakeHashLoader("$2a$hash"), "", dir, "127.0.0.1:8080"); tok != "" || p != "" {
		t.Fatal("no token once a password exists")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale token file should be removed, stat err=%v", err)
	}
}

func TestPrepareSetupTokenRegeneratesUnusableFile(t *testing.T) {
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	valid := strings.Repeat("ab", setupTokenBytes)
	cases := []struct {
		name  string
		setup func(t *testing.T, path string)
		unix  bool
	}{
		{name: "malformed", setup: func(t *testing.T, path string) { writeSetupTokenTestFile(t, path, "not-a-token\n", 0o600) }},
		{name: "uppercase", setup: func(t *testing.T, path string) { writeSetupTokenTestFile(t, path, strings.ToUpper(valid)+"\n", 0o600) }},
		{name: "too short", setup: func(t *testing.T, path string) { writeSetupTokenTestFile(t, path, valid[:20]+"\n", 0o600) }},
		{name: "empty", setup: func(t *testing.T, path string) { writeSetupTokenTestFile(t, path, "", 0o600) }},
		{name: "group readable", unix: true, setup: func(t *testing.T, path string) { writeSetupTokenTestFile(t, path, valid+"\n", 0o640) }},
		{name: "symlink", unix: true, setup: func(t *testing.T, path string) {
			target := filepath.Join(t.TempDir(), "elsewhere")
			writeSetupTokenTestFile(t, target, valid+"\n", 0o600)
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.unix && runtime.GOOS == "windows" {
				t.Skip("permission bits and symlinks are not reliable on Windows")
			}
			dir := t.TempDir()
			path := filepath.Join(dir, setupTokenFileName)
			tc.setup(t, path)
			token, got := prepareSetupToken(t.Context(), fakeHashLoader(""), "", dir, "127.0.0.1:8080")
			if len(token) != 2*setupTokenBytes || token == valid || got != path {
				t.Fatalf("token=%q path=%q, want a freshly generated token", token, got)
			}
			fi, err := os.Lstat(path)
			if err != nil || !fi.Mode().IsRegular() {
				t.Fatalf("token file should be a regular file, stat=%v err=%v", fi, err)
			}
			if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
				t.Fatalf("token file mode = %v, want 0600", fi.Mode().Perm())
			}
			b, _ := os.ReadFile(path)
			if string(b) != token+"\n" {
				t.Fatalf("token file = %q, want regenerated token", b)
			}
		})
	}
}

func TestPrepareSetupTokenReusesValidFile(t *testing.T) {
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	dir := t.TempDir()
	path := filepath.Join(dir, setupTokenFileName)
	valid := strings.Repeat("0f", setupTokenBytes)
	writeSetupTokenTestFile(t, path, valid+"\n", 0o600)
	if token, _ := prepareSetupToken(t.Context(), fakeHashLoader(""), "", dir, "127.0.0.1:8080"); token != valid {
		t.Fatalf("token = %q, want existing %q", token, valid)
	}
	// 口令已在配置文件里设置时同样删除令牌文件。
	if token, p := prepareSetupToken(t.Context(), fakeHashLoader(""), "$2a$hash", dir, "127.0.0.1:8080"); token != "" || p != "" {
		t.Fatal("no token once a password is configured")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("token file should be removed, stat err=%v", err)
	}
}

func writeSetupTokenTestFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}
