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

// FetchAzureGitTag downloads one Azure Repos item at an explicit tag.
func FetchAzureGitTag(ctx context.Context, setupPath, repository, tag, assetPath string) (string, error) {
	setup, err := config.LoadSetupConfig(setupPath)
	if err != nil {
		return "", err
	}
	parts := strings.Split(repository, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" || tag == "" || assetPath == "" || !strings.HasPrefix(assetPath, "/") {
		return "", errors.New("source: azure-git-tag requires organization/project/repository, tag, and absolute asset path")
	}
	token := ""
	if setup.SourceTokenRef != "" {
		var exists bool
		token, exists, err = setupstore.SecretGet(setupPath, setup.SourceTokenRef)
		if err != nil {
			return "", err
		}
		if !exists || token == "" {
			return "", errors.New("source: Azure DevOps token secret is not configured")
		}
	}
	query := url.Values{}
	query.Set("path", assetPath)
	query.Set("download", "true")
	query.Set("versionDescriptor.version", tag)
	query.Set("versionDescriptor.versionType", "tag")
	query.Set("api-version", "7.1")
	endpoint := strings.TrimRight(setup.SourceEndpoint, "/") + "/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/_apis/git/repositories/" + url.PathEscape(parts[2]) + "/items?" + query.Encode()
	auth := ""
	if token != "" {
		auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+token))
	}
	return fetch(ctx, setupPath, endpoint, false, "Authorization", auth)
}
