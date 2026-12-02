package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.0", "1.1.9", 1},
		{"v1.0.0", "1.0", 0},
		{"0.1.0", "1.0.0", -1},
		{"1.0.0", "1.0.0", 0},
		{"1.0.10", "1.0.9", 1},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%s,%s)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestManifestCheckDownloadApply(t *testing.T) {
	payload := []byte("NEW-BINARY-CONTENT")
	sum := sha256.Sum256(payload)
	hexsum := hex.EncodeToString(sum[:])
	key := runtime.GOOS + "-" + runtime.GOARCH

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest":
			fmt.Fprintf(w, `{"version":"9.9.9","notes":"test","assets":{%q:{"url":%q,"sha256":%q,"size":%d}}}`,
				key, srv.URL+"/bin", hexsum, len(payload))
		case "/bin":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "app.bin")
	if err := os.WriteFile(target, []byte("OLD"), 0o755); err != nil {
		t.Fatal(err)
	}

	u, err := New(Config{Current: "1.0.0", Source: "manifest", ManifestURL: srv.URL + "/manifest", Target: target})
	if err != nil {
		t.Fatal(err)
	}
	res, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !res.HasUpdate {
		t.Fatalf("expected update, got %+v", res)
	}

	if err := u.Download(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if err := u.Apply(false); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(target)
	if string(got) != string(payload) {
		t.Errorf("target not replaced: %q", got)
	}
	old, _ := os.ReadFile(target + ".old")
	if string(old) != "OLD" {
		t.Errorf("backup missing/incorrect: %q", old)
	}
}

func TestDownloadChecksumMismatch(t *testing.T) {
	payload := []byte("data")
	key := runtime.GOOS + "-" + runtime.GOARCH

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest":
			fmt.Fprintf(w, `{"version":"2.0.0","assets":{%q:{"url":%q,"sha256":%q,"size":%d}}}`,
				key, srv.URL+"/bin", "deadbeef", len(payload))
		case "/bin":
			_, _ = w.Write(payload)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "app.bin")
	_ = os.WriteFile(target, []byte("OLD"), 0o755)

	u, err := New(Config{Current: "1.0.0", Source: "manifest", ManifestURL: srv.URL + "/manifest", Target: target})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := u.Download(context.Background(), nil); err == nil {
		t.Fatal("expected checksum mismatch error")
	}
}

func TestGitHubPickAsset(t *testing.T) {
	p := &githubProvider{goos: "windows", goarch: "amd64"}
	assets := []ghAsset{
		{Name: "checksums.txt", Size: 100},
		{Name: "video-tools-windows-amd64.exe", Size: 1000},
		{Name: "video-tools-linux-amd64", Size: 2000},
	}
	got := p.pickAsset(assets)
	if got == nil || got.Name != "video-tools-windows-amd64.exe" {
		t.Fatalf("picked wrong asset: %+v", got)
	}
}
