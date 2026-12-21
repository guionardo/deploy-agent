package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/setupstore"
)

type githubRelease struct {
	Draft      bool                 `json:"draft"`
	Prerelease bool                 `json:"prerelease"`
	TagName    string               `json:"tag_name"`
	Assets     []githubReleaseAsset `json:"assets"`
}

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

// FetchGitHub resolves a public GitHub release and stages its pinned asset.
func FetchGitHub(ctx context.Context, setupPath, repository, releaseSelector, assetName string) (string, error) {
	return fetchGitHubAt(ctx, setupPath, repository, releaseSelector, assetName, "https://api.github.com")
}

func fetchGitHubAt(ctx context.Context, setupPath, repository, releaseSelector, assetName, apiBase string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	if setup.SourceSHA256 == "" {
		return "", errors.New("setup: source.sha256 is required for github-release")
	}
	token := ""
	if setup.SourceTokenRef != "" {
		var exists bool
		token, exists, err = setupstore.SecretGet(setupPath, setup.SourceTokenRef)
		if err != nil {
			return "", err
		}
		if !exists || token == "" {
			return "", errors.New("source: GitHub token secret is not configured")
		}
	}
	if releaseSelector == "" {
		releaseSelector = "latest"
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || assetName == "" {
		return "", errors.New("source: invalid GitHub repository or asset")
	}
	endpoint := strings.TrimRight(apiBase, "/") + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases/latest"
	if releaseSelector != "latest" {
		endpoint = strings.TrimRight(apiBase, "/") + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases/tags/" + url.PathEscape(releaseSelector)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("source: create GitHub request: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "deploy-agent")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("source: GitHub release request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("source: GitHub release returned HTTP %d", response.StatusCode)
	}
	var release githubRelease
	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return "", errors.New("source: invalid GitHub release response")
	}
	if release.Draft || release.Prerelease {
		return "", errors.New("source: GitHub release is draft or prerelease")
	}
	for _, asset := range release.Assets {
		if asset.Name != assetName {
			continue
		}
		if !strings.EqualFold(asset.Digest, "sha256:"+setup.SourceSHA256) {
			return "", errors.New("source: GitHub asset digest does not match setup.sha256")
		}
		return fetch(ctx, setupPath, asset.BrowserDownloadURL, true, "Authorization", "Bearer "+token)
	}
	return "", fmt.Errorf("source: GitHub release asset %q not found", assetName)
}
