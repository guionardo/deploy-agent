package release

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/setupstore"
)

// FetchBitbucketDownload downloads one exact Bitbucket repository download.
func FetchBitbucketDownload(ctx context.Context, setupPath, repository, assetName string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	return fetchBitbucketDownloadAt(ctx, setupPath, repository, assetName, strings.TrimRight(setup.SourceEndpoint, "/"))
}

// FetchBitbucketTag downloads one repository artifact at an explicit tag.
func FetchBitbucketTag(ctx context.Context, setupPath, repository, tag, assetPath string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	return fetchBitbucketTagAt(ctx, setupPath, repository, tag, assetPath, strings.TrimRight(setup.SourceEndpoint, "/"))
}

func fetchBitbucketTagAt(ctx context.Context, setupPath, repository, tag, assetPath, apiBase string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	if setup.SourceSHA256 == "" {
		return "", errors.New("setup: source.sha256 is required for bitbucket-tag")
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || tag == "" || !strings.HasPrefix(assetPath, "/") || assetPath == "/" {
		return "", errors.New("source: bitbucket-tag requires workspace/repository, tag, and an absolute asset path")
	}
	token := ""
	if setup.SourceTokenRef != "" {
		var exists bool
		token, exists, err = setupstore.SecretGet(setupPath, setup.SourceTokenRef)
		if err != nil {
			return "", err
		}
		if !exists || token == "" {
			return "", errors.New("source: Bitbucket token secret is not configured")
		}
	}
	path := strings.Trim(assetPath, "/")
	segments := strings.Split(path, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	endpoint := strings.TrimRight(apiBase, "/") + "/repositories/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/src/" + url.PathEscape(tag) + "/" + strings.Join(segments, "/")
	auth := ""
	if token != "" {
		auth = "Bearer " + token
	}
	return fetch(ctx, setupPath, endpoint, true, "Authorization", auth)
}

func fetchBitbucketDownloadAt(ctx context.Context, setupPath, repository, assetName, apiBase string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	if setup.SourceSHA256 == "" {
		return "", errors.New("setup: source.sha256 is required for bitbucket-download")
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || assetName == "" {
		return "", errors.New("source: bitbucket-download requires workspace/repository and an asset filename")
	}
	token := ""
	if setup.SourceTokenRef != "" {
		var exists bool
		token, exists, err = setupstore.SecretGet(setupPath, setup.SourceTokenRef)
		if err != nil {
			return "", err
		}
		if !exists || token == "" {
			return "", errors.New("source: Bitbucket token secret is not configured")
		}
	}
	endpoint := strings.TrimRight(apiBase, "/") + "/repositories/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/downloads/" + url.PathEscape(assetName)
	auth := ""
	if token != "" {
		auth = "Bearer " + token
	}
	return fetch(ctx, setupPath, endpoint, true, "Authorization", auth)
}
