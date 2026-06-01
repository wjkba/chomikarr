package chomikuj

import (
	"strings"
	"testing"
)

func TestParseSize(t *testing.T) {
	tests := map[string]int64{
		"1.5 GB":       1610612736,
		"800 MB":       838860800,
		"2,25 GB file": 2415919104,
		"1024 KB":      1048576,
	}

	for input, expected := range tests {
		got, err := ParseSize(input)
		if err != nil {
			t.Fatalf("ParseSize(%q) returned error: %v", input, err)
		}
		if got != expected {
			t.Fatalf("ParseSize(%q) = %d, expected %d", input, got, expected)
		}
	}
}

func TestParseSearchResults(t *testing.T) {
	html := `<html><body><div class="fileItem"><a href="/User/File.mkv">Movie 2024 PL</a><span>1.5 GB</span></div></body></html>`

	results, err := ParseSearchResults(strings.NewReader(html), "https://chomikuj.pl")
	if err != nil {
		t.Fatalf("ParseSearchResults returned error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Title != "Movie 2024 PL" {
		t.Fatalf("unexpected title %q", results[0].Title)
	}
	if results[0].URL != "https://chomikuj.pl/User/File.mkv" {
		t.Fatalf("unexpected URL %q", results[0].URL)
	}
	if results[0].Size != 1610612736 {
		t.Fatalf("unexpected size %d", results[0].Size)
	}
}
