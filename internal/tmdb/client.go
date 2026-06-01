package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Movie struct {
	Title string
	Year  string
}

type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

func NewClient(apiKey string) *Client {
	return NewClientWithBaseURL(apiKey, "https://api.themoviedb.org/3")
}

func NewClientWithBaseURL(apiKey, baseURL string) *Client {
	return &Client{
		apiKey:  apiKey,
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func (c *Client) ResolveMovie(ctx context.Context, tmdbID, imdbID string) (Movie, error) {
	if c == nil || c.apiKey == "" {
		return Movie{}, fmt.Errorf("tmdb api key missing")
	}
	if tmdbID != "" {
		return c.movieByTMDBID(ctx, tmdbID)
	}
	if imdbID != "" {
		return c.movieByIMDBID(ctx, imdbID)
	}
	return Movie{}, fmt.Errorf("movie id missing")
}

func (c *Client) movieByTMDBID(ctx context.Context, tmdbID string) (Movie, error) {
	endpoint := c.baseURL + "/movie/" + url.PathEscape(tmdbID)
	values := url.Values{}
	values.Set("api_key", c.apiKey)
	values.Set("language", "pl-PL")

	var response tmdbMovieResponse
	if err := c.getJSON(ctx, endpoint, values, &response); err != nil {
		return Movie{}, err
	}
	return response.movie(), nil
}

func (c *Client) movieByIMDBID(ctx context.Context, imdbID string) (Movie, error) {
	endpoint := c.baseURL + "/find/" + url.PathEscape(imdbID)
	values := url.Values{}
	values.Set("api_key", c.apiKey)
	values.Set("external_source", "imdb_id")
	values.Set("language", "pl-PL")

	var response tmdbFindResponse
	if err := c.getJSON(ctx, endpoint, values, &response); err != nil {
		return Movie{}, err
	}
	if len(response.MovieResults) == 0 {
		return Movie{}, fmt.Errorf("tmdb imdb lookup returned no movies")
	}
	return response.MovieResults[0].movie(), nil
}

func (c *Client) getJSON(ctx context.Context, endpoint string, values url.Values, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+values.Encode(), nil)
	if err != nil {
		return fmt.Errorf("create tmdb request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "chomikuj-torznab/0.1")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send tmdb request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("tmdb request failed with status %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode tmdb response: %w", err)
	}
	return nil
}

type tmdbMovieResponse struct {
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"`
}

func (r tmdbMovieResponse) movie() Movie {
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = strings.TrimSpace(r.OriginalTitle)
	}
	return Movie{Title: title, Year: releaseYear(r.ReleaseDate)}
}

type tmdbFindResponse struct {
	MovieResults []tmdbMovieResponse `json:"movie_results"`
}

func releaseYear(releaseDate string) string {
	if len(releaseDate) < 4 {
		return ""
	}
	year := releaseDate[:4]
	for _, r := range year {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return year
}
