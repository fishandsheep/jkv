package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fishandsheep/jkv/internal/catalog"
	"github.com/fishandsheep/jkv/internal/store"
)

// seedTrustedSnapshot stores a valid signed snapshot in s's trusted cache so
// loadRuntimeCatalog resolves its candidates offline.
func seedTrustedSnapshot(t *testing.T, s *store.Store, mutate func(*catalog.Snapshot)) {
	t.Helper()
	data := readV03Snapshot(t)
	var snapshot catalog.Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	snapshot.Sequence = 42
	if mutate != nil {
		mutate(&snapshot)
	}
	body, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	keyID := "test-runtime"
	latest := signedLatest(t, body, private, keyID)
	hash := sha256.Sum256(body)
	if err := saveFetchedCatalog(s, store.TrustedCatalogState{}, catalog.FetchedSnapshot{
		Endpoint:          "test",
		KeyIDs:            []string{keyID},
		Snapshot:          snapshot,
		SnapshotBytes:     body,
		SnapshotSignature: signedDocument(t, body, private, keyID),
		LatestBytes:       latest,
		LatestSignature:   signedDocument(t, latest, private, keyID),
		Latest:            catalog.Latest{Sequence: 42, SnapshotSHA256: hex.EncodeToString(hash[:])},
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JKV_CATALOG_KEY_ID", keyID)
	t.Setenv("JKV_CATALOG_PUBLIC_KEY", base64.StdEncoding.EncodeToString(private.Public().(ed25519.PublicKey)))
	t.Setenv("JKV_CATALOG_ENDPOINT", "")
	t.Setenv("JKV_CATALOG_FALLBACK_ENDPOINT", "")
}

func addSnapshotCandidate(snapshot *catalog.Snapshot, candidate catalog.SnapshotCandidate) {
	snapshot.Candidates = append(snapshot.Candidates, candidate)
}

func kotlinSnapshotCandidate(homeEnv string) catalog.SnapshotCandidate {
	return catalog.SnapshotCandidate{
		Name:          "kotlin",
		DisplayName:   "Kotlin",
		Description:   "Kotlin compiler",
		Homepage:      "https://kotlinlang.org/",
		HomeEnv:       homeEnv,
		DefaultVendor: "jetbrains",
		Vendors: []catalog.Vendor{{
			Name:        "jetbrains",
			DisplayName: "JetBrains",
			Releases: []catalog.SnapshotRelease{{
				Version:     "2.0.10",
				Selector:    "2.0.10",
				SupportTier: "beta",
				Artifacts: []catalog.Artifact{{
					ArtifactID:  "kotlin/jetbrains/2.0.10/linux-x64/tar.gz/r1",
					ArchiveType: "tar.gz",
					Platforms:   []catalog.Platform{{OS: "linux", Arch: "x64"}},
					URL:         "https://artifacts.example.invalid/kotlin-2.0.10.tar.gz",
				}},
			}},
		}},
	}
}

func seedFakeInstall(t *testing.T, s *store.Store, candidate, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(s.CandidateDir(candidate, version), "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeCatalogMergesSnapshotCandidates(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	rc := loadRuntimeCatalog(s)
	if !rc.IsCandidate("kotlin") {
		t.Fatal("snapshot candidate kotlin not resolved")
	}
	if got := rc.homeEnv("kotlin"); got != "KOTLIN_HOME" {
		t.Fatalf("kotlin home env = %q", got)
	}
	if got := rc.homeEnv("java"); got != "JAVA_HOME" {
		t.Fatalf("java home env = %q", got)
	}
	// Snapshot home_env wins over the built-in fallback mapping.
	if got := rc.homeEnv("springboot"); got != "SPRINGBOOT_HOME" {
		t.Fatalf("springboot home env = %q", got)
	}
	found := false
	for _, name := range rc.Names() {
		if name == "kotlin" {
			found = true
		}
	}
	if !found {
		t.Fatalf("names = %v", rc.Names())
	}
}

func TestRuntimeCatalogFallsBackToBuiltinsWithoutTrustedState(t *testing.T) {
	t.Setenv("JKV_CATALOG_KEY_ID", "")
	t.Setenv("JKV_CATALOG_PUBLIC_KEY", "")
	rc := loadRuntimeCatalog(store.New(t.TempDir()))
	if !rc.IsCandidate("java") || rc.homeEnv("java") != "JAVA_HOME" {
		t.Fatalf("builtin fallback = %v", rc.homeEnv("java"))
	}
	if rc.IsCandidate("kotlin") {
		t.Fatal("unknown candidate accepted without snapshot")
	}
}

func TestRuntimeCatalogRejectsTamperedTrustedState(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	state, err := s.LoadTrustedCatalog()
	if err != nil {
		t.Fatal(err)
	}
	current := 0
	for index, snapshot := range state.Snapshots {
		if snapshot.Sequence == 42 {
			current = index
		}
	}
	var parsed catalog.Snapshot
	if err := json.Unmarshal(state.Snapshots[current].Snapshot, &parsed); err != nil {
		t.Fatal(err)
	}
	addSnapshotCandidate(&parsed, kotlinSnapshotCandidate("EVIL_HOME"))
	body, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	state.Snapshots[current].Snapshot = body
	// Write directly: SaveTrustedCatalog refuses same-sequence rewrites, which
	// is exactly the protection this test bypasses to reach the verifier.
	blob, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Root, "cache", "trusted-catalog.json"), blob, 0o600); err != nil {
		t.Fatal(err)
	}
	rc := loadRuntimeCatalog(s)
	if rc.IsCandidate("kotlin") {
		t.Fatal("tampered snapshot candidate accepted")
	}
}

func TestUseSnapshotCandidateEmitsSnapshotHomeEnv(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	seedFakeInstall(t, s, "kotlin", "2.0.10")
	output := captureStdout(t, func() error {
		return cmdUse(s, []string{"kotlin", "2.0.10", "--shell", "bash"})
	})
	if !strings.Contains(output, "export KOTLIN_HOME=") || !strings.Contains(output, "JKV_CURRENT_KOTLIN") {
		t.Fatalf("use output = %q", output)
	}
}

func TestUseRejectsSnapshotCandidateWithoutHomeEnv(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate(""))
	})
	seedFakeInstall(t, s, "kotlin", "2.0.10")
	err := cmdUse(s, []string{"kotlin", "2.0.10", "--shell", "bash"})
	if err == nil || !strings.Contains(err.Error(), "home_env") {
		t.Fatalf("use without home_env error = %v", err)
	}
}

