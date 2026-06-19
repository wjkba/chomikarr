package downloader

import (
	"archive/zip"
	"bytes"
	"chomikuj-torznab/internal/chomikuj"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeResolver struct {
	sourceURL string
	directURL string
}

func (f *fakeResolver) ResolveDownloadURL(_ context.Context, fileURL string) (chomikuj.DirectDownload, error) {
	f.sourceURL = fileURL
	return chomikuj.DirectDownload{URL: f.directURL, Status: "OK"}, nil
}

func TestManagerDownloadsToOutputDir(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != "test-agent" {
			t.Fatalf("expected user agent, got %q", got)
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("movie-bytes"))
	}))
	defer server.Close()

	outputDir := t.TempDir()
	tempDir := t.TempDir()
	resolver := &fakeResolver{directURL: server.URL + "/file"}
	manager := NewManagerWithResolver(Config{OutputDir: outputDir, TempDir: tempDir, Concurrency: 1, MaxRetries: 1, UserAgent: "test-agent"}, nil, resolver)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)

	if err := manager.Enqueue(ctx, Job{ID: "job1", Title: "Film 2024.mp4", SourceURL: "https://chomikuj.pl/file,123.mp4(video)", Size: 10}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	snapshot := waitForStatus(t, manager, "job1", StatusCompleted)

	if resolver.sourceURL != "https://chomikuj.pl/file,123.mp4(video)" {
		t.Fatalf("expected resolver source URL, got %q", resolver.sourceURL)
	}
	if snapshot.OutputPath != filepath.Join(outputDir, "Film 2024-job1.mp4") {
		t.Fatalf("unexpected output path: %q", snapshot.OutputPath)
	}
	data, err := os.ReadFile(snapshot.OutputPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if string(data) != "movie-bytes" {
		t.Fatalf("unexpected output data: %q", data)
	}
	partials, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(partials) != 0 {
		t.Fatalf("expected no temp files after atomic rename, got %d", len(partials))
	}
}

func TestManagerRejectsHTMLDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>login</html>"))
	}))
	defer server.Close()

	manager := NewManager(Config{OutputDir: t.TempDir(), TempDir: t.TempDir(), Concurrency: 1, MaxRetries: 1}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)

	if err := manager.Enqueue(ctx, Job{ID: "job1", Title: "Film.mp4", DirectURL: server.URL}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	snapshot := waitForStatus(t, manager, "job1", StatusFailed)
	if !strings.Contains(snapshot.Error, "html") {
		t.Fatalf("expected html error, got %#v", snapshot)
	}
}

func TestArchiveReleaseBaseStripsOnlyExtensionAndPreservesDescriptors(t *testing.T) {
	if got := archiveReleaseBase("Artist - Album [FLAC].zip"); got != "Artist - Album [FLAC]" {
		t.Fatalf("unexpected archive release base %q", got)
	}
}

func TestExtractionCommandReportsMissingRARTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := extractionCommand(context.Background(), filepath.Join(t.TempDir(), "album.rar"), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "unrar") {
		t.Fatalf("expected missing unrar error, got %v", err)
	}
}

func TestExtractZipRejectsPathTraversal(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "bad.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(file)
	w, err := zw.Create("../evil.txt")
	if err != nil {
		t.Fatalf("zip entry: %v", err)
	}
	_, _ = w.Write([]byte("evil"))
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
	if err := extractZip(archivePath, t.TempDir()); err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("expected unsafe path error, got %v", err)
	}
}

func TestExtractZipRejectsSymlink(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "symlink.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(file)
	header := &zip.FileHeader{Name: "link"}
	header.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(header)
	if err != nil {
		t.Fatalf("zip symlink entry: %v", err)
	}
	_, _ = w.Write([]byte("target"))
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
	if err := extractZip(archivePath, t.TempDir()); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error, got %v", err)
	}
}

