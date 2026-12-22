package release

import (
	"context"
	"encoding/hex"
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

// DiscoveryStatus describes the outcome of observing a configured source.
type DiscoveryStatus string

const (
	DiscoveryNew         DiscoveryStatus = "new"
	DiscoveryChanged     DiscoveryStatus = "changed"
	DiscoveryUnchanged   DiscoveryStatus = "unchanged"
	DiscoveryUnavailable DiscoveryStatus = "unavailable"
	DiscoveryInvalid     DiscoveryStatus = "invalid"
)

// DiscoveryResult contains the persisted candidate and its relation to the
// previously observed candidate.
type DiscoveryResult struct {
	Candidate Candidate
	Status    DiscoveryStatus
}

type discoveryError struct {
	status DiscoveryStatus
	err    error
}

func (e *discoveryError) Error() string { return e.err.Error() }
func (e *discoveryError) Unwrap() error { return e.err }

// DiscoveryStatusFromError classifies a failed discovery without exposing
// credentials or response bodies.
func DiscoveryStatusFromError(err error) DiscoveryStatus {
	var discoveryErr *discoveryError
	if errors.As(err, &discoveryErr) {
		return discoveryErr.status
	}
	return DiscoveryInvalid
}

// DiscoverConfigured observes and persists a candidate without downloading,
// preparing, or activating an artifact.
func DiscoverConfigured(ctx context.Context, setupPath string) (Candidate, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return Candidate{}, err
	}
	switch setup.SourceProvider {
	case "github-release":
		return discoverGitHubAt(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset, "https://api.github.com")
	case "gitlab-release":
		return discoverGitLabAt(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset, strings.TrimRight(setup.SourceEndpoint, "/")+"/api/v4")
	case "gitea-release":
		return discoverGiteaAt(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset, strings.TrimRight(setup.SourceEndpoint, "/")+"/api/v1")
	default:
		return Candidate{}, errors.New("source: discovery is not supported for this provider")
	}
}

// DiscoverConfiguredWithStatus observes a source and compares it with the
// previously persisted candidate identity.
func DiscoverConfiguredWithStatus(ctx context.Context, setupPath string) (DiscoveryResult, error) {
	previous, previousErr := LoadCandidate(setupPath)
	candidate, err := DiscoverConfigured(ctx, setupPath)
	if err != nil {
		return DiscoveryResult{Status: DiscoveryStatusFromError(err)}, err
	}
	status := DiscoveryNew
	if previousErr == nil {
		previousID, previousIDErr := previous.ID()
		candidateID, candidateIDErr := candidate.ID()
		if previousIDErr == nil && candidateIDErr == nil {
			status = DiscoveryChanged
			if previousID == candidateID {
				status = DiscoveryUnchanged
			}
		}
	}
	return DiscoveryResult{Candidate: candidate, Status: status}, nil
}

type discoveredGitHubRelease struct {
	Draft      bool                    `json:"draft"`
	Prerelease bool                    `json:"prerelease"`
	TagName    string                  `json:"tag_name"`
	Assets     []discoveredGitHubAsset `json:"assets"`
}

type discoveredGitHubAsset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

func discoverGitHubAt(ctx context.Context, setupPath, repository, selector, assetName, apiBase string) (Candidate, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return Candidate{}, err
	}
	token, err := sourceToken(setupPath, setup.SourceTokenRef, "GitHub")
	if err != nil {
		return Candidate{}, err
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || assetName == "" {
		return Candidate{}, errors.New("source: invalid GitHub repository or asset")
	}
	selector = defaultSelector(selector)
	endpoint := strings.TrimRight(apiBase, "/") + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases/latest"
	if selector != "latest" {
		endpoint = strings.TrimRight(apiBase, "/") + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases/tags/" + url.PathEscape(selector)
	}
	var remote discoveredGitHubRelease
	if err := getDiscoveryJSON(ctx, endpoint, "Authorization", bearer(token), &remote); err != nil {
		return Candidate{}, fmt.Errorf("source: discover GitHub release: %w", err)
	}
	if remote.Draft || remote.Prerelease {
		return Candidate{}, errors.New("source: GitHub release is draft or prerelease")
	}
	for _, asset := range remote.Assets {
		if asset.Name != assetName {
			continue
		}
		digest, err := normalizeDigest(asset.Digest)
		if err != nil {
			return Candidate{}, err
		}
		return saveDiscoveredCandidate(setupPath, Candidate{Version: candidateSchemaVersion, Provider: "github-release", Repository: repository, Selector: selector, Asset: assetName, Release: remote.TagName, Digest: digest, ObservedAt: time.Now().UTC()})
	}
	return Candidate{}, fmt.Errorf("source: GitHub release asset %q not found", assetName)
}

