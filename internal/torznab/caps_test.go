package torznab

import (
	"strings"
	"testing"
)

func TestNewCapsXMLIncludesSearchModes(t *testing.T) {
	for _, expected := range []string{`<movie-search available="yes" supportedParams="q,imdbid,tmdbid" />`, `<music-search available="yes" supportedParams="q,artist,album" />`, `<category id="3000" name="Music">`, `<subcat id="3010" name="Music/MP3" />`, `<subcat id="3040" name="Music/Lossless" />`, `<subcat id="3050" name="Music/Other" />`} {
		if !strings.Contains(CapsXML, expected) {
			t.Fatalf("expected caps XML to contain %q:\n%s", expected, CapsXML)
		}
	}
}
