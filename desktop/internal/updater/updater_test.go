package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

func TestSemverComparison(t *testing.T) {
	if !IsNewerVersion("1.1.0", "1.2.0") {
		t.Fatalf("expected 1.2.0 > 1.1.0")
	}
	if !IsNewerVersion("v1.2.0", "v1.2.1") {
		t.Fatalf("expected v1.2.1 > v1.2.0")
	}
	if IsNewerVersion("1.2.0", "1.2.0") {
		t.Fatalf("equal versions should not report update")
	}
	if IsNewerVersion("1.3.0", "1.2.9") {
		t.Fatalf("older version should not report update")
	}
}

func TestUpdaterCheckAgainstMockGitHub(t *testing.T) {
	asset := ExpectedAssetName(runtime.GOOS)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v2.0.0",
			"html_url": "https://github.com/jianghaixiaozhou/NearCtrl/releases/tag/v2.0.0",
			"body": "Auto update release",
			"assets": [{"name": "` + asset + `", "browser_download_url": "https://example.com/` + asset + `"}]
		}`))
	}))
	defer ts.Close()

	u := New(DefaultRepo, "1.2.0")
	u.apiBaseURL = ts.URL

	res, err := u.Check(context.Background())
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !res.HasUpdate || res.LatestVersion != "2.0.0" || res.DownloadURL == "" {
		t.Fatalf("unexpected check result: %+v", res)
	}
}
