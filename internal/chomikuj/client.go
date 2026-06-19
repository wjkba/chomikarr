package chomikuj

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("create cookie jar: %w", err)
	}

	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Jar:     jar,
			Timeout: 20 * time.Second,
		},
	}, nil
}

func (c *Client) Login(ctx context.Context, login, password string) error {
	if login == "" || password == "" {
		return nil
	}

	form := url.Values{}
	form.Set("Login", login)
	form.Set("Password", password)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/action/Login/TopBarLogin", strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("create login request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send login request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("login failed with status %d", response.StatusCode)
	}

	return nil
}

func (c *Client) Search(ctx context.Context, query, year string) ([]Result, error) {
	searchQuery := strings.TrimSpace(strings.Join([]string{query, year}, " "))
	return c.search(ctx, searchQuery, []string{"video"}, nil, searchSizeFromFallbacksMB)
}

func (c *Client) SearchMusic(ctx context.Context, query string) ([]Result, error) {
	return c.search(ctx, strings.TrimSpace(query), []string{""}, nil, searchMusicSizeFromFallbacksMB)
}

func (c *Client) search(ctx context.Context, searchQuery string, fileTypes []string, filter func(Result) bool, sizeFallbacks []int) ([]Result, error) {
	token, err := c.fetchSearchToken(ctx)
	if err != nil {
		return nil, err
	}
	seenURLs := make(map[string]struct{})
	seenFiles := make(map[string]struct{})
	allResults := make([]Result, 0)

	for _, fileType := range fileTypes {
		for _, sizeFrom := range sizeFallbacks {
			results, err := c.searchWithMinimumSize(ctx, token, searchQuery, fileType, sizeFrom)
			if err != nil {
				return nil, err
			}
			for _, result := range results {
				if filter != nil && !filter(result) {
					continue
				}
				if _, ok := seenURLs[result.URL]; ok {
					continue
				}
				fileKey := duplicateFileKey(result.Title, result.Size)
				if _, ok := seenFiles[fileKey]; ok {
					continue
				}
				seenURLs[result.URL] = struct{}{}
				seenFiles[fileKey] = struct{}{}
				allResults = append(allResults, result)
			}
			if len(allResults) > 0 {
				break
			}
		}
	}
	sort.SliceStable(allResults, func(i, j int) bool { return allResults[i].Size > allResults[j].Size })
	return allResults, nil
}

func (c *Client) searchWithMinimumSize(ctx context.Context, token, searchQuery, fileType string, sizeFromMB int) ([]Result, error) {
	seenURLs := make(map[string]struct{})
	seenFiles := make(map[string]struct{})
	results := make([]Result, 0)
	visitedPages := make(map[int]struct{})
	pagesToFetch := []int{1}

	for len(pagesToFetch) > 0 && len(visitedPages) < maxSearchPages {
		page := pagesToFetch[0]
		pagesToFetch = pagesToFetch[1:]
		if _, ok := visitedPages[page]; ok {
			continue
		}
		visitedPages[page] = struct{}{}

		body, err := c.postSearchFiles(ctx, token, searchQuery, fileType, sizeFromMB, page)
		if err != nil {
			return nil, err
		}

		pageResults, err := ParseSearchResults(bytes.NewReader(body), c.baseURL)
		if err != nil {
			return nil, err
		}
		for _, result := range pageResults {
			if _, ok := seenURLs[result.URL]; ok {
				continue
			}
			fileKey := duplicateFileKey(result.Title, result.Size)
			if _, ok := seenFiles[fileKey]; ok {
				continue
			}
			seenURLs[result.URL] = struct{}{}
			seenFiles[fileKey] = struct{}{}
			results = append(results, result)
		}

		for _, nextPage := range ParseSearchPages(bytes.NewReader(body)) {
			if nextPage <= page {
				continue
			}
			if _, ok := visitedPages[nextPage]; ok {
				continue
			}
			if len(visitedPages)+len(pagesToFetch) >= maxSearchPages {
				break
			}
			pagesToFetch = append(pagesToFetch, nextPage)
		}
	}

	return results, nil
}

