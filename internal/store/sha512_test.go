package store

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fishandsheep/jkv/internal/catalog"
)

func sha512Hex(b []byte) string {
	sum := sha512.Sum512(b)
	return hex.EncodeToString(sum[:])
}

func sha256Hex(b []byte) string {
	sum := newDigest("sha256")
	sum.Write(b)
	return hex.EncodeToString(sum.Sum(nil))
}

// smallTarGz builds a minimal valid tar.gz containing one file, so installs
// in these tests genuinely succeed through the unpack stage.
func smallTarGz(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "tool/bin/tool", Mode: 0o755, Size: int64(len("working"))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("working")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallVerifiesSHA512Value(t *testing.T) {
	archive := smallTarGz(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tool.tar.gz" {
			_, _ = w.Write(archive)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	s := New(t.TempDir())
	release := catalog.Release{
		Candidate: "maven", Version: "3.9.11", ArtifactID: "m/apache/3.9.11/x64/r1",
		URL:           server.URL + "/tool.tar.gz",
		ChecksumValue: sha512Hex(archive), ChecksumAlgorithm: "sha512",
	}
	if err := s.InstallWithOptions(t.Context(), release, nil, InstallOptions{}); err != nil {
		t.Fatalf("sha512-value install = %v", err)
	}

	bad := release
	bad.ChecksumValue = strings.Repeat("0", 128)
	err := New(t.TempDir()).InstallWithOptions(t.Context(), bad, nil, InstallOptions{})
	if err == nil || !errors.Is(err, ErrIntegrity) || !strings.Contains(err.Error(), "校验和不匹配") {
		t.Fatalf("wrong sha512 digest error = %v", err)
	}
}

func TestInstallVerifiesSHA512ChecksumURL(t *testing.T) {
	archive := smallTarGz(t)
	digest := sha512Hex(archive)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tool.tar.gz":
			_, _ = w.Write(archive)
		case "/tool.tar.gz.sha512":
			_, _ = w.Write([]byte(digest + "  tool.tar.gz\n"))
		default:
			http.NotFound(w, r)
		}
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	s := New(t.TempDir())
	release := catalog.Release{
		Candidate: "maven", Version: "3.9.11", ArtifactID: "m/apache/3.9.11/x64/r1",
		URL:         server.URL + "/tool.tar.gz",
		ChecksumURL: server.URL + "/tool.tar.gz.sha512", ChecksumAlgorithm: "sha512",
	}
	if err := s.InstallWithOptions(t.Context(), release, nil, InstallOptions{}); err != nil {
		t.Fatalf("sha512 checksum-url install = %v", err)
	}

	// A 64-hex checksum file must be rejected for a sha512 release.
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tool.tar.gz":
			_, _ = w.Write(archive)
		case "/tool.tar.gz.sha512":
			_, _ = w.Write([]byte(strings.Repeat("a", 64) + "  tool.tar.gz\n"))
		default:
			http.NotFound(w, r)
		}
	})
	err := New(t.TempDir()).InstallWithOptions(t.Context(), release, nil, InstallOptions{})
	if err == nil || !errors.Is(err, ErrIntegrity) || !strings.Contains(err.Error(), "无效校验和") {
		t.Fatalf("short sha512 checksum-url error = %v", err)
	}
}

func TestCachedDigestLegacyAndAlgorithmAware(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	payload := []byte("payload")
	digest := sha512Hex(payload)

	writeMetadata := func(entry archiveMetadata) {
		t.Helper()
		metadata, err := json.MarshalIndent(entry, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, "cache", "downloads", "maven", "3.9.11")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "archive"), payload, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "metadata.json"), metadata, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	release := catalog.Release{Candidate: "maven", Version: "3.9.11", URL: "https://example.test/m.tar.gz"}

	writeMetadata(archiveMetadata{
		SchemaVersion: 1, Release: release,
		Digest: digest, DigestAlgorithm: "sha512",
	})
	if _, ok := s.validCachedArchive(release); !ok {
		t.Fatal("algorithm-aware sha512 cache entry rejected")
	}

	writeMetadata(archiveMetadata{
		SchemaVersion: 1, Release: release,
		SHA256: sha256Hex(payload),
	})
	if _, ok := s.validCachedArchive(release); !ok {
		t.Fatal("legacy sha256 cache entry rejected")
	}

	writeMetadata(archiveMetadata{
		SchemaVersion: 1, Release: release,
		Digest: digest, DigestAlgorithm: "sha512",
	})
	if _, ok := s.validCachedArchive(release); !ok {
		t.Fatal("sha512 cache entry rejected after rewrite")
	}
}
