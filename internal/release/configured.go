package release

import (
	"context"
	"errors"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

// ReconcileConfigured keeps a verified staged digest and acquires it only
// when the setup-local pin is not staged yet.
func ReconcileConfigured(ctx context.Context, setupPath string) (string, error) {
	state, err := Check(setupPath, "")
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(state, "staged ") {
		return state, nil
	}
	return FetchConfigured(ctx, setupPath)
}

// FetchConfigured acquires the artifact selected by setup.toml.
func FetchConfigured(ctx context.Context, setupPath string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	switch setup.SourceProvider {
	case "github-release":
		return FetchGitHub(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset)
	case "gitlab-release":
		return FetchGitLab(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset)
	case "gitea-release":
		return FetchGitea(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset)
	case "bitbucket-download":
		return FetchBitbucketDownload(ctx, setupPath, setup.SourceRepo, setup.SourceAsset)
	case "bitbucket-tag":
		return FetchBitbucketTag(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset)
	case "azure-git-tag":
		return FetchAzureGitTag(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset)
	case "azure-artifact":
		return FetchAzureArtifact(ctx, setupPath, setup.SourceRepo, setup.SourceRelease, setup.SourceAsset)
	case "http":
		return Fetch(ctx, setupPath, setup.SourceURL)
	default:
		return "", errors.New("source: unsupported configured provider")
	}
}
