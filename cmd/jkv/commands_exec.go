package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fishandsheep/jkv/internal/store"
)

// cmdExec runs a command with the jkv-managed environment applied to that
// process only, so scripts, IDEs and CI can use jkv without a shell hook:
//
//	jkv exec -- mvn -v                 # defaults for every tool
//	jkv exec java 21 -- java -version  # override one tool
func cmdExec(ctx context.Context, s *store.Store, args []string) error {
	var left, right []string
	seenSeparator := false
	for _, arg := range args {
		if arg == "--" {
			if seenSeparator {
				return usageErrorf("用法: jkv exec [工具] [版本] -- <命令> [参数...]")
			}
			seenSeparator = true
			continue
		}
		if seenSeparator {
			right = append(right, arg)
		} else {
			left = append(left, arg)
		}
	}
	if !seenSeparator || len(right) == 0 || len(left) > 2 {
		return usageErrorf("用法: jkv exec [工具] [版本] -- <命令> [参数...]")
	}
	versions, err := s.Defaults()
	if err != nil {
		return err
	}
	if len(left) > 0 {
		want := versions[left[0]]
		if len(left) == 2 {
			want = left[1]
		}
		if want == "" {
			return notFoundErrorf("%s 未设置默认版本", left[0])
		}
		v, err := installedMatch(s, left[0], want)
		if err != nil {
			return err
		}
		versions[left[0]] = v
	}
	env, err := execEnv(loadRuntimeCatalog(s), s, versions)
	if err != nil {
		return err
	}
	// exec.Command resolves the executable against the parent's PATH, but the
	// child must find managed tools via the constructed environment. Resolve
	// the name against the child PATH using Go's own platform logic (Windows
	// PATHEXT included), then pin the resolved path on the command.
	originalPath := os.Getenv("PATH")
	childPath := ""
	for _, entry := range env {
		if strings.HasPrefix(strings.ToUpper(entry), "PATH=") {
			childPath = entry[len("PATH="):]
		}
	}
	os.Setenv("PATH", childPath)
	resolved, lookErr := exec.LookPath(right[0])
	os.Setenv("PATH", originalPath)
	if lookErr != nil {
		return notFoundErrorf("命令不存在: %s", right[0])
	}
	command := exec.CommandContext(ctx, resolved, right[1:]...)
	command.Args = right
	command.Env = env
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			if signal, signaled := childSignal(exitErr); signaled {
				// Encode as a negative code; exitCodeFor turns it into 128+N.
				code = -signal
			}
			return &childExitError{code: code}
		}
		return err
	}
	return nil
}

// execEnv builds the child process environment: every configured tool gets
// its *_HOME, JKV_CURRENT_* and bin directory on PATH, followed by the jkv
// bin directory. Candidates without a known activation variable are skipped.
func execEnv(rc *runtimeCatalog, s *store.Store, versions map[string]string) ([]string, error) {
	type activation struct {
		candidate string
		varName   string
		home      string
		version   string
	}
	var activations []activation
	for _, candidate := range sortedKeys(versions) {
		home, err := s.Home(candidate, versions[candidate])
		if err != nil {
			return nil, err
		}
		if name := rc.homeEnv(candidate); name != "" {
			activations = append(activations, activation{candidate: candidate, varName: name, home: home, version: versions[candidate]})
		}
	}
	path := ""
	for _, item := range activations {
		path = filepath.Join(item.home, "bin") + string(os.PathListSeparator) + path
	}
	path = filepath.Join(s.Root, "bin") + string(os.PathListSeparator) + path + os.Getenv("PATH")
	environ := make([]string, 0, len(os.Environ())+2*len(activations)+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(strings.ToUpper(entry), "PATH=") {
			continue
		}
		environ = append(environ, entry)
	}
	for _, item := range activations {
		environ = append(environ, item.varName+"="+item.home, currentVar(item.candidate)+"="+item.version)
	}
	environ = append(environ, "JKV_DIR="+s.Root, "PATH="+path)
	return environ, nil
}
