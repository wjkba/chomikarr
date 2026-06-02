package chomikuj

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultSOAPEndpoint = "http://box.chomikuj.pl/services/ChomikBoxService.svc"

type SOAPClient struct {
	endpoint   string
	login      string
	passHash   string
	token      string
	hamsterID  string
	httpClient *http.Client
}

type DirectDownload struct {
	URL       string `json:"url"`
	FileID    string `json:"file_id"`
	Name      string `json:"name"`
	Agreement string `json:"agreement,omitempty"`
	Cost      int64  `json:"cost"`
	Balance   int64  `json:"balance"`
	Status    string `json:"status"`
	Accepted  bool   `json:"accepted"`
	HamsterID string `json:"hamster_id,omitempty"`
	Unlimited bool   `json:"unlimited,omitempty"`
}

func NewSOAPClient(login, password string) *SOAPClient {
	return NewSOAPClientWithEndpoint(login, password, defaultSOAPEndpoint)
}

func NewSOAPClientWithEndpoint(login, password, endpoint string) *SOAPClient {
	if endpoint == "" {
		endpoint = defaultSOAPEndpoint
	}
	hash := md5.Sum([]byte(password))
	return &SOAPClient{
		endpoint: endpoint,
		login:    login,
		passHash: hex.EncodeToString(hash[:]),
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (c *SOAPClient) Auth(ctx context.Context) error {
	if c.login == "" || c.passHash == "" {
		return fmt.Errorf("missing chomikuj credentials")
	}

	body := soapEnvelope(fmt.Sprintf(`<Auth xmlns="http://chomikuj.pl/"><name>%s</name><passHash>%s</passHash><ver>4</ver><client><name>chomikbox</name><version>2.0.5</version></client></Auth>`, xmlEscape(c.login), c.passHash))
	parsed, err := c.postSOAP(ctx, "http://chomikuj.pl/IChomikBoxService/Auth", body)
	if err != nil {
		return err
	}
	if !strings.EqualFold(parsed.authStatus, "OK") {
		return fmt.Errorf("chomikbox auth failed: %s", parsed.authStatus)
	}
	if parsed.token == "" {
		return fmt.Errorf("chomikbox auth returned empty token")
	}
	c.token = parsed.token
	c.hamsterID = parsed.hamsterID
	return nil
}

func (c *SOAPClient) ResolveDownloadURL(ctx context.Context, fileURL string) (DirectDownload, error) {
	if c.token == "" {
		if err := c.Auth(ctx); err != nil {
			return DirectDownload{}, err
		}
	}

	fileID, err := chomikujFileID(fileURL)
	if err != nil {
		return DirectDownload{}, err
	}

	result, err := c.download(ctx, fileID, "", 0)
	if err != nil {
		return DirectDownload{}, err
	}
	result.HamsterID = c.hamsterID
	if result.URL != "" {
		return result, nil
	}
	if result.Agreement == "" || result.Cost <= 0 {
		return result, fmt.Errorf("chomikbox download did not return URL or agreement info")
	}
	if result.Balance < result.Cost {
		return result, fmt.Errorf("not enough chomikuj transfer: need %d, balance %d", result.Cost, result.Balance)
	}

	accepted, err := c.download(ctx, fileID, result.Agreement, result.Cost)
	if err != nil {
		return DirectDownload{}, err
	}
	accepted.Accepted = true
	accepted.HamsterID = c.hamsterID
	if accepted.URL == "" {
		return accepted, fmt.Errorf("chomikbox accepted agreement but returned empty URL")
	}
	return accepted, nil
}

func (c *SOAPClient) download(ctx context.Context, fileID, agreementName string, cost int64) (DirectDownload, error) {
	agreement := ""
	if agreementName != "" {
		agreement = fmt.Sprintf(`<agreementInfo><AgreementInfo><name>%s</name><cost>%d</cost></AgreementInfo></agreementInfo>`, xmlEscape(agreementName), cost)
	}
	body := soapEnvelope(fmt.Sprintf(`<Download xmlns="http://chomikuj.pl/"><token>%s</token><sequence><stamp>123456789</stamp><part>0</part><count>1</count></sequence><disposition>download</disposition><list><DownloadReqEntry><id>%s</id>%s</DownloadReqEntry></list></Download>`, xmlEscape(c.token), xmlEscape(fileID), agreement))
	parsed, err := c.postSOAP(ctx, "http://chomikuj.pl/IChomikBoxService/Download", body)
	if err != nil {
		return DirectDownload{}, err
	}
	if !strings.EqualFold(parsed.downloadStatus, "OK") {
		return DirectDownload{}, fmt.Errorf("chomikbox download failed: %s", parsed.downloadStatus)
	}
	if len(parsed.files) == 0 {
		return DirectDownload{}, fmt.Errorf("chomikbox download returned no files")
	}
	file := parsed.files[0]
	return DirectDownload{URL: file.url, FileID: file.id, Name: file.name, Agreement: file.agreementName, Cost: file.cost, Balance: parsed.balance, Status: parsed.downloadStatus}, nil
}

func (c *SOAPClient) postSOAP(ctx context.Context, action string, body []byte) (soapParsedResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return soapParsedResponse{}, fmt.Errorf("create SOAP request: %w", err)
	}
	request.Header.Set("SOAPAction", action)
	request.Header.Set("Content-Encoding", "identity")
	request.Header.Set("Content-Type", "text/xml;charset=utf-8")
	request.Header.Set("Connection", "Keep-Alive")
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("Accept-Language", "pl-PL,en,*")
	request.Header.Set("User-Agent", "Mozilla/5.0")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return soapParsedResponse{}, fmt.Errorf("send SOAP request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return soapParsedResponse{}, fmt.Errorf("SOAP request failed with status %d", response.StatusCode)
	}
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return soapParsedResponse{}, fmt.Errorf("read SOAP response: %w", err)
	}
	return parseSOAPResponse(data)
}

