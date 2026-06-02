package downloader

import (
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
