package torznab

import "encoding/xml"

const CapsXML = `<?xml version="1.0" encoding="UTF-8"?>
<caps>
  <server version="1.0" title="Chomikuj NZB" />
  <searching>
    <search available="yes" supportedParams="q" />
    <tv-search available="no" />
    <movie-search available="yes" supportedParams="q,imdbid,tmdbid" />
    <music-search available="yes" supportedParams="q,artist,album" />
  </searching>
  <categories>
    <category id="2000" name="Movies">
      <subcat id="2030" name="Movies/SD" />
      <subcat id="2040" name="Movies/HD" />
      <subcat id="2050" name="Movies/3D" />
      <subcat id="2060" name="Movies/BluRay" />
    </category>
    <category id="3000" name="Music">
      <subcat id="3010" name="Music/MP3" />
      <subcat id="3040" name="Music/Lossless" />
      <subcat id="3050" name="Music/Other" />
    </category>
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
	MusicSearch CapsSearchMode `xml:"music-search"`
}

type CapsSearchMode struct {
	Available       string `xml:"available,attr"`
	SupportedParams string `xml:"supportedParams,attr"`
}

type CapsCategories struct {
	Categories []CapsCategory `xml:"category"`
}

type CapsCategory struct {
	ID            string            `xml:"id,attr"`
	Name          string            `xml:"name,attr"`
	Subcategories []CapsSubcategory `xml:"subcat"`
}

type CapsSubcategory struct {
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
			MusicSearch: CapsSearchMode{Available: "yes", SupportedParams: "q,artist,album"},
		},
		Categories: CapsCategories{Categories: []CapsCategory{
			{ID: "2000", Name: "Movies", Subcategories: []CapsSubcategory{
				{ID: "2030", Name: "Movies/SD"},
				{ID: "2040", Name: "Movies/HD"},
				{ID: "2050", Name: "Movies/3D"},
				{ID: "2060", Name: "Movies/BluRay"},
			}},
			{ID: "3000", Name: "Music", Subcategories: []CapsSubcategory{
				{ID: "3010", Name: "Music/MP3"},
				{ID: "3040", Name: "Music/Lossless"},
				{ID: "3050", Name: "Music/Other"},
			}},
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
