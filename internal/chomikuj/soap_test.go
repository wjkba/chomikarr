package chomikuj

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSOAPClientAuthAndResolveDownloadURL(t *testing.T) {
	actions := make([]string, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := r.Header.Get("SOAPAction")
		actions = append(actions, action)
		body := readRequestBody(t, r)
		switch action {
		case "http://chomikuj.pl/IChomikBoxService/Auth":
			if !strings.Contains(body, `<name>user</name>`) || !strings.Contains(body, `<passHash>5f4dcc3b5aa765d61d8327deb882cf99</passHash>`) {
				t.Fatalf("unexpected auth body:\n%s", body)
			}
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><AuthResult xmlns="http://chomikuj.pl/"><status xmlns="http://chomikuj.pl">OK</status><token xmlns="http://chomikuj.pl">token123</token><hamsterId xmlns="http://chomikuj.pl">42</hamsterId></AuthResult></s:Body></s:Envelope>`))
		case "http://chomikuj.pl/IChomikBoxService/Download":
			if !strings.Contains(body, `<token>token123</token>`) || !strings.Contains(body, `<id>/user/Movie,1.mkv(video)</id>`) {
				t.Fatalf("unexpected download body:\n%s", body)
			}
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><DownloadResult xmlns="http://chomikuj.pl/"><status xmlns="http://chomikuj.pl">OK</status><accountBalance><transfer><extra>999</extra></transfer></accountBalance><files><FileEntry><id>/user/Movie,1.mkv(video)</id><name>Movie.mkv</name><cost>0</cost><url>https://download.chomikuj.pl/file</url></FileEntry></files></DownloadResult></s:Body></s:Envelope>`))
		default:
			t.Fatalf("unexpected SOAP action %q", action)
		}
	}))
	defer server.Close()

	client := NewSOAPClientWithEndpoint("user", "password", server.URL)
	direct, err := client.ResolveDownloadURL(context.Background(), "https://chomikuj.pl/user/Movie,1.mkv(video)")
	if err != nil {
		t.Fatalf("ResolveDownloadURL returned error: %v", err)
	}
	if direct.URL != "https://download.chomikuj.pl/file" || direct.Name != "Movie.mkv" || direct.HamsterID != "42" {
		t.Fatalf("unexpected direct download: %#v", direct)
	}
	if len(actions) != 2 {
		t.Fatalf("expected auth and download actions, got %#v", actions)
	}
}

func TestSOAPClientAcceptsAgreementWhenBalanceAllows(t *testing.T) {
	downloadCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("SOAPAction") {
		case "http://chomikuj.pl/IChomikBoxService/Auth":
			_, _ = w.Write([]byte(`<Envelope><Body><AuthResult><status>OK</status><token>token123</token><hamsterId>42</hamsterId></AuthResult></Body></Envelope>`))
		case "http://chomikuj.pl/IChomikBoxService/Download":
			downloadCalls++
			body := readRequestBody(t, r)
			if downloadCalls == 1 {
				_, _ = w.Write([]byte(`<Envelope><Body><DownloadResult><status>OK</status><accountBalance><transfer><extra>100</extra></transfer></accountBalance><files><FileEntry><id>/user/Paid,1.mkv(video)</id><name>Paid.mkv</name><cost>50</cost><url></url><agreementInfo><AgreementInfo><name>transfer</name><cost>50</cost></AgreementInfo></agreementInfo></FileEntry></files></DownloadResult></Body></Envelope>`))
				return
			}
			if !strings.Contains(body, `<agreementInfo><AgreementInfo><name>transfer</name><cost>50</cost></AgreementInfo></agreementInfo>`) {
				t.Fatalf("expected agreement info in second download body:\n%s", body)
			}
			_, _ = w.Write([]byte(`<Envelope><Body><DownloadResult><status>OK</status><accountBalance><transfer><extra>50</extra></transfer></accountBalance><files><FileEntry><id>/user/Paid,1.mkv(video)</id><name>Paid.mkv</name><cost>50</cost><url>https://download.chomikuj.pl/paid</url></FileEntry></files></DownloadResult></Body></Envelope>`))
		}
	}))
	defer server.Close()

	client := NewSOAPClientWithEndpoint("user", "password", server.URL)
	direct, err := client.ResolveDownloadURL(context.Background(), "https://chomikuj.pl/user/Paid,1.mkv(video)")
	if err != nil {
		t.Fatalf("ResolveDownloadURL returned error: %v", err)
	}
	if direct.URL != "https://download.chomikuj.pl/paid" || !direct.Accepted {
		t.Fatalf("unexpected direct download: %#v", direct)
	}
	if downloadCalls != 2 {
		t.Fatalf("expected two download calls, got %d", downloadCalls)
	}
}

func readRequestBody(t *testing.T, r *http.Request) string {
	t.Helper()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(data)
}
