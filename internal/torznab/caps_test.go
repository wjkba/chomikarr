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
    <category id="2000" name="Movies">
      <subcat id="2030" name="Movies/SD" />
      <subcat id="2040" name="Movies/HD" />
      <subcat id="2050" name="Movies/3D" />
      <subcat id="2060" name="Movies/BluRay" />
    </category>
  </categories>
</caps>
`
	if CapsXML != expected {
		t.Fatalf("unexpected caps XML:\n%s", CapsXML)
	}
}
