package chomikuj

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	defaultMobileBaseURL = "https://mobile.chomikuj.pl"
	mobileSalt           = "wzrwYua$.DSe8suk!`'2"
)

var chomikujFileIDPattern = regexp.MustCompile(`,(\d+)`)

type MobileClient struct {
	baseURL    string
	login      string
	password   string
	apiKey     string
	accountID  int64
	account    mobileAccountInfo
	httpClient *http.Client
}

type mobileAccountInfo struct {
	Transfer             int64 `json:"Transfer"`
	HasUnlimitedTransfer bool  `json:"HasUnlimitedTransfer"`
	Points               int64 `json:"Points"`
	PointsAvailable      bool  `json:"PointsAvailable"`
}

func NewMobileClient(login, password string) *MobileClient {
	return NewMobileClientWithBaseURL(login, password, defaultMobileBaseURL)
}

func NewMobileClientWithBaseURL(login, password, baseURL string) *MobileClient {
	if baseURL == "" {
		baseURL = defaultMobileBaseURL
	}
	return &MobileClient{
		baseURL:  strings.TrimRight(baseURL, "/"),
		login:    login,
		password: password,
		apiKey:   "0",
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (c *MobileClient) ResolveDownloadURL(ctx context.Context, fileURL string) (DirectDownload, error) {
	if c.apiKey == "0" {
		if err := c.Auth(ctx); err != nil {
			return DirectDownload{}, err
		}
	}

	fileID, err := mobileFileID(fileURL)
	if err != nil {
		return DirectDownload{}, err
	}
	direct, err := c.downloadURL(ctx, fileID)
	if err != nil {
		return direct, err
	}
	return direct, nil
}

func (c *MobileClient) Auth(ctx context.Context) error {
	if c.login == "" || c.password == "" {
		return fmt.Errorf("missing chomikuj credentials")
	}

	endpoint := "api/v3/account/login"
	bodyForHash := fmt.Sprintf(`{"AccountName":"%s","Password":"%s"}`, jsonEscape(c.login), jsonEscape(c.password))
	body := []byte(bodyForHash)
	request, err := c.newJSONRequest(ctx, http.MethodPost, endpoint, nil, body, c.mobileToken(endpoint, bodyForHash))
	if err != nil {
		return err
	}

	var response struct {
		APIKey      string `json:"ApiKey"`
		AccountID   int64  `json:"AccountId"`
		AccountName string `json:"AccountName"`
	}
	if err := c.doJSON(request, &response); err != nil {
		return fmt.Errorf("mobile auth: %w", err)
	}
	if response.APIKey == "" {
		return fmt.Errorf("mobile auth returned empty api key")
	}
	c.apiKey = response.APIKey
	c.accountID = response.AccountID
	return c.refreshAccount(ctx)
}

func jsonEscape(value string) string {
	data, _ := json.Marshal(value)
	return strings.Trim(string(data), `"`)
}

func (c *MobileClient) downloadURL(ctx context.Context, fileID string) (DirectDownload, error) {
	endpoint := "api/v3/files/download"
	params := url.Values{"FileId": []string{fileID}}
	request, err := c.newJSONRequest(ctx, http.MethodGet, endpoint, params, nil, c.mobileToken(endpoint, "?"+params.Encode()))
	if err != nil {
		return DirectDownload{}, err
	}

	var response struct {
		Code    int    `json:"Code"`
		FileURL string `json:"FileUrl"`
		Name    string `json:"Name"`
	}
	if err := c.doJSON(request, &response); err != nil {
		return DirectDownload{}, fmt.Errorf("mobile download url: %w", err)
	}
	if response.Code == 604 {
		return DirectDownload{FileID: fileID, Balance: c.account.Transfer, Status: "directory"}, fmt.Errorf("mobile file id points to a directory: %s", fileID)
	}
	if response.Code == 605 {
		return DirectDownload{FileID: fileID, Balance: c.account.Transfer, Status: "not_enough_transfer"}, fmt.Errorf("not enough chomikuj mobile transfer: balance %d", c.account.Transfer)
	}
	if response.FileURL == "" {
		return DirectDownload{FileID: fileID, Balance: c.account.Transfer, Status: fmt.Sprintf("code_%d", response.Code)}, fmt.Errorf("mobile download returned empty FileUrl, code %d", response.Code)
	}
	_ = c.refreshAccount(ctx)
	return DirectDownload{URL: response.FileURL, FileID: fileID, Name: response.Name, Balance: c.account.Transfer, Status: "OK", Unlimited: c.account.HasUnlimitedTransfer}, nil
}

func (c *MobileClient) refreshAccount(ctx context.Context) error {
	endpoint := "api/v3/account/info"
	request, err := c.newJSONRequest(ctx, http.MethodGet, endpoint, nil, nil, c.mobileToken(endpoint, ""))
	if err != nil {
		return err
	}
	if err := c.doJSON(request, &c.account); err != nil {
		return fmt.Errorf("mobile account info: %w", err)
	}
	return nil
}

func (c *MobileClient) newJSONRequest(ctx context.Context, method, endpoint string, params url.Values, body []byte, token string) (*http.Request, error) {
	requestURL := c.baseURL + "/" + endpoint
	if len(params) > 0 {
		requestURL += "?" + params.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, requestURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create mobile request: %w", err)
	}
	request.Header.Set("User-Agent", "android/3.61 (chomikarr; Google Pixel 6)")
	request.Header.Set("api-key", c.apiKey)
	request.Header.Set("Token", token)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return request, nil
}

func (c *MobileClient) doJSON(request *http.Request, target any) error {
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send mobile request: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("read mobile response: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("mobile request failed with status %d: %s", response.StatusCode, strings.TrimSpace(string(data)))
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode mobile response: %w", err)
	}
	return nil
}

func (c *MobileClient) mobileToken(endpoint, suffix string) string {
	hash := md5.Sum([]byte(endpoint + suffix + mobileSalt))
	return hex.EncodeToString(hash[:])
}

func mobileFileID(fileURL string) (string, error) {
	decoded, err := url.QueryUnescape(fileURL)
	if err != nil {
		decoded = fileURL
	}
	match := chomikujFileIDPattern.FindStringSubmatch(decoded)
	if len(match) != 2 {
		return "", fmt.Errorf("cannot extract chomikuj mobile FileId from URL: %s", fileURL)
	}
	return match[1], nil
}
