package downloader

import (
	"archive/zip"
	"chomikuj-torznab/internal/chomikuj"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Config struct {
	OutputDir        string
	ArchiveDir       string
	FailedDir        string
	TempDir          string
	Concurrency      int
	MaxRetries       int
	AttemptTimeout   time.Duration
	ProgressInterval time.Duration
	UserAgent        string
	ExtractArchives  bool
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
	if config.ArchiveDir == "" {
		config.ArchiveDir = filepath.Clean(filepath.Join(config.OutputDir, "..", "archives"))
	}
	if config.FailedDir == "" {
		config.FailedDir = filepath.Clean(filepath.Join(config.OutputDir, "..", "failed"))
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
	if m.config.ExtractArchives && isSupportedArchive(finalPath) {
		extractDir, stagingDir, err := m.reserveExtractionDirs(job)
		if err != nil {
			return "", err
		}
		if err := m.extractArchive(ctx, finalPath, stagingDir); err != nil {
			_ = os.RemoveAll(stagingDir)
			_ = m.moveArchive(finalPath, m.config.FailedDir)
			return "", err
		}
		if err := os.Rename(stagingDir, extractDir); err != nil {
			_ = os.RemoveAll(stagingDir)
			_ = m.moveArchive(finalPath, m.config.FailedDir)
			return "", err
		}
		if err := m.moveArchive(finalPath, m.config.ArchiveDir); err != nil {
			return "", err
		}
		return extractDir, nil
	}
	return finalPath, nil
}

func isSupportedArchive(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip", ".rar", ".7z":
		return true
	default:
		return false
	}
}

func archiveReleaseBase(title string) string {
	name := safeFilename(title)
	ext := filepath.Ext(name)
	if isSupportedArchive(name) {
		name = strings.TrimSuffix(name, ext)
	}
	return safeFilename(name)
}

func (m *Manager) reserveExtractionDirs(job Job) (string, string, error) {
	base := archiveReleaseBase(job.Title)
	if base == "" {
		base = shortJobID(job.ID)
	}
	if err := os.MkdirAll(m.config.OutputDir, 0o755); err != nil {
		return "", "", err
	}
	var extractDir string
	for i := 0; ; i++ {
		name := base
		if i == 1 {
			name = base + "-" + shortJobID(job.ID)
		} else if i > 1 {
			name = fmt.Sprintf("%s-%s-%d", base, shortJobID(job.ID), i)
		}
		candidate := filepath.Join(m.config.OutputDir, name)
		err := os.Mkdir(candidate, 0o755)
		if err == nil {
			extractDir = candidate
			break
		}
		if !os.IsExist(err) {
			return "", "", err
		}
	}
	if err := os.Remove(extractDir); err != nil {
		return "", "", err
	}
	stagingDir := filepath.Join(m.config.TempDir, "extract-staging-"+shortJobID(job.ID))
	_ = os.RemoveAll(stagingDir)
	return extractDir, stagingDir, nil
}

func (m *Manager) extractArchive(ctx context.Context, archivePath, destDir string) error {
	if strings.EqualFold(filepath.Ext(archivePath), ".zip") {
		m.log("extracting zip archive path=%q dest=%q", archivePath, destDir)
		return extractZip(archivePath, destDir)
	}
	cmd, err := extractionCommand(ctx, archivePath, destDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	m.log("extracting archive path=%q dest=%q command=%q", archivePath, destDir, strings.Join(cmd.Args, " "))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("extract archive: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (m *Manager) moveArchive(archivePath, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := uniquePath(dir, filepath.Base(archivePath))
	if err := os.Rename(archivePath, target); err != nil {
		return err
	}
	m.log("archive moved path=%q dest=%q", archivePath, target)
	return nil
}

func uniquePath(dir, filename string) string {
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	for i := 1; ; i++ {
		name := filename
		if i > 1 {
			name = fmt.Sprintf("%s-%d%s", base, i, ext)
		}
		candidate := filepath.Join(dir, name)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

func extractZip(archivePath, destDir string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	cleanDest, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cleanDest, 0o755); err != nil {
		return err
	}
	for _, file := range reader.File {
		if file.FileInfo().Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("zip contains unsupported symlink %q", file.Name)
		}
		if unsafeZipPath(file.Name) {
			return fmt.Errorf("zip contains unsafe path %q", file.Name)
		}
		target := filepath.Join(cleanDest, file.Name)
		absTarget, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		if absTarget != cleanDest && !strings.HasPrefix(absTarget, cleanDest+string(os.PathSeparator)) {
			return fmt.Errorf("zip path escapes destination %q", file.Name)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(absTarget, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(absTarget), 0o755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(absTarget, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, file.FileInfo().Mode().Perm())
		if err != nil {
			src.Close()
			return err
		}
		_, copyErr := io.Copy(dst, src)
		closeSrcErr := src.Close()
		closeDstErr := dst.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeSrcErr != nil {
			return closeSrcErr
		}
		if closeDstErr != nil {
			return closeDstErr
		}
	}
	return nil
}

func unsafeZipPath(name string) bool {
	if filepath.IsAbs(name) {
		return true
	}
	for _, part := range strings.Split(filepath.Clean(name), string(os.PathSeparator)) {
		if part == ".." {
			return true
		}
	}
	return false
}

func extractionCommand(ctx context.Context, archivePath, destDir string) (*exec.Cmd, error) {
	switch strings.ToLower(filepath.Ext(archivePath)) {
	case ".zip":
		return nil, fmt.Errorf("zip extraction is handled internally")
	case ".rar":
		if path, err := exec.LookPath("unrar"); err == nil {
			return exec.CommandContext(ctx, path, "x", "-o+", archivePath, destDir+string(os.PathSeparator)), nil
		}
		if path, err := exec.LookPath("7z"); err == nil {
			return exec.CommandContext(ctx, path, "x", "-y", "-o"+destDir, archivePath), nil
		}
		return nil, fmt.Errorf("extract rar requires 'unrar' or '7z' command in PATH")
	case ".7z":
		path, err := exec.LookPath("7z")
		if err != nil {
			return nil, fmt.Errorf("extract 7z requires '7z' command in PATH")
		}
		return exec.CommandContext(ctx, path, "x", "-y", "-o"+destDir, archivePath), nil
	default:
		return nil, fmt.Errorf("unsupported archive type: %s", filepath.Ext(archivePath))
	}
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
	suffix := shortJobID(job.ID)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	return strings.Trim(base+"-"+suffix+ext, " .-")
}

func shortJobID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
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