func TestEnvApplyAcceptsSnapshotCandidate(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	seedFakeInstall(t, s, "kotlin", "2.0.10")
	rc := loadRuntimeCatalog(s)
	project := t.TempDir()
	path := filepath.Join(project, ".jkvrc")
	if err := os.WriteFile(path, []byte("kotlin=2.0.10\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	versions, err := readEnvFile(path, rc)
	if err != nil {
		t.Fatal(err)
	}
	output := captureStdout(t, func() error {
		return printEnv(rc, s, versions, "bash", false, false)
	})
	if !strings.Contains(output, "export KOTLIN_HOME=") {
		t.Fatalf("env apply output = %q", output)
	}
	if err := os.WriteFile(path, []byte("unknown=1.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readEnvFile(path, rc); err == nil {
		t.Fatal("unknown candidate accepted in .jkvrc")
	}
}

func TestClearEnvCoversSnapshotCandidates(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	seedFakeInstall(t, s, "kotlin", "2.0.10")
	output := captureStdout(t, func() error {
		return printClearEnv(loadRuntimeCatalog(s), s, "bash")
	})
	for _, want := range []string{"KOTLIN_HOME", "JKV_CURRENT_KOTLIN"} {
		if !strings.Contains(output, want) {
			t.Fatalf("clear output = %q", output)
		}
	}
}

func TestCompletionIncludesSnapshotCandidate(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	rc := loadRuntimeCatalog(s)
	if got := completions(context.Background(), s, rc, []string{"install", "k"}); !containsString(got, "kotlin") {
		t.Fatalf("install completions = %v", got)
	}
	if got := completions(context.Background(), s, rc, []string{"use", "kot"}); !containsString(got, "kotlin") {
		t.Fatalf("use completions = %v", got)
	}
	seedFakeInstall(t, s, "kotlin", "2.0.10")
	if got := completions(context.Background(), s, rc, []string{"use", "kotlin", ""}); !containsString(got, "2.0.10") {
		t.Fatalf("version completions = %v", got)
	}
}

func TestCleanAcceptsSnapshotCandidate(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	output := captureStdout(t, func() error {
		return cmdClean(context.Background(), s, []string{"downloads", "kotlin"})
	})
	if !strings.Contains(output, "0 个文件") {
		t.Fatalf("clean output = %q", output)
	}
}

func TestCurrentOverlayIncludesSnapshotCandidate(t *testing.T) {
	s := store.New(t.TempDir())
	seedTrustedSnapshot(t, s, func(snapshot *catalog.Snapshot) {
		addSnapshotCandidate(snapshot, kotlinSnapshotCandidate("KOTLIN_HOME"))
	})
	t.Setenv("JKV_CURRENT_KOTLIN", "2.0.10")
	output := captureStdout(t, func() error {
		return cmdCurrent(context.Background(), s, nil)
	})
	if !strings.Contains(output, "kotlin") || !strings.Contains(output, "2.0.10") {
		t.Fatalf("current output = %q", output)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func writeFileForTest(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}
