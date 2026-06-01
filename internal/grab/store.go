package grab

import (
	"chomikuj-torznab/internal/chomikuj"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	ID     string
	Title  string
	URL    string
	Size   int64
	Result chomikuj.Result
}

type Store struct {
	mu        sync.RWMutex
	entries   map[string]Entry
	outputDir string
}

func NewStore(outputDir string) *Store {
	return &Store{entries: make(map[string]Entry), outputDir: outputDir}
}

func (s *Store) Register(result chomikuj.Result) Entry {
	id := idFor(result.URL)
	entry := Entry{ID: id, Title: result.Title, URL: result.URL, Size: result.Size, Result: result}

	s.mu.Lock()
	s.entries[id] = entry
	s.mu.Unlock()

	return entry
}

func (s *Store) Get(id string) (Entry, bool) {
	s.mu.RLock()
	entry, ok := s.entries[id]
	s.mu.RUnlock()
	return entry, ok
}

func (s *Store) WriteCrawljob(entry Entry) (string, error) {
	if err := os.MkdirAll(s.outputDir, 0o755); err != nil {
		return "", err
	}

	filename := safeFilename(entry.Title)
	if filename == "" {
		filename = "chomikuj"
	}
	filename = fmt.Sprintf("%s-%s.crawljob", filename, entry.ID[:12])
	path := filepath.Join(s.outputDir, filename)
	tmpPath := path + ".tmp"

	content := crawljobContent(entry)
	if err := os.WriteFile(tmpPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	return path, nil
}

func MinimalNZB(entry Entry) ([]byte, error) {
	size := entry.Size
	if size <= 0 {
		size = 1
	}
	nzb := nzbDocument{
		XMLNS: "http://www.newzbin.com/DTD/2003/nzb",
		Head:  nzbHead{Meta: []nzbMeta{{Type: "title", Value: entry.Title}, {Type: "url", Value: entry.URL}}},
		Files: []nzbFile{{
			Poster:  "chomikarr",
			Date:    strconv.FormatInt(time.Now().Unix(), 10),
			Subject: entry.Title,
			Groups:  []string{"chomikarr"},
			Segments: []nzbSegment{{
				Bytes:  size,
				Number: 1,
				Value:  entry.ID + "@chomikarr.local",
			}},
		}},
	}
	data, err := xml.MarshalIndent(nzb, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), data...), nil
}

func idFor(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func crawljobContent(entry Entry) string {
	return fmt.Sprintf("text=%s\npackageName=%s\nautoStart=TRUE\nenabled=TRUE\n", entry.URL, entry.Title)
}

func safeFilename(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(value, "-")
	value = strings.Trim(value, "-._")
	if len(value) > 80 {
		value = strings.Trim(value[:80], "-._")
	}
	return value
}

type nzbDocument struct {
	XMLName xml.Name  `xml:"nzb"`
	XMLNS   string    `xml:"xmlns,attr"`
	Head    nzbHead   `xml:"head"`
	Files   []nzbFile `xml:"file"`
}

type nzbHead struct {
	Meta []nzbMeta `xml:"meta"`
}

type nzbMeta struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

type nzbFile struct {
	Poster   string       `xml:"poster,attr"`
	Date     string       `xml:"date,attr"`
	Subject  string       `xml:"subject,attr"`
	Groups   []string     `xml:"groups>group"`
	Segments []nzbSegment `xml:"segments>segment"`
}

type nzbSegment struct {
	Bytes  int64  `xml:"bytes,attr"`
	Number int    `xml:"number,attr"`
	Value  string `xml:",chardata"`
}
