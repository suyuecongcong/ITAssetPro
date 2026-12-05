package util

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type directoryRoundTrip func(*http.Request) (*http.Response, error)

func (f directoryRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGetAllWeComUserIDs(t *testing.T) {
	for _, tc := range []struct {
		name           string
		pages          []string
		wantError      bool
		wantConfigHint bool
	}{
		{"complete paginated directory", []string{`{"errcode":0,"next_cursor":"page2","dept_user":[{"userid":"Alice"}]}`, `{"errcode":0,"next_cursor":"","dept_user":[{"userid":"Bob"}]}`}, false, false},
		{"permission denied", []string{`{"errcode":48002,"errmsg":"api forbidden"}`}, true, true},
		{"failed second page", []string{`{"errcode":0,"next_cursor":"page2","dept_user":[{"userid":"Alice"}]}`, `{"errcode":60011,"errmsg":"no permission"}`}, true, false},
		{"uncomparable open IDs", []string{`{"errcode":0,"dept_user":[{"open_userid":"opaque"}]}`}, true, false},
		{"missing payload", []string{`{"errcode":0}`}, true, false},
		{"cursor loop", []string{`{"errcode":0,"next_cursor":"page2","dept_user":[]}`, `{"errcode":0,"next_cursor":"page2","dept_user":[]}`}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := wechatHTTPClient
			t.Cleanup(func() { wechatHTTPClient = previous })
			calls := 0
			wechatHTTPClient = &http.Client{Transport: directoryRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != "POST" || r.URL.Path != "/cgi-bin/user/list_id" {
					t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				var body struct {
					Cursor string `json:"cursor"`
					Limit  int    `json:"limit"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				wantCursor := ""
				if calls > 0 {
					wantCursor = "page2"
				}
				if body.Cursor != wantCursor || body.Limit != 10000 {
					t.Fatalf("request body=%#v", body)
				}
				if calls >= len(tc.pages) {
					t.Fatal("directory pagination did not terminate")
				}
				payload := tc.pages[calls]
				calls++
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
			})}
			client := NewWeChatClient(WeChatConfig{})
			client.accessToken = "test-token"
			client.tokenExpire = time.Now().Add(time.Hour)
			ids, err := client.GetAllUserIDs()
			if (err != nil) != tc.wantError {
				t.Fatalf("ids=%v err=%v", ids, err)
			}
			if tc.wantError && ids != nil {
				t.Fatal("partial directory returned on failure")
			}
			if tc.wantConfigHint && (!strings.Contains(err.Error(), "WECOM_CONTACT_SECRET") || !strings.Contains(err.Error(), "wechat.contact_secret")) {
				t.Fatalf("permission failure does not identify the separate contact credential setting: %v", err)
			}
			if !tc.wantError && (len(ids) != 2 || !ids["alice"] || !ids["bob"]) {
				t.Fatalf("directory=%v", ids)
			}
			if calls != len(tc.pages) {
				t.Fatalf("read %d pages want %d", calls, len(tc.pages))
			}
		})
	}
}

func TestWeComDirectoryUsesSeparateContactCredential(t *testing.T) {
	previous := wechatHTTPClient
	t.Cleanup(func() { wechatHTTPClient = previous })
	tokenRequested := false
	wechatHTTPClient = &http.Client{Transport: directoryRoundTrip(func(r *http.Request) (*http.Response, error) {
		payload := ""
		switch r.URL.Path {
		case "/cgi-bin/gettoken":
			tokenRequested = true
			if r.URL.Query().Get("corpsecret") != "contact-test-secret" {
				t.Fatal("directory used messaging credential")
			}
			payload = `{"errcode":0,"access_token":"contacts-token","expires_in":7200}`
		case "/cgi-bin/user/list_id":
			if r.URL.Query().Get("access_token") != "contacts-token" {
				t.Fatal("directory used messaging access token")
			}
			payload = `{"errcode":0,"dept_user":[{"userid":"owner"}]}`
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
	})}
	client := NewWeChatClient(WeChatConfig{CorpID: "test-corp", Secret: "message-test-secret", ContactSecret: "contact-test-secret"})
	client.accessToken = "messaging-token"
	client.tokenExpire = time.Now().Add(time.Hour)
	ids, err := client.GetAllUserIDs()
	if err != nil {
		t.Fatal(err)
	}
	if !tokenRequested || !ids["owner"] {
		t.Fatalf("directory=%v, tokenRequested=%v", ids, tokenRequested)
	}
	if client.accessToken != "messaging-token" {
		t.Fatal("directory request changed messaging token")
	}
}
