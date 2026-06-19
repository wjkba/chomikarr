package torznab

import (
	"chomikuj-torznab/internal/chomikuj"
	"strings"
	"testing"
)

func TestNewSearchRSSXML(t *testing.T) {
	feed := NewSearchRSS([]chomikuj.Result{{Title: "Movie", URL: "https://chomikuj.pl/file", Size: 123}})
	data, err := MarshalXML(feed)
	if err != nil {
		t.Fatalf("marshal RSS: %v", err)
	}
	xml := string(data)
	for _, expected := range []string{
		`xmlns:newznab="http://newznab.com/schemas/2011/1/feed"`,
		`<title>Movie DVD</title>`,
		`<pubDate>`,
		`type="application/x-nzb"`,
		`length="123"`,
		`<guid isPermaLink="true">https://chomikuj.pl/file</guid>`,
		`<newznab:attr name="category" value="2000"></newznab:attr>`,
		`<newznab:attr name="size" value="123"></newznab:attr>`,
		`<newznab:attr name="files" value="1"></newznab:attr>`,
	} {
		if !strings.Contains(xml, expected) {
			t.Fatalf("expected XML to contain %q, got:\n%s", expected, xml)
		}
	}
	for _, unexpected := range []string{"torznab", "seeders", "peers", "application/x-bittorrent"} {
		if strings.Contains(xml, unexpected) {
			t.Fatalf("expected XML not to contain %q, got:\n%s", unexpected, xml)
		}
	}
}

func TestNewSearchRSSAddsQualityBySize(t *testing.T) {
	feed := NewSearchRSS([]chomikuj.Result{
		{Title: "Small Movie.avi", URL: "https://chomikuj.pl/small", Size: 1500 * 1024 * 1024},
		{Title: "Large Movie.mkv", URL: "https://chomikuj.pl/large", Size: 3 * 1024 * 1024 * 1024},
		{Title: "Known 720p BluRay.mkv", URL: "https://chomikuj.pl/known", Size: 500 * 1024 * 1024},
	})

	if got := feed.Channel.Items[0].Title; got != "Small Movie DVD" {
		t.Fatalf("unexpected small title %q", got)
	}
	if got := feed.Channel.Items[1].Title; got != "Large Movie 1080p WEB-DL" {
		t.Fatalf("unexpected large title %q", got)
	}
	if got := feed.Channel.Items[2].Title; got != "Known 720p BluRay" {
		t.Fatalf("unexpected known-quality title %q", got)
	}
}

func TestNewSearchRSSCleansMediaSuffixFromLinksAndTitles(t *testing.T) {
	feed := NewSearchRSS([]chomikuj.Result{{
		Title: "Movie.avi(video)",
		URL:   "https://chomikuj.pl/user/Movie,123.avi(video)",
		Size:  123,
	}})
	item := feed.Channel.Items[0]

	if item.Title != "Movie DVD" {
		t.Fatalf("unexpected title %q", item.Title)
	}
	for name, got := range map[string]string{"guid": item.GUID.Value, "link": item.Link, "enclosure": item.Enclosure.URL} {
		if strings.HasSuffix(got, "(video)") {
			t.Fatalf("expected %s media suffix to be stripped, got %q", name, got)
		}
	}
}

func TestNewSearchRSSNormalizesLeadingYearForRadarr(t *testing.T) {
	feed := NewSearchRSS([]chomikuj.Result{{
		Title: "1966 Lekarstwo na miłość.mp4",
		URL:   "https://chomikuj.pl/user/1966+Lekarstwo+na+milosc,123.mp4(video)",
		Size:  3 * 1024 * 1024 * 1024,
	}})

	if got := feed.Channel.Items[0].Title; got != "Lekarstwo na miłość 1966 1080p WEB-DL" {
		t.Fatalf("unexpected title %q", got)
	}
}

func TestNewSearchRSSNormalizesParenthesizedLeadingYear(t *testing.T) {
	feed := NewSearchRSS([]chomikuj.Result{{
		Title: "(1965) Pingwin.avi",
		URL:   "https://chomikuj.pl/user/Pingwin,123.avi(video)",
		Size:  1500 * 1024 * 1024,
	}})

	if got := feed.Channel.Items[0].Title; got != "Pingwin 1965 DVD" {
		t.Fatalf("unexpected title %q", got)
	}
}

func TestNewMusicRSSUsesMusicCategoryAndNoVideoQuality(t *testing.T) {
	feed := NewMusicRSS([]chomikuj.Result{{
		Title: "Artist - Album.rar(audio)",
		URL:   "https://chomikuj.pl/user/Artist+Album,123.rar(audio)",
		Size:  3 * 1024 * 1024 * 1024,
	}})
	item := feed.Channel.Items[0]
	if item.Title != "Artist - Album" {
		t.Fatalf("unexpected title %q", item.Title)
	}
	if item.Category != "3000" || item.Attrs[0].Value != "3000" {
		t.Fatalf("expected music category, got %#v", item)
	}
	if strings.Contains(item.Title, "1080p") || strings.Contains(item.Title, "DVD") {
		t.Fatalf("music title should not include video quality: %q", item.Title)
	}
	if strings.HasSuffix(item.Link, "(audio)") {
		t.Fatalf("expected audio suffix stripped from link: %q", item.Link)
	}
}
