package release

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxDownloadBytes = 512 << 20

// Fetch downloads one operator-authorized artifact and passes it through the
// existing digest-verified staging path.
func Fetch(ctx context.Context, setupPath, sourceURL string) (string, error) {
	return fetch(ctx, setupPath, sourceURL, false, "", "")
}

func fetch(ctx context.Context, setupPath, sourceURL string, allowReleaseRedirect bool, authHeader, token string) (string, error) {
	parsed, err := url.Parse(sourceURL)
	if err != nil || parsed.User != nil || parsed.Host == "" || parsed.Path == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("source: url must be an absolute HTTP(S) URL without credentials")
	}
	if parsed.Scheme == "http" && !loopback(parsed.Hostname()) {
		return "", errors.New("source: remote url must use HTTPS")
	}
	temporary, err := os.CreateTemp(filepath.Dir(setupPath), ".deploy-agent-download-*")
	if err != nil {
		return "", fmt.Errorf("source: create temporary artifact: %w", err)
	}
	name := temporary.Name()
	defer os.Remove(name)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("source: create request: %w", err)
	}
	if authHeader != "" && token != "" {
		request.Header.Set(authHeader, token)
	}
	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if !allowReleaseRedirect || len(via) > 1 {
				return http.ErrUseLastResponse
			}
			if next.URL.Scheme == "http" && !loopback(next.URL.Hostname()) {
				return errors.New("source: release redirect must use HTTPS")
			}
			if next.URL.Host != parsed.Host && authHeader != "PRIVATE-TOKEN" && !strings.HasPrefix(token, "token ") && !strings.HasPrefix(token, "Bearer ") && !githubDownloadHost(next.URL.Hostname()) {
				return errors.New("source: release redirect target is not an approved download host")
			}
			if next.URL.Host != parsed.Host {
				next.Header.Del("Authorization")
			}
			return nil
		},
	}
	response, err := client.Do(request)
	if err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("source: download artifact: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_ = temporary.Close()
		return "", fmt.Errorf("source: download returned HTTP %d", response.StatusCode)
	}
	if response.ContentLength > maxDownloadBytes {
		_ = temporary.Close()
		return "", errors.New("source: artifact exceeds the 512 MiB limit")
	}
	written, err := io.Copy(temporary, io.LimitReader(response.Body, maxDownloadBytes+1))
	if err == nil && written > maxDownloadBytes {
		err = errors.New("source: artifact exceeds the 512 MiB limit")
	}
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return Check(setupPath, name)
}

func githubDownloadHost(host string) bool {
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
