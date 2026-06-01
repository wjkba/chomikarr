package chomikuj

import (
	"context"
	"net/http"
	"net/http/httptest"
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
	html := `<html><body>
<a href="/PolitykaPrywatnosci.aspx">Privacy policy</a>
<div id="searchResultsContainer"><div id="listView">
  <div class="filerow alt fileItemContainer">
    <div class="fileinfo tab"><ul><li><span>1,26 GB</span></li><li><span class="date">14 paź 23</span></li></ul></div>
    <div class="filename mpg"><h3>
      <a class="expanderHeader downloadAction downloadContext" href="/monclivie/zachomikowane+mix/Filmy+fabularne+polskie/(1965)+Pingwin,8984992320.avi(video)" title="(1965) Pingwin">
        <span class="bold">(1965) Pingwin</span>.avi
      </a>
    </h3></div>
  </div>
</div></div></body></html>`

	results, err := ParseSearchResults(strings.NewReader(html), "https://chomikuj.pl")
	if err != nil {
		t.Fatalf("ParseSearchResults returned error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Title != "(1965) Pingwin.avi" {
		t.Fatalf("unexpected title %q", results[0].Title)
	}
	if results[0].URL != "https://chomikuj.pl/monclivie/zachomikowane+mix/Filmy+fabularne+polskie/(1965)+Pingwin,8984992320.avi(video)" {
		t.Fatalf("unexpected URL %q", results[0].URL)
	}
	if results[0].Size != 1352914698 {
		t.Fatalf("unexpected size %d", results[0].Size)
	}
}

func TestSearchPostsSearchFilesForm(t *testing.T) {
	var posted bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/action/SearchFiles":
			_, _ = w.Write([]byte(`<input name="__RequestVerificationToken" type="hidden" value="token123">`))
		case r.Method == http.MethodPost && r.URL.Path == "/action/SearchFiles":
			posted = true
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse form: %v", err)
			}
			if got := r.Form.Get("__RequestVerificationToken"); got != "token123" {
				t.Fatalf("unexpected token %q", got)
			}
			if got := r.Form.Get("FileName"); got != "Pingwin 1965" {
				t.Fatalf("unexpected FileName %q", got)
			}
			if got := r.Form.Get("FileType"); got != "video" {
				t.Fatalf("unexpected FileType %q", got)
			}
			_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>8,3 MB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/Alazet/Movie,5903659122.mp4(video)">Movie.mp4</a></h3></div></div></div>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	results, err := client.Search(context.Background(), "Pingwin", "1965")
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if !posted {
		t.Fatal("expected POST /action/SearchFiles")
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
}
