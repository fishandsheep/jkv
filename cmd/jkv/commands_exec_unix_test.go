//go:build unix

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fishandsheep/jkv/internal/store"
)

func TestExecRunsManagedToolWithoutParentPath(t *testing.T) {
	// Regression: exec.Command resolves the executable with the parent's PATH,
	// which would make `jkv exec java 21 -- java` fail for managed-only tools.
	root := t.TempDir()
	t.Setenv("JKV_DIR", root)
	t.Setenv("PATH", "/usr/bin:/bin")
	s := store.New(root)
	seedFakeInstall(t, s, "java", "21.0.1-tem")
	script := filepath.Join(s.CandidateDir("java", "21.0.1-tem"), "bin", "java")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho managed-java-ok"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefault("java", "21.0.1-tem"); err != nil {
		t.Fatal(err)
	}
	output := captureStdout(t, func() error {
		return cmdExec(context.Background(), s, []string{"java", "21", "--", "java"})
	})
	if !strings.Contains(output, "managed-java-ok") {
		t.Fatalf("exec output = %q", output)
	}
}

func TestExecUsesDefaultVersionWhenOmitted(t *testing.T) {
	// Regression: `jkv exec java -- cmd` must fall back to the default version.
	root := t.TempDir()
	t.Setenv("JKV_DIR", root)
	t.Setenv("PATH", "/usr/bin:/bin")
	s := store.New(root)
	seedFakeInstall(t, s, "java", "21.0.1-tem")
	script := filepath.Join(s.CandidateDir("java", "21.0.1-tem"), "bin", "java")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho default-version-ok"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefault("java", "21.0.1-tem"); err != nil {
		t.Fatal(err)
	}
	output := captureStdout(t, func() error {
		return cmdExec(context.Background(), s, []string{"java", "--", "java"})
	})
	if !strings.Contains(output, "default-version-ok") {
		t.Fatalf("exec output = %q", output)
	}
	if err := cmdExec(context.Background(), s, []string{"maven", "--", "mvn"}); err == nil || !strings.Contains(err.Error(), "未设置默认版本") {
		t.Fatalf("exec without default error = %v", err)
	}
}

func TestExecPropagatesSignalStyleExitCode(t *testing.T) {
	root := t.TempDir()
	t.Setenv("JKV_DIR", root)
	s := store.New(root)
	err := cmdExec(context.Background(), s, []string{"--", "sh", "-c", "kill -TERM $$"})
	child, ok := err.(*childExitError)
	if !ok {
		t.Fatalf("expected childExitError, got %v", err)
	}
	if got := exitCodeFor(child); got != 128+15 {
		t.Fatalf("exit code for SIGTERM = %d, want %d", got, 128+15)
	}
}
