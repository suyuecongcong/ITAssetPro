package util

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWeComDirectoryResponsesRequireCompletePayloads(t *testing.T) {
	for _, method := range []string{"departments", "simple members", "detailed members"} {
		field := "userlist"
		if method == "departments" {
			field = "department"
		}
		for _, tc := range []struct {
			name      string
			payload   string
			wantError bool
		}{
			{"missing list", `{"errcode":0}`, true},
			{"null list", `{"errcode":0,"` + field + `":null}`, true},
			{"missing status", `{"` + field + `":[]}`, true},
			{"explicit empty list", `{"errcode":0,"` + field + `":[]}`, false},
		} {
			t.Run(method+"/"+tc.name, func(t *testing.T) {
				previous := wechatHTTPClient
				t.Cleanup(func() { wechatHTTPClient = previous })
				wechatHTTPClient = &http.Client{Transport: directoryRoundTrip(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.payload))}, nil
				})}
				client := NewWeChatClient(WeChatConfig{})
				client.accessToken, client.tokenExpire = "test-access-token", time.Now().Add(time.Hour)
				var err error
				switch method {
				case "departments":
					_, err = client.GetDepartmentList(1)
				case "simple members":
					_, err = client.GetDepartmentSimpleList(1)
				default:
					_, err = client.GetDepartmentDetailList(1)
				}
				if (err != nil) != tc.wantError {
					t.Fatalf("payload=%s, error=%v, wantError=%t", tc.payload, err, tc.wantError)
				}
			})
		}
	}
}

func TestWeComDepartmentRequestsUseConfiguredHTTPClient(t *testing.T) {
	for _, tc := range []struct {
		name    string
		path    string
		payload string
		call    func(*WeChatClient) error
	}{
		{"departments", "/cgi-bin/department/list", `{"errcode":0,"department":[{"id":1,"name":"公司"}]}`, func(c *WeChatClient) error {
			response, err := c.GetDepartmentList(1)
			if err == nil && (len(response.Department) != 1 || response.Department[0].Name != "公司") {
				t.Fatal("department response was not decoded")
			}
			return err
		}},
		{"simple members", "/cgi-bin/user/simplelist", `{"errcode":0,"userlist":[{"userid":"employee","department":[1]}]}`, func(c *WeChatClient) error {
			response, err := c.GetDepartmentSimpleList(1)
			if err == nil && (len(response.UserList) != 1 || response.UserList[0].UserID != "employee") {
				t.Fatal("simple member response was not decoded")
			}
			return err
		}},
		{"detailed members", "/cgi-bin/user/list", `{"errcode":0,"userlist":[{"userid":"employee","department":[1],"main_department":1,"status":1}]}`, func(c *WeChatClient) error {
			response, err := c.GetDepartmentDetailList(1)
			if err == nil && (len(response.UserList) != 1 || response.UserList[0].MainDepartment != 1) {
				t.Fatal("detailed member response was not decoded")
			}
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous, previousDefault := wechatHTTPClient, http.DefaultClient
			t.Cleanup(func() { wechatHTTPClient, http.DefaultClient = previous, previousDefault })
			http.DefaultClient = &http.Client{Transport: directoryRoundTrip(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("unexpected default HTTP client")
			})}
			wechatHTTPClient = &http.Client{Timeout: time.Second, Transport: directoryRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Path != tc.path || r.URL.Query().Get("access_token") != "test-access-token" {
					t.Fatalf("unexpected request method or path: %s %s", r.Method, r.URL.Path)
				}
				key := "department_id"
				if tc.path == "/cgi-bin/department/list" {
					key = "id"
				}
				if r.URL.Query().Get(key) != "1" {
					t.Fatal("department ID was not passed")
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.payload))}, nil
			})}
			client := NewWeChatClient(WeChatConfig{})
			client.accessToken, client.tokenExpire = "test-access-token", time.Now().Add(time.Hour)
			if err := tc.call(client); err != nil {
				t.Fatalf("configured HTTP client was not used: %v", err)
			}
		})
	}
}

func TestWeChatNetworkErrorsDoNotExposeCredentials(t *testing.T) {
	for _, tc := range []struct {
		name      string
		needToken bool
		call      func(*WeChatClient) error
	}{
		{"access token", true, func(c *WeChatClient) error { _, err := c.GetAccessToken(); return err }},
		{"JS SDK ticket", false, func(c *WeChatClient) error { _, err := c.GetJSAPITicket(); return err }},
		{"OAuth", false, func(c *WeChatClient) error { _, err := c.GetUserIDByCode("test-oauth-code"); return err }},
		{"departments", false, func(c *WeChatClient) error { _, err := c.GetDepartmentList(1); return err }},
		{"simple members", false, func(c *WeChatClient) error { _, err := c.GetDepartmentSimpleList(1); return err }},
		{"detailed members", false, func(c *WeChatClient) error { _, err := c.GetDepartmentDetailList(1); return err }},
		{"complete directory", false, func(c *WeChatClient) error { _, err := c.GetAllUserIDs(); return err }},
		{"template message", false, func(c *WeChatClient) error { _, err := c.SendTemplateCard("test-user", TemplateCard{}); return err }},
		{"news message", false, func(c *WeChatClient) error { _, err := c.SendNewsMessage("test-user", nil); return err }},
		{"text message", false, func(c *WeChatClient) error { _, err := c.SendTextMessage("test-user", "test"); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous, previousDefault := wechatHTTPClient, http.DefaultClient
			t.Cleanup(func() { wechatHTTPClient, http.DefaultClient = previous, previousDefault })
			networkErr := errors.New("network path unavailable")
			wechatHTTPClient = &http.Client{Transport: directoryRoundTrip(func(*http.Request) (*http.Response, error) { return nil, networkErr })}
			http.DefaultClient = wechatHTTPClient
			client := NewWeChatClient(WeChatConfig{CorpID: "test-corp", Secret: "test-corporate-secret"})
			if !tc.needToken {
				client.accessToken, client.tokenExpire = "test-access-token", time.Now().Add(time.Hour)
			}
			err := tc.call(client)
			if !errors.Is(err, networkErr) {
				t.Fatalf("network error cause was not preserved: %v", err)
			}
			for _, sensitive := range []string{"test-access-token", "test-corporate-secret", "test-oauth-code", "access_token=", "corpsecret="} {
				if strings.Contains(err.Error(), sensitive) {
					t.Fatal("network error exposed request credentials")
				}
			}
		})
	}
}
