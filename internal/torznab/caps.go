package torznab

import "encoding/xml"

type Caps struct {
	XMLName    xml.Name       `xml:"newznab:response"`
	NewznabNS  string         `xml:"xmlns:newznab,attr"`
	Server     CapsServer     `xml:"server"`
	Searching  CapsSearching  `xml:"searching"`
	Categories CapsCategories `xml:"categories"`
}

type CapsServer struct {
	Title string `xml:"title,attr"`
}

type CapsSearching struct {
	Search      CapsSearchMode `xml:"search"`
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
		NewznabNS: "http://newznab.com/schemas/2011/1/feed",
		Server:    CapsServer{Title: "Chomikuj Torznab"},
		Searching: CapsSearching{
			Search:      CapsSearchMode{Available: "yes", SupportedParams: "q"},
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
