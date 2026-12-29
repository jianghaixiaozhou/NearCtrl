package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const DefaultRepo = "jianghaixiaozhou/NearCtrl"

type CheckResult struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	AssetName      string `json:"asset_name,omitempty"`
	DownloadURL    string `json:"download_url,omitempty"`
	ReleaseURL     string `json:"release_url,omitempty"`
	ReleaseNotes   string `json:"release_notes,omitempty"`
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type Updater struct {
	repo           string
	currentVersion string
	apiBaseURL     string
	httpClient     *http.Client
}

func New(repo, currentVersion string) *Updater {
	if repo == "" {
		repo = DefaultRepo
	}
	return &Updater{
		repo:           repo,
		currentVersion: currentVersion,
		apiBaseURL:     "https://api.github.com",
		httpClient:     &http.Client{Timeout: 30 * time.Second},
	}
}

func ExpectedAssetName(goos string) string {
	if goos == "windows" {
		return "NearCtrl-windows-amd64.exe"
	}
	return "nearctrl-linux-amd64"
}

func (u *Updater) Check(ctx context.Context) (*CheckResult, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(u.apiBaseURL, "/"), u.repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "NearCtrl-Updater/"+u.currentVersion)

	resp, err := u.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return &CheckResult{
			CurrentVersion: u.currentVersion,
			LatestVersion:  u.currentVersion,
			HasUpdate:      false,
		}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases api returned %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	wantAsset := ExpectedAssetName(runtime.GOOS)
	var downloadURL string
	for _, a := range rel.Assets {
		if a.Name == wantAsset {
			downloadURL = a.BrowserDownloadURL
			break
		}
	}

	return &CheckResult{
		CurrentVersion: u.currentVersion,
		LatestVersion:  latest,
		HasUpdate:      IsNewerVersion(u.currentVersion, latest) && downloadURL != "",
		AssetName:      wantAsset,
		DownloadURL:    downloadURL,
		ReleaseURL:     rel.HTMLURL,
		ReleaseNotes:   rel.Body,
	}, nil
}

// DownloadAndStage downloads the release binary next to the current executable
// and prepares the platform-specific self-replacement.
func (u *Updater) DownloadAndStage(ctx context.Context, downloadURL string) (string, error) {
	if strings.TrimSpace(downloadURL) == "" {
		return "", errors.New("missing download url")
	}
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	exePath, err = filepath.EvalSymlinks(exePath)
	if err != nil {
		return "", err
	}

	stagePath := exePath + ".new"
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "NearCtrl-Updater/"+u.currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with status %d", resp.StatusCode)
	}

	out, err := os.Create(stagePath)
	if err != nil {
		return "", err
	}
	written, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil || written < 1024 {
		_ = os.Remove(stagePath)
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		return "", errors.New("downloaded binary too small")
	}
	_ = os.Chmod(stagePath, 0o755)
	return stagePath, applyReplacement(exePath, stagePath)
}

// IsNewerVersion compares two dotted semantic versions (e.g. "1.1.0" vs "1.2.0").
func IsNewerVersion(current, latest string) bool {
	cParts := parseSemver(current)
	lParts := parseSemver(latest)
	for i := 0; i < 3; i++ {
		if lParts[i] > cParts[i] {
			return true
		}
		if lParts[i] < cParts[i] {
			return false
		}
	}
	return false
}

func parseSemver(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}