type discoveredGitLabRelease struct {
	TagName string `json:"tag_name"`
	Assets  struct {
		Links []struct {
			Name string `json:"name"`
		} `json:"links"`
	} `json:"assets"`
}

func discoverGitLabAt(ctx context.Context, setupPath, repository, selector, assetName, apiBase string) (Candidate, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return Candidate{}, err
	}
	token, err := sourceToken(setupPath, setup.SourceTokenRef, "GitLab")
	if err != nil {
		return Candidate{}, err
	}
	if repository == "" || assetName == "" {
		return Candidate{}, errors.New("source: invalid GitLab repository or asset")
	}
	selector = defaultSelector(selector)
	endpoint := strings.TrimRight(apiBase, "/") + "/projects/" + url.PathEscape(repository) + "/releases/"
	if selector == "latest" {
		endpoint += "permalink/latest"
	} else {
		endpoint += url.PathEscape(selector)
	}
	var remote discoveredGitLabRelease
	if err := getDiscoveryJSON(ctx, endpoint, "PRIVATE-TOKEN", token, &remote); err != nil {
		return Candidate{}, fmt.Errorf("source: discover GitLab release: %w", err)
	}
	for _, asset := range remote.Assets.Links {
		if asset.Name == assetName {
			return saveDiscoveredCandidate(setupPath, Candidate{Version: candidateSchemaVersion, Provider: "gitlab-release", Repository: repository, Selector: selector, Asset: assetName, Release: remote.TagName, ObservedAt: time.Now().UTC()})
		}
	}
	return Candidate{}, fmt.Errorf("source: GitLab release asset %q not found", assetName)
}

type discoveredGiteaRelease struct {
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	TagName    string `json:"tag_name"`
	Assets     []struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func discoverGiteaAt(ctx context.Context, setupPath, repository, selector, assetName, apiBase string) (Candidate, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return Candidate{}, err
	}
	token, err := sourceToken(setupPath, setup.SourceTokenRef, "Gitea")
	if err != nil {
		return Candidate{}, err
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || assetName == "" {
		return Candidate{}, errors.New("source: invalid Gitea repository or asset")
	}
	selector = defaultSelector(selector)
	endpoint := strings.TrimRight(apiBase, "/") + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases/"
	if selector == "latest" {
		endpoint += "latest"
	} else {
		endpoint += "tags/" + url.PathEscape(selector)
	}
	var remote discoveredGiteaRelease
	if err := getDiscoveryJSON(ctx, endpoint, "Authorization", "token "+token, &remote); err != nil {
		return Candidate{}, fmt.Errorf("source: discover Gitea release: %w", err)
	}
	if remote.Draft || remote.Prerelease {
		return Candidate{}, errors.New("source: Gitea release is draft or prerelease")
	}
	for _, asset := range remote.Assets {
		if asset.Name != assetName {
			continue
		}
		digest, err := normalizeDigest(asset.Digest)
		if err != nil {
			return Candidate{}, err
		}
		return saveDiscoveredCandidate(setupPath, Candidate{Version: candidateSchemaVersion, Provider: "gitea-release", Repository: repository, Selector: selector, Asset: assetName, Release: remote.TagName, Digest: digest, ObservedAt: time.Now().UTC()})
	}
	return Candidate{}, fmt.Errorf("source: Gitea release asset %q not found", assetName)
}

func saveDiscoveredCandidate(setupPath string, candidate Candidate) (Candidate, error) {
	if err := SaveCandidate(setupPath, candidate); err != nil {
		return Candidate{}, err
	}
	return candidate, nil
}

func sourceToken(setupPath, reference, provider string) (string, error) {
	if reference == "" {
		return "", nil
	}
	token, exists, err := setupstore.SecretGet(setupPath, reference)
	if err != nil {
		return "", err
	}
	if !exists || token == "" {
		return "", fmt.Errorf("source: %s token secret is not configured", provider)
	}
	return token, nil
}

func getDiscoveryJSON(ctx context.Context, endpoint, header, value string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "deploy-agent")
	if value != "" {
		request.Header.Set(header, value)
	}
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		return &discoveryError{status: DiscoveryUnavailable, err: fmt.Errorf("request: %w", err)}
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return &discoveryError{status: DiscoveryUnavailable, err: fmt.Errorf("request returned HTTP %d", response.StatusCode)}
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return &discoveryError{status: DiscoveryInvalid, err: errors.New("invalid release response")}
	}
	return nil
}

func defaultSelector(selector string) string {
	if strings.TrimSpace(selector) == "" {
		return "latest"
	}
	return strings.TrimSpace(selector)
}

func bearer(token string) string {
	if token == "" {
		return ""
	}
	return "Bearer " + token
}

func normalizeDigest(value string) (string, error) {
	value = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "sha256:")
	if value == "" {
		return "", nil
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return "", errors.New("source: release digest is not a SHA-256 value")
	}
	return value, nil
}
