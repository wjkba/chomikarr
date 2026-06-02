package chomikuj

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMobileClientResolveDownloadURLUsesTransferBalance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account/login":
			if r.Header.Get("api-key") != "0" {
				t.Fatalf("expected initial api-key 0, got %q", r.Header.Get("api-key"))
			}
			expectToken(t, r, "api/v3/account/login", `{"AccountName":"user","Password":"password"}`)
			body := readRequestBody(t, r)
			if body != `{"AccountName":"user","Password":"password"}` {
				t.Fatalf("unexpected login body %q", body)
			}
			_, _ = w.Write([]byte(`{"ApiKey":"api123","AccountId":42,"AccountName":"user"}`))
		case "/api/v3/account/info":
			if r.Header.Get("api-key") != "api123" {
				t.Fatalf("expected logged api-key, got %q", r.Header.Get("api-key"))
			}
			expectToken(t, r, "api/v3/account/info", "")
			_, _ = w.Write([]byte(`{"Transfer":3145728,"HasUnlimitedTransfer":false,"Points":0,"PointsAvailable":false}`))
		case "/api/v3/files/download":
			if got := r.URL.Query().Get("FileId"); got != "8796557856" {
				t.Fatalf("unexpected FileId %q", got)
			}
			expectToken(t, r, "api/v3/files/download", "?FileId=8796557856")
			_, _ = w.Write([]byte(`{"Code":0,"FileUrl":"https://download.chomikuj.pl/mobile-file","Name":"Movie.avi"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewMobileClientWithBaseURL("user", "password", server.URL)
	direct, err := client.ResolveDownloadURL(context.Background(), "https://chomikuj.pl/the.ville/Pami*c4*99tniki,8796557856.avi(video)")
	if err != nil {
		t.Fatalf("ResolveDownloadURL returned error: %v", err)
	}
	if direct.URL != "https://download.chomikuj.pl/mobile-file" || direct.FileID != "8796557856" || direct.Balance != 3145728 {
		t.Fatalf("unexpected direct download: %#v", direct)
	}
}

func TestMobileFileID(t *testing.T) {
	got, err := mobileFileID("https://chomikuj.pl/user/folder/File,1234567890.mp4(video)")
	if err != nil {
		t.Fatalf("mobileFileID returned error: %v", err)
	}
	if got != "1234567890" {
		t.Fatalf("mobileFileID = %q", got)
	}
}

func expectToken(t *testing.T, r *http.Request, endpoint, suffix string) {
	t.Helper()
	expectedHash := md5.Sum([]byte(endpoint + suffix + mobileSalt))
	expected := hex.EncodeToString(expectedHash[:])
	if got := r.Header.Get("Token"); !strings.EqualFold(got, expected) {
		t.Fatalf("unexpected token for %s: got %q expected %q", endpoint, got, expected)
	}
}
