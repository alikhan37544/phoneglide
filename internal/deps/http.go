package deps

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const userAgent = "PhoneGlide-Deps/1.1.2"

var errHTTPNotFound = errors.New("not found")

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

func (r *ghRelease) assetURL(name string) string {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.BrowserDownloadURL
		}
	}
	return ""
}

func (r *ghRelease) findAsset(match func(name string) bool) (ghAsset, bool) {
	for _, a := range r.Assets {
		if match(a.Name) {
			return a, true
		}
	}
	return ghAsset{}, false
}

func secureHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing insecure redirect to %s", req.URL.Scheme)
			}
			host := strings.ToLower(req.URL.Hostname())
			allowed := host == "github.com" || host == "api.github.com" || host == "dl.google.com" ||
				host == "pypi.org" || host == "files.pythonhosted.org" || host == "astral.sh" ||
				strings.HasSuffix(host, ".githubusercontent.com") || strings.HasSuffix(host, ".astral.sh")
			if !allowed {
				return fmt.Errorf("refusing redirect to untrusted host %s", host)
			}
			return nil
		},
	}
}

func fetchLatestRelease(ctx context.Context, repo string) (*ghRelease, error) {
	url := "https://api.github.com/repos/" + repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	client := secureHTTPClient(25 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GitHub API %s returned %s", repo, resp.Status)
	}
	var rel ghRelease
	if err := json.Unmarshal(data, &rel); err != nil {
		return nil, fmt.Errorf("decode %s release: %w", repo, err)
	}
	if len(rel.Assets) == 0 {
		return nil, fmt.Errorf("release %s has no downloadable assets", repo)
	}
	return &rel, nil
}

func fetchText(ctx context.Context, url string, max int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	client := secureHTTPClient(30 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", errHTTPNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("GET %s returned %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func downloadFile(ctx context.Context, url, dest string, onProgress func(downloaded, total int64)) (int64, error) {
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		return 0, errors.New("refusing non-HTTPS download")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	client := secureHTTPClient(15 * time.Minute)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return 0, fmt.Errorf("download %s failed (%s): %s", filepath.Base(dest), resp.Status, msg)
		}
		return 0, fmt.Errorf("download %s failed: %s", filepath.Base(dest), resp.Status)
	}
	f, err := os.Create(dest)
	if err != nil {
		return 0, err
	}
	cleanup := true
	defer func() {
		_ = f.Close()
		if cleanup {
			_ = os.Remove(dest)
		}
	}()

	total := resp.ContentLength
	if total < 0 {
		total = 0
	}
	var written int64
	buf := make([]byte, 32*1024)
	lastReport := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if written+int64(n) > 1<<30 {
				return 0, errors.New("download exceeds 1 GiB limit")
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return 0, werr
			}
			written += int64(n)
			now := time.Now()
			if onProgress != nil && (lastReport.IsZero() || now.Sub(lastReport) > 180*time.Millisecond) {
				lastReport = now
				onProgress(written, total)
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return 0, rerr
		}
	}
	if err := f.Sync(); err != nil {
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	cleanup = false
	if onProgress != nil {
		onProgress(written, total)
	}
	return written, nil
}

func checksumFor(content, filename string) string {
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 1 {
			if isHexSHA256(fields[0]) {
				return strings.ToLower(fields[0])
			}
			continue
		}
		target := strings.TrimPrefix(fields[len(fields)-1], "*")
		if target == filename || filepath.Base(target) == filename {
			hash := strings.ToLower(fields[0])
			if isHexSHA256(hash) {
				return hash
			}
		}
	}
	return ""
}

func isHexSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func verifySHA256(path, expected string) error {
	if expected == "" {
		return errors.New("missing expected SHA-256 checksum")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, expected) {
		return fmt.Errorf("checksum mismatch for %s: got %s, expected %s", filepath.Base(path), got, expected)
	}
	return nil
}

func expectedChecksum(ctx context.Context, url, filename string) (string, error) {
	if strings.TrimSpace(url) == "" {
		return "", errors.New("checksum URL is empty")
	}
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		return "", fmt.Errorf("refusing non-HTTPS checksum URL %s", url)
	}
	text, err := fetchText(ctx, url, 1<<20)
	if err != nil {
		if errors.Is(err, errHTTPNotFound) {
			return "", fmt.Errorf("checksum file not found for %s: %w", filename, err)
		}
		return "", err
	}
	hash := checksumFor(text, filename)
	if hash == "" {
		return "", fmt.Errorf("checksum file did not contain an entry for %s", filename)
	}
	return hash, nil
}