func TestManagerExtractsZipToUniqueDirAndMovesArchive(t *testing.T) {
	zipBytes := makeTestZip(t, "song.mp3", "audio")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipBytes)
	}))
	defer server.Close()
	outputDir := t.TempDir()
	archiveDir := t.TempDir()
	failedDir := t.TempDir()
	manager := NewManager(Config{OutputDir: outputDir, ArchiveDir: archiveDir, FailedDir: failedDir, TempDir: t.TempDir(), Concurrency: 1, MaxRetries: 1, ExtractArchives: true}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)
	if err := manager.Enqueue(ctx, Job{ID: "abc123", Title: "Artist Album.zip", DirectURL: server.URL}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	snapshot := waitForStatus(t, manager, "abc123", StatusCompleted)
	if snapshot.OutputPath != filepath.Join(outputDir, "Artist Album") {
		t.Fatalf("unexpected output path %q", snapshot.OutputPath)
	}
	if _, err := os.Stat(filepath.Join(snapshot.OutputPath, "song.mp3")); err != nil {
		t.Fatalf("expected extracted file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(archiveDir, "Artist Album-abc123.zip")); err != nil {
		t.Fatalf("expected moved archive: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "_archives")); !os.IsNotExist(err) {
		t.Fatalf("_archives should not be created under output, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Artist Album-abc123.zip")); !os.IsNotExist(err) {
		t.Fatalf("archive should not remain in output root, stat err=%v", err)
	}
}

func TestManagerMovesFailedExtractionOutsideOutput(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "bad.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(file)
	w, err := zw.Create("../evil.txt")
	if err != nil {
		t.Fatalf("zip entry: %v", err)
	}
	_, _ = w.Write([]byte("evil"))
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
	data, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(data) }))
	defer server.Close()
	outputDir := t.TempDir()
	failedDir := t.TempDir()
	manager := NewManager(Config{OutputDir: outputDir, ArchiveDir: t.TempDir(), FailedDir: failedDir, TempDir: t.TempDir(), Concurrency: 1, MaxRetries: 1, ExtractArchives: true}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)
	if err := manager.Enqueue(ctx, Job{ID: "bad123", Title: "Artist Album.zip", DirectURL: server.URL}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	_ = waitForStatus(t, manager, "bad123", StatusFailed)
	if _, err := os.Stat(filepath.Join(failedDir, "Artist Album-bad123.zip")); err != nil {
		t.Fatalf("expected failed archive: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "_failed")); !os.IsNotExist(err) {
		t.Fatalf("_failed should not be under output: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Artist Album")); !os.IsNotExist(err) {
		t.Fatalf("partial output dir should not exist: %v", err)
	}
}

func TestManagerExtractionCollisionUsesShortJobID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(makeTestZip(t, "song.mp3", "audio")) }))
	defer server.Close()
	outputDir := t.TempDir()
	existing := filepath.Join(outputDir, "Artist Album")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatalf("mkdir existing: %v", err)
	}
	if err := os.WriteFile(filepath.Join(existing, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("write existing: %v", err)
	}
	manager := NewManager(Config{OutputDir: outputDir, ArchiveDir: t.TempDir(), FailedDir: t.TempDir(), TempDir: t.TempDir(), Concurrency: 1, MaxRetries: 1, ExtractArchives: true}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)
	if err := manager.Enqueue(ctx, Job{ID: "abcdef1234567890", Title: "Artist Album.zip", DirectURL: server.URL}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	snapshot := waitForStatus(t, manager, "abcdef1234567890", StatusCompleted)
	if snapshot.OutputPath != filepath.Join(outputDir, "Artist Album-abcdef123456") {
		t.Fatalf("unexpected output path %q", snapshot.OutputPath)
	}
	if data, err := os.ReadFile(filepath.Join(existing, "keep.txt")); err != nil || string(data) != "keep" {
		t.Fatalf("existing dir touched: %q %v", data, err)
	}
}

func TestMoveArchiveUsesUniqueDestination(t *testing.T) {
	outputDir := t.TempDir()
	archiveDir := t.TempDir()
	manager := NewManager(Config{OutputDir: outputDir, ArchiveDir: archiveDir, FailedDir: t.TempDir(), TempDir: t.TempDir()}, nil)
	if err := os.WriteFile(filepath.Join(archiveDir, "Album.zip"), []byte("existing"), 0o644); err != nil {
		t.Fatalf("write existing: %v", err)
	}
	source := filepath.Join(outputDir, "Album.zip")
	if err := os.WriteFile(source, []byte("new"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := manager.moveArchive(source, archiveDir); err != nil {
		t.Fatalf("move archive: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(archiveDir, "Album.zip")); string(data) != "existing" {
		t.Fatalf("overwrote existing archive")
	}
	if data, err := os.ReadFile(filepath.Join(archiveDir, "Album-2.zip")); err != nil || string(data) != "new" {
		t.Fatalf("expected unique archive: %q %v", data, err)
	}
}

func makeTestZip(t *testing.T, name, content string) []byte {
	t.Helper()
	buffer := &bytes.Buffer{}
	zw := zip.NewWriter(buffer)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatalf("zip entry: %v", err)
	}
	_, _ = w.Write([]byte(content))
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buffer.Bytes()
}

func waitForStatus(t *testing.T, manager *Manager, id string, status Status) Snapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snapshot, ok := manager.Get(id)
		if ok && snapshot.Status == status {
			return snapshot
		}
		time.Sleep(10 * time.Millisecond)
	}
	snapshot, _ := manager.Get(id)
	t.Fatalf("timed out waiting for %s, last snapshot: %#v", status, snapshot)
	return Snapshot{}
}
