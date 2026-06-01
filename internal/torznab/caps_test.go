package torznab

import "testing"

func TestNewCapsXMLIncludesSearchModes(t *testing.T) {
	expected := `<?xml version="1.0" encoding="UTF-8"?>
<caps>
  <server version="1.0" title="Chomikuj NZB" />
  <searching>
    <search available="yes" supportedParams="q" />
    <tv-search available="no" />
    <movie-search available="yes" supportedParams="q,imdbid,tmdbid" />
  </searching>
  <categories>
    <category id="2000" name="Movies" />
  </categories>
</caps>
`
	if CapsXML != expected {
		t.Fatalf("unexpected caps XML:\n%s", CapsXML)
	}
}
