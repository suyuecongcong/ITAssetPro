package util

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// GetAllUserIDs reads the enterprise-wide contact-sync inventory, never a
// department-scoped listing. Contact-sync permission is required by WeCom.
// An incomplete response must not be interpreted as employee departures.
func (c *WeChatClient) GetAllUserIDs() (map[string]bool, error) {
	if c.contactClient != nil {
		return c.contactClient.GetAllUserIDs()
	}
	token, err := c.GetAccessToken()
	if err != nil {
		return nil, err
	}
	endpoint := "https://qyapi.weixin.qq.com/cgi-bin/user/list_id?access_token=" + url.QueryEscape(token)
	ids := make(map[string]bool)
	cursor := ""
	seen := make(map[string]bool)
	for {
		if seen[cursor] {
			return nil, fmt.Errorf("通讯录分页游标重复")
		}
		seen[cursor] = true
		body, _ := json.Marshal(struct {
			Cursor string `json:"cursor"`
			Limit  int    `json:"limit"`
		}{cursor, 10000})
		resp, err := wechatHTTPClient.Post(endpoint, "application/json", bytes.NewReader(body))
		if err != nil {
			return nil, wechatRequestError("获取完整通讯录失败", err)
		}
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("获取完整通讯录 HTTP %d", resp.StatusCode)
		}
		var result struct {
			ErrCode    *int   `json:"errcode"`
			ErrMsg     string `json:"errmsg"`
			NextCursor string `json:"next_cursor"`
			DeptUser   *[]struct {
				UserID string `json:"userid"`
			} `json:"dept_user"`
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, fmt.Errorf("解析完整通讯录失败: %w", err)
		}
		if result.ErrCode == nil {
			return nil, fmt.Errorf("完整通讯录缺少响应状态")
		}
		if *result.ErrCode != 0 {
			if *result.ErrCode == 48002 {
				return nil, fmt.Errorf("当前凭据无权读取完整成员ID列表，企业微信错误 48002: %s；请配置 wechat.contact_secret 或 WECOM_CONTACT_SECRET，使用企微后台「管理工具 → 通讯录同步」的 Secret", result.ErrMsg)
			}
			return nil, fmt.Errorf("完整通讯录核验失败，企业微信错误 %d: %s", *result.ErrCode, result.ErrMsg)
		}
		if result.DeptUser == nil {
			return nil, fmt.Errorf("完整通讯录缺少成员列表")
		}
		for _, entry := range *result.DeptUser {
			id := strings.ToLower(strings.TrimSpace(entry.UserID))
			if id == "" {
				return nil, fmt.Errorf("完整通讯录未返回可核对的 userid，不能判定离职")
			}
			ids[id] = true
		}
		if result.NextCursor == "" {
			return ids, nil
		}
		cursor = result.NextCursor
	}
}
