package plan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPyPIFetchAndOfflineReplay(t *testing.T) {
	wheel := filepath.Join("..", "..", "fixtures", "wheelhouse", "helper_pkg-1.0.0-py3-none-any.whl")
	data, err := os.ReadFile(wheel)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	requests := 0
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if strings.HasPrefix(r.URL.Path, "/pypi/") {
			json.NewEncoder(w).Encode(map[string]any{"urls": []any{map[string]any{
				"filename": filepath.Base(wheel), "packagetype": "bdist_wheel", "size": len(data),
				"url": server.URL + "/files/wheel", "digests": map[string]string{"sha256": hash},
			}}})
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	cache := t.TempDir()
	parsed, _ := url.Parse(server.URL)
	host := parsed.Hostname()
	spec := PyPIWheel{Version: "1.0.0", SHA256: hash}
	file, err := acquirePyPIWithClient(context.Background(), cache, server.URL, host, "helper-pkg", "3.12", spec, true, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("expected metadata and wheel requests, got %d", requests)
	}
	wrong := spec
	wrong.SHA256 = strings.Repeat("0", 64)
	if _, err := acquirePyPIWithClient(context.Background(), t.TempDir(), server.URL, host, "helper-pkg", "3.12", wrong, true, server.Client()); err == nil {
		t.Fatal("incorrect digest was accepted")
	}
	requestsAfterWrongDigest := requests
	replayed, err := acquirePyPIWithClient(context.Background(), cache, server.URL, host, "helper-pkg", "3.12", spec, false, server.Client())
	if err != nil || replayed != file || requests != requestsAfterWrongDigest {
		t.Fatalf("offline replay: path=%q err=%v requests=%d", replayed, err, requests)
	}
	if err := os.WriteFile(file, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := acquirePyPIWithClient(context.Background(), cache, server.URL, host, "helper-pkg", "3.12", spec, false, server.Client()); err == nil {
		t.Fatal("tampered cache was accepted")
	}
}

func TestPyPIRequiresDigestAndMatchingArtifact(t *testing.T) {
	if _, err := acquirePyPI(context.Background(), t.TempDir(), "https://pypi.org", "example", "3.12", PyPIWheel{Version: "1"}, true); err == nil {
		t.Fatal("missing digest was accepted")
	}
	if matchesPyPIWheel("../helper_pkg-1.0.0-py3-none-any.whl", "helper-pkg", "1.0.0", "3.12") || matchesPyPIWheel("helper_pkg-1.0.0-py3-none-any.whl", "helper-pkg", "2.0.0", "3.12") {
		t.Fatal("unsafe or wrong-version wheel was accepted")
	}
}
