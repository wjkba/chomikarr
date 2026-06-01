package torznab

import "encoding/xml"

const CapsXML = `<?xml version="1.0" encoding="UTF-8"?>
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

type Caps struct {
	XMLName    xml.Name       `xml:"caps"`
	Server     CapsServer     `xml:"server"`
	Searching  CapsSearching  `xml:"searching"`
	Categories CapsCategories `xml:"categories"`
}

type CapsServer struct {
	Version string `xml:"version,attr"`
	Title   string `xml:"title,attr"`
}

type CapsSearching struct {
	Search      CapsSearchMode `xml:"search"`
	TVSearch    CapsSearchMode `xml:"tv-search"`
	MovieSearch CapsSearchMode `xml:"movie-search"`
}

type CapsSearchMode struct {
	Available       string `xml:"available,attr"`
	SupportedParams string `xml:"supportedParams,attr"`
}

type CapsCategories struct {
	Categories []CapsCategory `xml:"category"`
}

type CapsCategory struct {
	ID   string `xml:"id,attr"`
	Name string `xml:"name,attr"`
}

func NewCaps() Caps {
	return Caps{
		Server: CapsServer{Version: "1.0", Title: "Chomikuj NZB"},
		Searching: CapsSearching{
			Search:      CapsSearchMode{Available: "yes", SupportedParams: "q"},
			TVSearch:    CapsSearchMode{Available: "no"},
			MovieSearch: CapsSearchMode{Available: "yes", SupportedParams: "q,imdbid,tmdbid"},
		},
		Categories: CapsCategories{Categories: []CapsCategory{
			{ID: "2000", Name: "Movies"},
		}},
	}
}

func MarshalXML(value any) ([]byte, error) {
	data, err := xml.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}

	return append([]byte(xml.Header), data...), nil
}
