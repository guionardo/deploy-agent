package release

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/guionardo/deploy-agent/internal/setupstore"
)

// FetchAzureArtifact downloads an explicit NuGet package version from Azure Artifacts.
func FetchAzureArtifact(ctx context.Context, setupPath, repository, version, packageName string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" || version == "" || packageName == "" {
		return "", errors.New("source: azure-artifact requires organization/project/feed, version, and package name")
	}
	token := ""
	if setup.SourceTokenRef != "" {
		var exists bool
		token, exists, err = setupstore.SecretGet(setupPath, setup.SourceTokenRef)
		if err != nil {
			return "", err
		}
		if !exists || token == "" {
			return "", errors.New("source: Azure Artifacts token secret is not configured")
		}
	}
	query := url.Values{"api-version": {"7.1-preview.1"}}
	endpoint := strings.TrimRight(setup.SourceEndpoint, "/") + "/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/_apis/packaging/feeds/" + url.PathEscape(parts[2]) + "/nuget/packages/" + url.PathEscape(packageName) + "/versions/" + url.PathEscape(version) + "/content?" + query.Encode()
	auth := ""
	if token != "" {
		auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+token))
	}
	return fetch(ctx, setupPath, endpoint, false, "Authorization", auth)
}
