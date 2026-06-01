package torznab

import (
	"strings"
	"testing"
)

func TestNewCapsXMLIncludesSearchModes(t *testing.T) {
	data, err := MarshalXML(NewCaps())
	if err != nil {
		t.Fatalf("marshal caps: %v", err)
	}

	xml := string(data)
	for _, expected := range []string{
		`<newznab:response xmlns:newznab="http://newznab.com/schemas/2011/1/feed">`,
		`<search available="yes" supportedParams="q"></search>`,
		`<movie-search available="yes" supportedParams="q,imdbid,tmdbid"></movie-search>`,
		`<category id="2000" name="Movies"></category>`,
	} {
		if !strings.Contains(xml, expected) {
			t.Fatalf("expected XML to contain %q, got:\n%s", expected, xml)
		}
	}
}
