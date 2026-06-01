package torznab

import (
	"chomikuj-torznab/internal/chomikuj"
	"encoding/xml"
	"regexp"
	"strconv"
	"strings"
	"time"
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
	PubDate   string        `xml:"pubDate"`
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
	pubDate := time.Now().UTC().Format(time.RFC1123Z)
	items := make([]Item, 0, len(results))
	for _, result := range results {
		link := cleanMediaSuffix(result.URL)
		items = append(items, Item{
			Title:    titleWithQuality(cleanMediaSuffix(result.Title), result.Size),
			GUID:     link,
			Link:     link,
			PubDate:  pubDate,
			Category: "2000",
			Enclosure: Enclosure{
				URL:    link,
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

func titleWithQuality(title string, size int64) string {
	quality := "DVD"
	if size >= 2*1024*1024*1024 {
		quality = "1080p"
	}
	if titleHasQuality(title) {
		return title
	}
	return strings.TrimSpace(title + " " + quality)
}

func titleHasQuality(title string) bool {
	re := regexp.MustCompile(`(?i)\b(2160p|1080p|720p|480p|uhd|blu-?ray|web-?dl|webrip|hdtv|dvdrip|dvd|remux)\b`)
	return re.MatchString(title)
}

func cleanMediaSuffix(value string) string {
	re := regexp.MustCompile(`(?i)\((video|audio)\)$`)
	return re.ReplaceAllString(strings.TrimSpace(value), "")
}
