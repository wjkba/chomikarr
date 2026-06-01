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
		`xmlns:torznab="http://torznab.com/schemas/2015/feed"`,
		`type="application/x-bittorrent"`,
		`length="123"`,
		`<torznab:attr name="seeders" value="100"></torznab:attr>`,
	} {
		if !strings.Contains(xml, expected) {
			t.Fatalf("expected XML to contain %q, got:\n%s", expected, xml)
		}
	}
}
