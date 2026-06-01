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
	NewznabNS string   `xml:"xmlns:newznab,attr"`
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
	GUID      GUID          `xml:"guid"`
	Link      string        `xml:"link"`
	PubDate   string        `xml:"pubDate"`
	Category  string        `xml:"category"`
	Enclosure Enclosure     `xml:"enclosure"`
	Attrs     []NewznabAttr `xml:"newznab:attr"`
}

type GUID struct {
	IsPermaLink string `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

type Enclosure struct {
	URL    string `xml:"url,attr"`
	Length int64  `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

type NewznabAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

func NewSearchRSS(results []chomikuj.Result) RSS {
	return NewSearchRSSWithDownloads(results, nil)
}

func NewSearchRSSWithDownloads(results []chomikuj.Result, downloadURLs []string) RSS {
	pubDate := time.Now().UTC().Format(time.RFC1123Z)
	items := make([]Item, 0, len(results))
	for index, result := range results {
		link := cleanMediaSuffix(result.URL)
		if index < len(downloadURLs) && downloadURLs[index] != "" {
			link = downloadURLs[index]
		}
		items = append(items, Item{
			Title:    titleWithQuality(cleanMediaSuffix(result.Title), result.Size),
			GUID:     GUID{IsPermaLink: "true", Value: link},
			Link:     link,
			PubDate:  pubDate,
			Category: "2000",
			Enclosure: Enclosure{
				URL:    link,
				Length: result.Size,
				Type:   "application/x-nzb",
			},
			Attrs: []NewznabAttr{
				{Name: "category", Value: "2000"},
				{Name: "size", Value: strconv.FormatInt(result.Size, 10)},
				{Name: "files", Value: "1"},
			},
		})
	}

	return RSS{
		Version:   "2.0",
		NewznabNS: "http://newznab.com/schemas/2011/1/feed",
		Channel: Channel{
			Title:       "Chomikuj Torznab",
			Description: "Chomikuj search results exposed as Newznab feed",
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