func soapEnvelope(body string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>` + body + `</s:Body></s:Envelope>`)
}

func chomikujFileID(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid chomikuj URL: %s", rawURL)
	}
	if !strings.Contains(strings.ToLower(parsed.Host), "chomikuj.pl") {
		return "", fmt.Errorf("unsupported chomikuj host: %s", parsed.Host)
	}
	fileID := parsed.EscapedPath()
	if fileID == "" || fileID == "/" {
		return "", fmt.Errorf("missing chomikuj file path")
	}
	return fileID, nil
}

type soapParsedResponse struct {
	authStatus     string
	downloadStatus string
	token          string
	hamsterID      string
	balance        int64
	files          []soapFileEntry
}

type soapFileEntry struct {
	id            string
	url           string
	name          string
	cost          int64
	agreementName string
}

func parseSOAPResponse(data []byte) (soapParsedResponse, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var parsed soapParsedResponse
	var stack []string
	var current *soapFileEntry
	var inAgreement bool

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return soapParsedResponse{}, fmt.Errorf("parse SOAP XML: %w", err)
		}
		switch value := token.(type) {
		case xml.StartElement:
			name := value.Name.Local
			stack = append(stack, name)
			if name == "FileEntry" {
				parsed.files = append(parsed.files, soapFileEntry{})
				current = &parsed.files[len(parsed.files)-1]
			}
			if name == "agreementInfo" {
				inAgreement = true
			}
		case xml.EndElement:
			name := value.Name.Local
			if name == "FileEntry" {
				current = nil
			}
			if name == "agreementInfo" {
				inAgreement = false
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			text := strings.TrimSpace(string(value))
			if text == "" || len(stack) == 0 {
				continue
			}
			name := stack[len(stack)-1]
			switch {
			case name == "status" && containsLocal(stack, "AuthResult"):
				parsed.authStatus = text
			case name == "status" && containsLocal(stack, "DownloadResult"):
				parsed.downloadStatus = text
			case name == "token" && containsLocal(stack, "AuthResult"):
				parsed.token = text
			case name == "hamsterId" && containsLocal(stack, "AuthResult"):
				parsed.hamsterID = text
			case name == "extra" && containsLocal(stack, "accountBalance"):
				parsed.balance = parseInt64(text)
			case current != nil && name == "id":
				current.id = text
			case current != nil && name == "url":
				current.url = text
			case current != nil && name == "name" && inAgreement:
				current.agreementName = text
			case current != nil && name == "name":
				current.name = text
			case current != nil && name == "cost":
				current.cost = parseInt64(text)
			}
		}
	}
	return parsed, nil
}

func parseInt64(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

func containsLocal(stack []string, name string) bool {
	for _, item := range stack {
		if item == name {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func xmlEscape(value string) string {
	var buffer bytes.Buffer
	_ = xml.EscapeText(&buffer, []byte(value))
	return buffer.String()
}
