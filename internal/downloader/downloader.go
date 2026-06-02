package downloader

import (
	"chomikuj-torznab/internal/chomikuj"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Config struct {
	OutputDir        string
	TempDir          string
	Concurrency      int
	MaxRetries       int
	AttemptTimeout   time.Duration
	ProgressInterval time.Duration
	UserAgent        string
}

type Job struct {
	ID        string
	Title     string
	SourceURL string
	DirectURL string
	Size      int64
}

type DownloadURLResolver interface {
	ResolveDownloadURL(ctx context.Context, fileURL string) (chomikuj.DirectDownload, error)
}

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

type Snapshot struct {
	Job        Job
	Status     Status
	OutputPath string
	Error      string
	Attempts   int
	UpdatedAt  time.Time
}

type Manager struct {
	config   Config
	client   *http.Client
	logger   *log.Logger
	resolver DownloadURLResolver
	queue    chan Job

	mu   sync.RWMutex
	jobs map[string]Snapshot
}

func NewManager(config Config, logger *log.Logger) *Manager {
	return NewManagerWithResolver(config, logger, nil)
}

func NewManagerWithResolver(config Config, logger *log.Logger, resolver DownloadURLResolver) *Manager {
	if config.Concurrency <= 0 {
		config.Concurrency = 1
	}
	if config.MaxRetries <= 0 {
		config.MaxRetries = 3
	}
	if config.UserAgent == "" {
		config.UserAgent = "android/3.61 (chomikarr; Google Pixel 6)"
	}
	if config.AttemptTimeout <= 0 {
		config.AttemptTimeout = 5 * time.Minute
	}
	if config.ProgressInterval <= 0 {
		config.ProgressInterval = 10 * time.Second
	}
	return &Manager{
		config:   config,
		client:   &http.Client{Timeout: 0},
		logger:   logger,
		resolver: resolver,
		queue:    make(chan Job, config.Concurrency*4),
		jobs:     make(map[string]Snapshot),
	}
}

func (m *Manager) Start(ctx context.Context) {
	for i := 0; i < m.config.Concurrency; i++ {
		go m.worker(ctx)
	}
}

func (m *Manager) Enqueue(ctx context.Context, job Job) error {
	if job.ID == "" {
		return fmt.Errorf("missing job id")
	}
	if job.DirectURL == "" && (job.SourceURL == "" || m.resolver == nil) {
		return fmt.Errorf("missing direct download url")
	}
	if m.isAlreadyQueued(job.ID) {
		return nil
	}
	m.setSnapshot(job, StatusQueued, "", "", 0)
	select {
	case m.queue <- job:
		return nil
	case <-ctx.Done():
		m.setSnapshot(job, StatusFailed, "", ctx.Err().Error(), 0)
		return ctx.Err()
	}
}

func (m *Manager) Get(id string) (Snapshot, bool) {
	m.mu.RLock()
	snapshot, ok := m.jobs[id]
	m.mu.RUnlock()
	return snapshot, ok
}

func (m *Manager) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-m.queue:
			m.runJob(ctx, job)
		}
	}
}

func (m *Manager) runJob(ctx context.Context, job Job) {
	var lastErr error
	for attempt := 1; attempt <= m.config.MaxRetries; attempt++ {
		m.setSnapshot(job, StatusRunning, "", "", attempt)
		attemptCtx, cancel := context.WithTimeout(ctx, m.config.AttemptTimeout)
		path, err := m.download(attemptCtx, job)
		cancel()
		if err == nil {
			m.setSnapshot(job, StatusCompleted, path, "", attempt)
			m.log("download completed id=%s path=%q", job.ID, path)
			return
		}
		lastErr = err
		m.log("download failed id=%s attempt=%d error=%v", job.ID, attempt, err)
		if ctx.Err() != nil {
			break
		}
	}
	m.setSnapshot(job, StatusFailed, "", lastErr.Error(), m.config.MaxRetries)
}

