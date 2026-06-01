package chomikuj

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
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
	searchURL := c.baseURL + "/action/SearchFiles?" + url.Values{"name": []string{searchQuery}}.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create search request: %w", err)
	}
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("send search request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("search failed with status %d", response.StatusCode)
	}

	return ParseSearchResults(response.Body, c.baseURL)
}

func ParseSearchResults(reader io.Reader, baseURL string) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil, fmt.Errorf("parse search HTML: %w", err)
	}

	seen := make(map[string]struct{})
	results := make([]Result, 0)
	doc.Find("a[href]").Each(func(_ int, link *goquery.Selection) {
		href, _ := link.Attr("href")
		if !looksLikeChomikujFileLink(href) {
			return
		}

		title := strings.TrimSpace(link.Text())
		if title == "" {
			title, _ = link.Attr("title")
			title = strings.TrimSpace(title)
		}
		if title == "" {
			return
		}

		fullURL := absoluteURL(href, baseURL)
		if _, ok := seen[fullURL]; ok {
			return
		}
		seen[fullURL] = struct{}{}

		size := int64(0)
		for _, candidate := range []string{link.Parent().Text(), link.ParentsFiltered("li,div,tr").First().Text()} {
			if parsed, err := ParseSize(candidate); err == nil {
				size = parsed
				break
			}
		}

		results = append(results, Result{Title: title, URL: fullURL, Size: size})
	})

	return results, nil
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
	return strings.Contains(href, "/") && !strings.Contains(href, "/action/")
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
