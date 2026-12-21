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

type giteaRelease struct {
	Draft      bool `json:"draft"`
	Prerelease bool `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Digest             string `json:"digest"`
	} `json:"assets"`
}

func FetchGitea(ctx context.Context, setupPath, repository, releaseSelector, assetName string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	return fetchGiteaAt(ctx, setupPath, repository, releaseSelector, assetName, strings.TrimRight(setup.SourceEndpoint, "/")+"/api/v1")
}

func fetchGiteaAt(ctx context.Context, setupPath, repository, releaseSelector, assetName, apiBase string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	if setup.SourceSHA256 == "" {
		return "", errors.New("setup: source.sha256 is required for gitea-release")
	}
	token := ""
	if setup.SourceTokenRef != "" {
		var exists bool
		token, exists, err = setupstore.SecretGet(setupPath, setup.SourceTokenRef)
		if err != nil {
			return "", err
		}
		if !exists || token == "" {
			return "", errors.New("source: Gitea token secret is not configured")
		}
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || assetName == "" {
		return "", errors.New("source: invalid Gitea repository or asset")
	}
	releaseSelector = strings.TrimSpace(releaseSelector)
	if releaseSelector == "" {
		releaseSelector = "latest"
	}
	endpoint := strings.TrimRight(apiBase, "/") + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases/"
	if releaseSelector == "latest" {
		endpoint += "latest"
	} else {
		endpoint += "tags/" + url.PathEscape(releaseSelector)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("source: create Gitea request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "deploy-agent")
	if token != "" {
		request.Header.Set("Authorization", "token "+token)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("source: Gitea release request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("source: Gitea release returned HTTP %d", response.StatusCode)
	}
	var release giteaRelease
	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return "", errors.New("source: invalid Gitea release response")
	}
	if release.Draft || release.Prerelease {
		return "", errors.New("source: Gitea release is draft or prerelease")
	}
	for _, asset := range release.Assets {
		if asset.Name != assetName {
			continue
		}
		if asset.Digest != "" && !strings.EqualFold(asset.Digest, "sha256:"+setup.SourceSHA256) {
			return "", errors.New("source: Gitea asset digest does not match setup.sha256")
		}
		if asset.BrowserDownloadURL == "" {
			return "", errors.New("source: Gitea release asset has no download URL")
		}
		return fetch(ctx, setupPath, asset.BrowserDownloadURL, true, "Authorization", "token "+token)
	}
	return "", fmt.Errorf("source: Gitea release asset %q not found", assetName)
}
