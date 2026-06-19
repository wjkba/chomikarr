package chomikuj

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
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

func TestParseSearchResultsDeduplicatesSameTitleAndSize(t *testing.T) {
	html := `<html><body><div id="searchResultsContainer">
  <div class="fileItemContainer">
    <div class="fileinfo"><li><span>1,26 GB</span></li></div>
    <div class="filename"><h3><a class="downloadAction" href="/user1/Lekarstwo,111.mp4(video)">1966 Lekarstwo na miłość.mp4</a></h3></div>
  </div>
  <div class="fileItemContainer">
    <div class="fileinfo"><li><span>1,26 GB</span></li></div>
    <div class="filename"><h3><a class="downloadAction" href="/user2/Lekarstwo,222.mp4(video)">1966 Lekarstwo na miłość.mp4</a></h3></div>
  </div>
  <div class="fileItemContainer">
    <div class="fileinfo"><li><span>2 GB</span></li></div>
    <div class="filename"><h3><a class="downloadAction" href="/user3/Lekarstwo,333.mp4(video)">1966 Lekarstwo na miłość.mp4</a></h3></div>
  </div>
</div></body></html>`

	results, err := ParseSearchResults(strings.NewReader(html), "https://chomikuj.pl")
	if err != nil {
		t.Fatalf("ParseSearchResults returned error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected duplicate title+size to be collapsed, got %d results", len(results))
	}
	if results[0].URL != "https://chomikuj.pl/user1/Lekarstwo,111.mp4(video)" {
		t.Fatalf("expected first duplicate URL to be kept, got %q", results[0].URL)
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
			if got := r.Form.Get("SizeFrom"); got != "3000" {
				t.Fatalf("unexpected SizeFrom %q", got)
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

func TestParseSearchPages(t *testing.T) {
	html := `<ul>
<li><form action="/action/SearchFiles" method="POST"><input name="Page" type="hidden" value="1"><input type="submit" value="1"></form></li>
<li><form action="/action/SearchFiles" method="POST"><input name="Page" type="hidden" value="2"><input type="submit" value="2"></form></li>
<li class="current">3</li>
<li><form action="/action/SearchFiles" method="POST"><input name="Page" type="hidden" value="4"><input type="submit" value="4"></form></li>
<li><form action="/action/SearchFiles" method="POST"><input name="Page" type="hidden" value="14"><input type="submit" value="14 ..."></form></li>
</ul>`

	got := ParseSearchPages(strings.NewReader(html))
	expected := []int{1, 2, 4, 14}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("ParseSearchPages = %#v, expected %#v", got, expected)
	}
}

func TestSearchFetchesPaginatedResults(t *testing.T) {
	posts := make([]int, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/action/SearchFiles":
			_, _ = w.Write([]byte(`<input name="__RequestVerificationToken" type="hidden" value="token123">`))
		case r.Method == http.MethodPost && r.URL.Path == "/action/SearchFiles":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse form: %v", err)
			}
			page := 1
			if pageValue := r.Form.Get("Page"); pageValue != "" {
				parsed, err := strconv.Atoi(pageValue)
				if err != nil {
					t.Fatalf("parse Page: %v", err)
				}
				page = parsed
			}
			posts = append(posts, page)
			if got := r.Form.Get("SizeFrom"); got != "3000" {
				t.Fatalf("unexpected SizeFrom %q", got)
			}

			switch page {
			case 1:
				_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>4 GB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/user/Movie.Page1,1.mkv(video)">Movie.Page1.mkv</a></h3></div></div></div><ul><li><form action="/action/SearchFiles" method="POST"><input name="Page" value="2"></form></li><li><form action="/action/SearchFiles" method="POST"><input name="Page" value="3"></form></li></ul>`))
			case 2:
				_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>6 GB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/user/Movie.Page2,2.mkv(video)">Movie.Page2.mkv</a></h3></div></div></div>`))
			case 3:
				_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>5 GB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/user/Movie.Page3,3.mkv(video)">Movie.Page3.mkv</a></h3></div></div></div>`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	results, err := client.Search(context.Background(), "Matrix", "1999")
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if !reflect.DeepEqual(posts, []int{1, 2, 3}) {
		t.Fatalf("posted pages = %#v, expected [1 2 3]", posts)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	if results[0].Title != "Movie.Page2.mkv" {
		t.Fatalf("expected biggest result first, got %q", results[0].Title)
	}
}

func TestSearchDeduplicatesSameTitleAndSizeAcrossPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/action/SearchFiles":
			_, _ = w.Write([]byte(`<input name="__RequestVerificationToken" type="hidden" value="token123">`))
		case r.Method == http.MethodPost && r.URL.Path == "/action/SearchFiles":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse form: %v", err)
			}
			if r.Form.Get("Page") == "2" {
				_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>4 GB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/user2/Movie,2.mkv(video)">Movie.mkv</a></h3></div></div></div>`))
				return
			}
			_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>4 GB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/user1/Movie,1.mkv(video)">Movie.mkv</a></h3></div></div></div><ul><li><form action="/action/SearchFiles" method="POST"><input name="Page" value="2"></form></li></ul>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	results, err := client.Search(context.Background(), "Movie", "")
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected cross-page duplicate to be collapsed, got %d results", len(results))
	}
}

func TestSearchFallsBackToLowerSizeWhenNoResults(t *testing.T) {
	postedSizes := make([]string, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/action/SearchFiles":
			_, _ = w.Write([]byte(`<input name="__RequestVerificationToken" type="hidden" value="token123">`))
		case r.Method == http.MethodPost && r.URL.Path == "/action/SearchFiles":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse form: %v", err)
			}
			sizeFrom := r.Form.Get("SizeFrom")
			postedSizes = append(postedSizes, sizeFrom)
			if sizeFrom == "1500" {
				_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>2 GB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/user/Movie,2.mkv(video)">Movie.mkv</a></h3></div></div></div>`))
				return
			}
			_, _ = w.Write([]byte(`<div id="searchResultsContainer"></div>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	results, err := client.Search(context.Background(), "Movie", "")
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if !reflect.DeepEqual(postedSizes, []string{"3000", "1500"}) {
		t.Fatalf("posted SizeFrom values = %#v", postedSizes)
	}
	if len(results) != 1 {
		t.Fatalf("expected fallback result, got %d", len(results))
	}
}

func TestSearchMusicUsesNoTypeFilterAndSizeFallback(t *testing.T) {
	postedTypes := make([]string, 0)
	postedSizes := make([]string, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/action/SearchFiles":
			_, _ = w.Write([]byte(`<input name="__RequestVerificationToken" type="hidden" value="token123">`))
		case r.Method == http.MethodPost && r.URL.Path == "/action/SearchFiles":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse form: %v", err)
			}
			fileType := r.Form.Get("FileType")
			sizeFrom := r.Form.Get("SizeFrom")
			if len(postedTypes) == 0 || postedTypes[len(postedTypes)-1] != fileType {
				postedTypes = append(postedTypes, fileType)
			}
			postedSizes = append(postedSizes, sizeFrom)
			if fileType != "" {
				t.Fatalf("expected empty FileType, got %q", fileType)
			}
			if sizeFrom != "300" {
				_, _ = w.Write([]byte(`<div id="searchResultsContainer"></div>`))
				return
			}
			_, _ = w.Write([]byte(`<div id="searchResultsContainer"><div class="fileItemContainer"><div class="fileinfo"><li><span>400 MB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/u/Album,1.rar(audio)">Album.rar</a></h3></div></div><div class="fileItemContainer"><div class="fileinfo"><li><span>600 MB</span></li></div><div class="filename"><h3><a class="downloadAction" href="/u/VideoAlbum,2.mkv(video)">VideoAlbum.mkv</a></h3></div></div></div>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(server.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	results, err := client.SearchMusic(context.Background(), "Artist Album")
	if err != nil {
		t.Fatalf("SearchMusic returned error: %v", err)
	}
	if !reflect.DeepEqual(postedTypes, []string{""}) {
		t.Fatalf("posted FileType values = %#v", postedTypes)
	}
	if !reflect.DeepEqual(postedSizes, []string{"500", "400", "300"}) {
		t.Fatalf("posted SizeFrom values = %#v", postedSizes)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 music results, got %#v", results)
	}
	if results[0].Title != "VideoAlbum.mkv" || results[1].Title != "Album.rar" {
		t.Fatalf("unexpected unfiltered/sorted results %#v", results)
	}
}
