package torznab

import (
	"chomikuj-torznab/internal/chomikuj"
	"encoding/xml"
	"strconv"
)

type RSS struct {
	XMLName   xml.Name `xml:"rss"`
	Version   string   `xml:"version,attr"`
	TorznabNS string   `xml:"xmlns:torznab,attr"`
	Channel   Channel  `xml:"channel"`
}

type Channel struct {
	Title       string `xml:"title"`
	Description string `xml:"description"`
	Link        string `xml:"link"`
	Items       []Item `xml:"item"`
}

type Item struct {
	Title     string        `xml:"title"`
	GUID      string        `xml:"guid"`
	Link      string        `xml:"link"`
	Category  string        `xml:"category"`
	Enclosure Enclosure     `xml:"enclosure"`
	Attrs     []TorznabAttr `xml:"torznab:attr"`
}

type Enclosure struct {
	URL    string `xml:"url,attr"`
	Length int64  `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

type TorznabAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

func NewSearchRSS(results []chomikuj.Result) RSS {
	items := make([]Item, 0, len(results))
	for _, result := range results {
		items = append(items, Item{
			Title:    result.Title,
			GUID:     result.URL,
			Link:     result.URL,
			Category: "2000",
			Enclosure: Enclosure{
				URL:    result.URL,
				Length: result.Size,
				Type:   "application/x-bittorrent",
			},
			Attrs: []TorznabAttr{
				{Name: "category", Value: "2000"},
				{Name: "seeders", Value: "100"},
				{Name: "peers", Value: "100"},
				{Name: "size", Value: strconv.FormatInt(result.Size, 10)},
			},
		})
	}

	return RSS{
		Version:   "2.0",
		TorznabNS: "http://torznab.com/schemas/2015/feed",
		Channel: Channel{
			Title:       "Chomikuj Torznab",
			Description: "Chomikuj search results exposed as Torznab feed",
			Link:        "https://chomikuj.pl",
			Items:       items,
		},
	}
}
