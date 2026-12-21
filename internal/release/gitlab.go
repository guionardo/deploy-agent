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

type gitlabRelease struct {
	TagName string `json:"tag_name"`
	Assets  struct {
		Links []struct {
			Name           string `json:"name"`
			URL            string `json:"url"`
			DirectAssetURL string `json:"direct_asset_url"`
		} `json:"links"`
	} `json:"assets"`
}

func FetchGitLab(ctx context.Context, setupPath, repository, releaseSelector, assetName string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	return fetchGitLabAt(ctx, setupPath, repository, releaseSelector, assetName, strings.TrimRight(setup.SourceEndpoint, "/")+"/api/v4")
}

func fetchGitLabAt(ctx context.Context, setupPath, repository, releaseSelector, assetName, apiBase string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	if setup.SourceSHA256 == "" {
		return "", errors.New("setup: source.sha256 is required for gitlab-release")
	}
	token := ""
	if setup.SourceTokenRef != "" {
		var exists bool
		token, exists, err = setupstore.SecretGet(setupPath, setup.SourceTokenRef)
		if err != nil {
			return "", err
		}
		if !exists || token == "" {
			return "", errors.New("source: GitLab token secret is not configured")
		}
	}
	if repository == "" || assetName == "" {
		return "", errors.New("source: invalid GitLab repository or asset")
	}
	project := url.PathEscape(repository)
	releaseSelector = strings.TrimSpace(releaseSelector)
	if releaseSelector == "" {
		releaseSelector = "latest"
	}
	endpoint := strings.TrimRight(apiBase, "/") + "/projects/" + project + "/releases/"
	if releaseSelector == "latest" {
		endpoint += "permalink/latest"
	} else {
		endpoint += url.PathEscape(releaseSelector)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("source: create GitLab request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "deploy-agent")
	if token != "" {
		request.Header.Set("PRIVATE-TOKEN", token)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("source: GitLab release request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("source: GitLab release returned HTTP %d", response.StatusCode)
	}
	var release gitlabRelease
	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return "", errors.New("source: invalid GitLab release response")
	}
	for _, asset := range release.Assets.Links {
		if asset.Name != assetName {
			continue
		}
		assetURL := asset.DirectAssetURL
		if assetURL == "" {
			assetURL = asset.URL
		}
		if assetURL == "" {
			return "", errors.New("source: GitLab release asset has no download URL")
		}
		return fetch(ctx, setupPath, assetURL, true, "PRIVATE-TOKEN", token)
	}
	return "", fmt.Errorf("source: GitLab release asset %q not found", assetName)
}