func (c *Client) postSearchFiles(ctx context.Context, token, searchQuery, fileType string, sizeFromMB, page int) ([]byte, error) {

	form := url.Values{}
	form.Set("__RequestVerificationToken", token)
	form.Set("IsGallery", "False")
	form.Set("FileName", searchQuery)
	form.Set("FileType", fileType)
	form.Set("SizeFrom", strconv.Itoa(sizeFromMB))
	form.Set("SizeTo", "0")
	form.Set("Extension", "")
	if page > 1 {
		form.Set("Page", strconv.Itoa(page))
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/action/SearchFiles", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create search request page %d: %w", page, err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Referer", c.baseURL+"/action/SearchFiles")
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("send search request page %d: %w", page, err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("search page %d failed with status %d", page, response.StatusCode)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read search response page %d: %w", page, err)
	}
	return body, nil
}

func (c *Client) fetchSearchToken(ctx context.Context) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/action/SearchFiles", nil)
	if err != nil {
		return "", fmt.Errorf("create search form request: %w", err)
	}
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("send search form request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("search form failed with status %d", response.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(response.Body)
	if err != nil {
		return "", fmt.Errorf("parse search form HTML: %w", err)
	}

	token, _ := doc.Find(`input[name="__RequestVerificationToken"]`).First().Attr("value")
	return token, nil
}

func ParseSearchResults(reader io.Reader, baseURL string) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil, fmt.Errorf("parse search HTML: %w", err)
	}

	seenURLs := make(map[string]struct{})
	seenFiles := make(map[string]struct{})
	results := make([]Result, 0)
	doc.Find("#searchResultsContainer .fileItemContainer").Each(func(_ int, row *goquery.Selection) {
		link := row.Find(".filename h3 a.downloadAction[href]").First()
		if link.Length() == 0 {
			link = row.Find(".fileActionsButtons a.downloadAction[href]").First()
		}

		href, _ := link.Attr("href")
		if !looksLikeChomikujFileLink(href) {
			return
		}

		title := cleanText(link.Text())
		if title == "" {
			title, _ = link.Attr("title")
			title = cleanText(title)
		}
		if title == "" {
			return
		}

		fullURL := absoluteURL(href, baseURL)
		if _, ok := seenURLs[fullURL]; ok {
			return
		}

		size := int64(0)
		for _, candidate := range []string{row.Find(".fileinfo li span").First().Text(), row.Text()} {
			if parsed, err := ParseSize(candidate); err == nil {
				size = parsed
				break
			}
		}

		fileKey := duplicateFileKey(title, size)
		if _, ok := seenFiles[fileKey]; ok {
			return
		}
		seenURLs[fullURL] = struct{}{}
		seenFiles[fileKey] = struct{}{}

		results = append(results, Result{Title: title, URL: fullURL, Size: size})
	})

	return results, nil
}

func ParseSearchPages(reader io.Reader) []int {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil
	}

	seen := make(map[int]struct{})
	pages := make([]int, 0)
	doc.Find(`form[action="/action/SearchFiles"] input[name="Page"]`).Each(func(_ int, input *goquery.Selection) {
		value, _ := input.Attr("value")
		page, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || page < 1 {
			return
		}
		if _, ok := seen[page]; ok {
			return
		}
		seen[page] = struct{}{}
		pages = append(pages, page)
	})
	sort.Ints(pages)
	return pages
}

func ParseSize(text string) (int64, error) {
	re := regexp.MustCompile(`(?i)(\d+(?:[\.,]\d+)?)\s*([KMGT]?B)`) // Chomikuj examples: 800 MB, 1.5 GB.
	matches := re.FindStringSubmatch(text)
	if len(matches) != 3 {
		return 0, fmt.Errorf("size not found in %q", text)
	}

	number, err := strconv.ParseFloat(strings.ReplaceAll(matches[1], ",", "."), 64)
	if err != nil {
		return 0, fmt.Errorf("parse size number: %w", err)
	}

	multipliers := map[string]float64{
		"B": 1, "KB": 1024, "MB": 1024 * 1024, "GB": 1024 * 1024 * 1024, "TB": 1024 * 1024 * 1024 * 1024,
	}
	multiplier, ok := multipliers[strings.ToUpper(matches[2])]
	if !ok {
		return 0, fmt.Errorf("unsupported size unit %q", matches[2])
	}

	return int64(number * multiplier), nil
}

func looksLikeChomikujFileLink(href string) bool {
	if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "javascript:") {
		return false
	}
	return strings.Contains(href, "/") && strings.Contains(href, ",") && !strings.Contains(href, "/action/")
}

func cleanText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	return strings.ReplaceAll(text, " .", ".")
}

func duplicateFileKey(title string, size int64) string {
	return strings.ToLower(cleanText(title)) + "\x00" + strconv.FormatInt(size, 10)
}

func absoluteURL(href, baseURL string) string {
	parsed, err := url.Parse(href)
	if err != nil {
		return href
	}
	if parsed.IsAbs() {
		return parsed.String()
	}

	base, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return href
	}
	return base.ResolveReference(parsed).String()
}

const userAgent = "chomikuj-torznab/0.1"

const maxSearchPages = 5

var searchSizeFromFallbacksMB = []int{3000, 1500, 700, 0}

var searchMusicSizeFromFallbacksMB = []int{500, 400, 300}
