package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fishandsheep/jkv/internal/store"
)

func TestExecArgumentParsing(t *testing.T) {
	s := store.New(t.TempDir())
	for _, args := range [][]string{
		{"java", "-version"}, // missing --
		{"--"},               // no command
		{"java", "21", "extra", "--", "sh"},
		{"java", "21", "extra2", "--", "sh"},
	} {
		if err := cmdExec(context.Background(), s, args); err == nil {
			t.Fatalf("exec %v accepted", args)
		}
	}
}

func TestExecEnvComposition(t *testing.T) {
	root := t.TempDir()
	t.Setenv("JKV_DIR", root)
	s := store.New(root)
	seedFakeInstall(t, s, "java", "21.0.1-tem")
	if err := s.SetDefault("java", "21.0.1-tem"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("JKV_TEST_KEEP", "1")
	env, err := execEnv(loadRuntimeCatalog(s), s, map[string]string{"java": "21.0.1-tem"})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "JAVA_HOME="+s.CandidateDir("java", "21.0.1-tem")) {
		t.Fatalf("env missing JAVA_HOME: %v", env)
	}
	if !strings.Contains(joined, "JKV_CURRENT_JAVA=21.0.1-tem") {
		t.Fatalf("env missing current marker: %v", env)
	}
	if !strings.Contains(joined, "JKV_TEST_KEEP=1") {
		t.Fatal("inherited environment dropped")
	}
	pathEntry := ""
	for _, entry := range env {
		if strings.HasPrefix(strings.ToUpper(entry), "PATH=") {
			if pathEntry != "" {
				t.Fatal("duplicate PATH entry in child environment")
			}
			pathEntry = entry
		}
	}
	want := filepath.Join(s.Root, "bin") + string(os.PathListSeparator) +
		filepath.Join(s.CandidateDir("java", "21.0.1-tem"), "bin") +
		string(os.PathListSeparator) + "/usr/bin:/bin"
	if pathEntry != "PATH="+want {
		t.Fatalf("PATH = %q, want %q", pathEntry, "PATH="+want)
	}
}

func TestEnvApplyWithFileFlag(t *testing.T) {
	root := t.TempDir()
	t.Setenv("JKV_DIR", root)
	s := store.New(root)
	seedFakeInstall(t, s, "java", "21.0.1-tem")
	if err := s.SetDefault("java", "21.0.1-tem"); err != nil {
		t.Fatal(err)
	}
	rcFile := root + "/.sdkmanrc"
	if err := writeFileForTest(rcFile, "# sdkman export\njava=21.0.1-tem\n"); err != nil {
		t.Fatal(err)
	}
	output := captureStdout(t, func() error {
		return cmdEnv(s, []string{"apply", "--file", rcFile, "--shell", "bash"})
	})
	if !strings.Contains(output, "export JAVA_HOME=") {
		t.Fatalf("apply --file output = %q", output)
	}
	if err := cmdEnv(s, []string{"apply", "--file"}); err == nil {
		t.Fatal("--file without value accepted")
	}
}

func TestEnvApplySkipsUninstalledAndAppliesRest(t *testing.T) {
	// Regression: one bad .jkvrc entry must not block the other tools.
	root := t.TempDir()
	t.Setenv("JKV_DIR", root)
	s := store.New(root)
	seedFakeInstall(t, s, "java", "21.0.1-tem")
	if err := s.SetDefault("java", "21.0.1-tem"); err != nil {
		t.Fatal(err)
	}
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })
	rcFile := root + "/.jkvrc"
	if err := writeFileForTest(rcFile, "maven=9.9.9-notinstalled\njava=21.0.1-tem\n"); err != nil {
		t.Fatal(err)
	}
	rc := loadRuntimeCatalog(s)
	versions, err := readEnvFile(rcFile, rc)
	if err != nil {
		t.Fatal(err)
	}
	output := captureStdout(t, func() error {
		return printEnv(rc, s, versions, "bash", false, false)
	})
	if !strings.Contains(output, "export JAVA_HOME=") {
		t.Fatalf("valid entry not applied: %q", output)
	}
	if strings.Contains(output, "MAVEN_HOME") {
		t.Fatalf("uninstalled entry leaked into env: %q", output)
	}
	if err := cmdEnv(s, []string{"apply", "--shell", "bash"}); err != nil {
		t.Fatalf("apply with skipped entry failed: %v", err)
	}
}

func TestUseStaysStrictOnBrokenDefault(t *testing.T) {
	root := t.TempDir()
	t.Setenv("JKV_DIR", root)
	s := store.New(root)
	seedFakeInstall(t, s, "java", "21.0.1-tem")
	if err := s.SetDefault("java", "21.0.1-tem"); err != nil {
		t.Fatal(err)
	}
	// Remove the install behind the default: `use` must fail loudly.
	if err := os.RemoveAll(s.CandidateDir("java", "21.0.1-tem")); err != nil {
		t.Fatal(err)
	}
	if err := cmdUse(s, []string{"java", "21.0.1-tem", "--shell", "bash"}); err == nil {
		t.Fatal("strict use tolerated a broken install")
	}
}

func TestInitAutoEnvHook(t *testing.T) {
	shells := map[string][]string{
		"bash": {"__jkv_auto_env", "PROMPT_COMMAND"},
		"zsh":  {"__jkv_auto_env", "add-zsh-hook chpwd"},
		"fish": {"__jkv_auto_env", "--on-variable PWD"},
	}
	for shell, markers := range shells {
		output := captureStdout(t, func() error {
			return cmdInit([]string{shell, "--auto-env"})
		})
		for _, marker := range markers {
			if !strings.Contains(output, marker) {
				t.Fatalf("%s auto env output missing %q", shell, marker)
			}
		}
	}
	plain := captureStdout(t, func() error {
		return cmdInit([]string{"zsh"})
	})
	if strings.Contains(plain, "__jkv_auto_env") {
		t.Fatal("plain init emitted auto env hook")
	}
	if err := cmdInit([]string{"powershell", "--auto-env"}); err == nil {
		t.Fatal("powershell auto env accepted")
	}
	if err := cmdInit([]string{"zsh", "--bogus"}); err == nil {
		t.Fatal("unknown init flag accepted")
	}
}
