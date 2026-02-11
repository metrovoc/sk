package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/metrovoc/sk/internal/auth"
	"github.com/metrovoc/sk/internal/httpclient"
)

const progressThreshold = int64(1024 * 1024)

type Downloader struct {
	creds  auth.Credentials
	client *httpclient.Client
}

func NewDownloader(creds auth.Credentials) *Downloader {
	httpClient := &http.Client{
		Timeout: 0,
	}
	hc := httpclient.New(creds, httpClient)
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		host := strings.ToLower(req.URL.Hostname())
		if isSlackHost(host) {
			hc.AddAuthHeaders(req)
		} else {
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
		}
		return nil
	}

	return &Downloader{creds: creds, client: hc}
}

func (d *Downloader) Download(ctx context.Context, rawURL string, output string) (string, error) {
	if strings.TrimSpace(rawURL) == "" {
		return "", errors.New("url is required")
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	filename := filepath.Base(parsed.Path)
	if filename == "." || filename == "/" || filename == "" {
		filename = "download"
	}

	outPath, err := resolveOutputPath(output, filename)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := d.client.DoWithRetry(req, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		payload, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("download failed http %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return "", err
	}

	file, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	defer file.Close()

	var reader io.Reader = resp.Body
	contentLength := resp.ContentLength
	if contentLength >= progressThreshold {
		progress := newProgress(contentLength)
		defer progress.Stop()
		reader = io.TeeReader(resp.Body, progress)
	}

	if _, err := io.Copy(file, reader); err != nil {
		return "", err
	}

	return outPath, nil
}

func resolveOutputPath(output string, filename string) (string, error) {
	if output == "" {
		return filepath.Join(".", filename), nil
	}
	info, err := os.Stat(output)
	if err == nil && info.IsDir() {
		return filepath.Join(output, filename), nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if strings.HasSuffix(output, string(os.PathSeparator)) {
		return filepath.Join(output, filename), nil
	}
	return output, nil
}

func isSlackHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "slack.com" {
		return true
	}
	return strings.HasSuffix(host, ".slack.com")
}

type progressWriter struct {
	total    int64
	current  int64
	lastTick time.Time
	mu       sync.Mutex
	done     chan struct{}
}

func newProgress(total int64) *progressWriter {
	pw := &progressWriter{
		total: total,
		done:  make(chan struct{}),
	}
	go pw.loop()
	return pw
}

func (p *progressWriter) Write(buf []byte) (int, error) {
	n := len(buf)
	p.mu.Lock()
	p.current += int64(n)
	p.mu.Unlock()
	return n, nil
}

func (p *progressWriter) Stop() {
	close(p.done)
}

func (p *progressWriter) loop() {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			p.print(false)
		case <-p.done:
			p.print(true)
			return
		}
	}
}

func (p *progressWriter) print(final bool) {
	p.mu.Lock()
	current := p.current
	total := p.total
	p.mu.Unlock()

	if total <= 0 {
		return
	}
	if !final && time.Since(p.lastTick) < 200*time.Millisecond {
		return
	}
	p.lastTick = time.Now()

	percent := float64(current) / float64(total) * 100
	fmt.Fprintf(os.Stderr, "\r%.1f%% (%s/%s)", percent, formatBytes(current), formatBytes(total))
	if final {
		fmt.Fprintln(os.Stderr)
	}
}

func formatBytes(value int64) string {
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%dB", value)
	}
	div, exp := int64(unit), 0
	for n := value / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(value)/float64(div), "KMGTPE"[exp])
}