func (m *Manager) download(ctx context.Context, job Job) (string, error) {
	directURL := job.DirectURL
	if directURL == "" {
		direct, err := m.resolver.ResolveDownloadURL(ctx, job.SourceURL)
		if err != nil {
			return "", fmt.Errorf("resolve direct download url: %w", err)
		}
		directURL = direct.URL
		if directURL == "" {
			return "", fmt.Errorf("resolved empty direct download url")
		}
	}
	if err := os.MkdirAll(m.config.OutputDir, 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(m.config.TempDir, 0o755); err != nil {
		return "", err
	}
	filename := jobFilename(job)
	if filename == "" {
		filename = job.ID
	}
	finalPath := filepath.Join(m.config.OutputDir, filename)
	tmpPath := filepath.Join(m.config.TempDir, filename+".part")

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, directURL, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", m.config.UserAgent)

	response, err := m.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("download failed with status %d: %s", response.StatusCode, readSnippet(response.Body))
	}
	if strings.Contains(strings.ToLower(response.Header.Get("Content-Type")), "text/html") {
		return "", fmt.Errorf("download returned html instead of file: %s", readSnippet(response.Body))
	}

	file, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}
	copyErr := m.copyWithProgress(ctx, file, response.Body, job, response.ContentLength)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return "", closeErr
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return finalPath, nil
}

func (m *Manager) copyWithProgress(ctx context.Context, writer io.Writer, reader io.Reader, job Job, total int64) error {
	buffer := make([]byte, 256*1024)
	ticker := time.NewTicker(m.config.ProgressInterval)
	defer ticker.Stop()

	var downloaded int64
	lastLog := time.Now()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		read, readErr := reader.Read(buffer)
		if read > 0 {
			written, writeErr := writer.Write(buffer[:read])
			if writeErr != nil {
				return writeErr
			}
			if written != read {
				return io.ErrShortWrite
			}
			downloaded += int64(written)
		}

		select {
		case <-ticker.C:
			m.logProgress(job, downloaded, total, time.Since(lastLog))
			lastLog = time.Now()
		default:
		}

		if readErr == io.EOF {
			m.logProgress(job, downloaded, total, time.Since(lastLog))
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func (m *Manager) logProgress(job Job, downloaded, total int64, elapsed time.Duration) {
	if total > 0 {
		percent := float64(downloaded) / float64(total) * 100
		m.log("download progress id=%s downloaded=%s total=%s percent=%.1f", job.ID, formatBytes(downloaded), formatBytes(total), percent)
		return
	}
	m.log("download progress id=%s downloaded=%s total=unknown elapsed=%s", job.ID, formatBytes(downloaded), elapsed.Round(time.Second))
}

func (m *Manager) setSnapshot(job Job, status Status, outputPath, errText string, attempts int) {
	m.mu.Lock()
	m.jobs[job.ID] = Snapshot{Job: job, Status: status, OutputPath: outputPath, Error: errText, Attempts: attempts, UpdatedAt: time.Now().UTC()}
	m.mu.Unlock()
}

func (m *Manager) isAlreadyQueued(id string) bool {
	m.mu.RLock()
	snapshot, ok := m.jobs[id]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	return snapshot.Status == StatusQueued || snapshot.Status == StatusRunning || snapshot.Status == StatusCompleted
}

func (m *Manager) log(format string, args ...any) {
	if m.logger != nil {
		m.logger.Printf(format, args...)
	}
}

func safeFilename(value string) string {
	value = strings.TrimSpace(filepath.Base(value))
	value = regexp.MustCompile(`[\\/:*?"<>|]+`).ReplaceAllString(value, "-")
	value = regexp.MustCompile(`\s+`).ReplaceAllString(value, " ")
	value = strings.Trim(value, " .-")
	if len(value) > 180 {
		value = strings.Trim(value[:180], " .-")
	}
	return value
}

func jobFilename(job Job) string {
	name := safeFilename(job.Title)
	if name == "" {
		return ""
	}
	suffix := job.ID
	if len(suffix) > 12 {
		suffix = suffix[:12]
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	return strings.Trim(base+"-"+suffix+ext, " .-")
}

func readSnippet(reader io.Reader) string {
	data, err := io.ReadAll(io.LimitReader(reader, 512))
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

func formatBytes(value int64) string {
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%dB", value)
	}
	divisor := int64(unit)
	exponent := 0
	for value >= divisor*unit && exponent < 4 {
		divisor *= unit
		exponent++
	}
	return fmt.Sprintf("%.1f%cB", float64(value)/float64(divisor), "KMGTPE"[exponent])
}
