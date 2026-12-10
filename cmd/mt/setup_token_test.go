package main

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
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
	if again, _ := prepareSetupToken(t.Context(), fakeHashLoader(""), "", dir, "127.0.0.1:8080"); again == token {
		t.Fatal("each start must generate a fresh token")
	}
	if tok, p := prepareSetupToken(t.Context(), fakeHashLoader("$2a$hash"), "", dir, "127.0.0.1:8080"); tok != "" || p != "" {
		t.Fatal("no token once a password exists")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale token file should be removed, stat err=%v", err)
	}
}
