package config

import (
	"path/filepath"
	"testing"
)

func TestLoadDownloadExtractEnv(t *testing.T) {
	t.Setenv("DOWNLOAD_EXTRACT_ARCHIVES", "true")
	if !Load().DownloadExtract {
		t.Fatalf("expected DOWNLOAD_EXTRACT_ARCHIVES to enable extraction")
	}
}

func TestLoadDownloadArchiveAndFailedDirDefaults(t *testing.T) {
	outputDir := filepath.Join(t.TempDir(), "watch")
	t.Setenv("DOWNLOAD_OUTPUT_DIR", outputDir)
	cfg := Load()
	if cfg.DownloadArchiveDir != filepath.Join(filepath.Dir(outputDir), "archives") {
		t.Fatalf("unexpected archive dir %q", cfg.DownloadArchiveDir)
	}
	if cfg.DownloadFailedDir != filepath.Join(filepath.Dir(outputDir), "failed") {
		t.Fatalf("unexpected failed dir %q", cfg.DownloadFailedDir)
	}
}

func TestLoadDownloadArchiveAndFailedDirOverrides(t *testing.T) {
	archiveDir := filepath.Join(t.TempDir(), "archive-custom")
	failedDir := filepath.Join(t.TempDir(), "failed-custom")
	t.Setenv("DOWNLOAD_ARCHIVE_DIR", archiveDir)
	t.Setenv("DOWNLOAD_FAILED_DIR", failedDir)
	cfg := Load()
	if cfg.DownloadArchiveDir != archiveDir || cfg.DownloadFailedDir != failedDir {
		t.Fatalf("expected explicit dirs, got archive=%q failed=%q", cfg.DownloadArchiveDir, cfg.DownloadFailedDir)
	}
}
