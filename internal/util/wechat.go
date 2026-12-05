package util

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// WeChatConfig 企业微信配置
type WeChatConfig struct {
	CorpID        string
	AgentID       int
	Secret        string
	ContactSecret string
}

// WeChatClient 企业微信客户端
type WeChatClient struct {
	config        WeChatConfig
	accessToken   string
	tokenExpire   time.Time
	jsAPITicket   string
	ticketExpire  time.Time
	mutex         sync.RWMutex
	contactClient *WeChatClient
}

var (
	defaultWeChatClient     *WeChatClient
	defaultWeChatClientLock sync.RWMutex

	// ErrWeChatClientNotInitialized indicates the default client was not initialized before use.
	ErrWeChatClientNotInitialized = errors.New("wechat client not initialized")
)

var wechatHTTPClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
	},
}

// wechatRequestError keeps transport diagnostics without exposing credential-bearing request URLs.
func wechatRequestError(operation string, err error) error {
	var requestErr *url.Error
	for errors.As(err, &requestErr) {
		err = requestErr.Err
	}
	return fmt.Errorf("%s: %w", operation, err)
}

// InitDefaultWeChatClient sets the default reusable WeChat client instance.
func InitDefaultWeChatClient(config WeChatConfig) {
	defaultWeChatClientLock.Lock()
	defer defaultWeChatClientLock.Unlock()
	defaultWeChatClient = NewWeChatClient(config)
}

// GetDefaultWeChatClient returns the initialized default WeChat client.
func GetDefaultWeChatClient() (*WeChatClient, error) {
	defaultWeChatClientLock.RLock()
	defer defaultWeChatClientLock.RUnlock()
	if defaultWeChatClient == nil {
		return nil, ErrWeChatClientNotInitialized
	}
	return defaultWeChatClient, nil
}

// NewWeChatClient 创建企业微信客户端
func NewWeChatClient(config WeChatConfig) *WeChatClient {
	client := &WeChatClient{
		config: config,
	}
	if config.ContactSecret != "" {
		client.contactClient = NewWeChatClient(WeChatConfig{CorpID: config.CorpID, Secret: config.ContactSecret})
	}
	return client
}

// AccessTokenResponse 获取access_token响应
type AccessTokenResponse struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// GetAccessToken 获取access_token
func (c *WeChatClient) GetAccessToken() (string, error) {
	c.mutex.RLock()
	if c.accessToken != "" && time.Now().Before(c.tokenExpire) {
		token := c.accessToken
		c.mutex.RUnlock()
		return token, nil
	}
	c.mutex.RUnlock()

	c.mutex.Lock()
	defer c.mutex.Unlock()

	// 双重检查
	if c.accessToken != "" && time.Now().Before(c.tokenExpire) {
		return c.accessToken, nil
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=%s&corpsecret=%s",
		c.config.CorpID, c.config.Secret)

	resp, err := wechatHTTPClient.Get(url)
	if err != nil {
		return "", wechatRequestError("failed to get access token", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var result AccessTokenResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if result.ErrCode != 0 {
		return "", fmt.Errorf("wechat api error: %d - %s", result.ErrCode, result.ErrMsg)
	}

	c.accessToken = result.AccessToken
	c.tokenExpire = time.Now().Add(time.Duration(result.ExpiresIn-300) * time.Second)

	return c.accessToken, nil
}

// jsapiTicketResponse 获取jsapi_ticket响应
type jsapiTicketResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Ticket  string `json:"ticket"`
	Expires int    `json:"expires_in"`
}

// GetJSAPITicket 获取 jsapi_ticket（用于前端 wx.config）
func (c *WeChatClient) GetJSAPITicket() (string, error) {
	c.mutex.RLock()
	if c.jsAPITicket != "" && time.Now().Before(c.ticketExpire) {
		ticket := c.jsAPITicket
		c.mutex.RUnlock()
		return ticket, nil
	}
	c.mutex.RUnlock()

	token, err := c.GetAccessToken()
	if err != nil {
		return "", err
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.jsAPITicket != "" && time.Now().Before(c.ticketExpire) {
		return c.jsAPITicket, nil
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/get_jsapi_ticket?access_token=%s", token)
	resp, err := wechatHTTPClient.Get(url)
	if err != nil {
		return "", wechatRequestError("failed to get jsapi_ticket", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var result jsapiTicketResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}
	if result.ErrCode != 0 {
		return "", fmt.Errorf("wechat api error: %d - %s", result.ErrCode, result.ErrMsg)
	}

	c.jsAPITicket = result.Ticket
	c.ticketExpire = time.Now().Add(time.Duration(result.Expires-300) * time.Second)
	return c.jsAPITicket, nil
}

// JSConfig 用于前端 wx.config 的签名参数
type JSConfig struct {
	AppID     string `json:"appId"`
	Timestamp int64  `json:"timestamp"`
	NonceStr  string `json:"nonceStr"`
	Signature string `json:"signature"`
}

// BuildJSConfig 生成 JS-SDK 配置签名
func (c *WeChatClient) BuildJSConfig(url string) (*JSConfig, error) {
	ticket, err := c.GetJSAPITicket()
	if err != nil {
		return nil, err
	}
	nonceStr := fmt.Sprintf("nonce-%d", time.Now().UnixNano())
	timestamp := time.Now().Unix()
	raw := fmt.Sprintf("jsapi_ticket=%s&noncestr=%s&timestamp=%d&url=%s", ticket, nonceStr, timestamp, url)
	h := sha1.Sum([]byte(raw))
	signature := hex.EncodeToString(h[:])
	return &JSConfig{
		AppID:     c.config.CorpID,
		Timestamp: timestamp,
		NonceStr:  nonceStr,
		Signature: signature,
	}, nil
}

// BuildOAuthURL 构造企业微信网页授权链接
func (c *WeChatClient) BuildOAuthURL(redirectURL, state, scope string) (string, error) {
	if redirectURL == "" {
		return "", fmt.Errorf("redirect url is required")
	}
	scope = strings.TrimSpace(scope)
	if scope == "" {
		scope = "snsapi_base"
	}
	escaped := url.QueryEscape(redirectURL)
	return fmt.Sprintf("https://open.weixin.qq.com/connect/oauth2/authorize?appid=%s&redirect_uri=%s&response_type=code&scope=%s&state=%s&agentid=%d#wechat_redirect",
		c.config.CorpID, escaped, scope, state, c.config.AgentID), nil
}

// BuildWebLoginURL 构造企业微信网页登录（扫码）链接
func (c *WeChatClient) BuildWebLoginURL(redirectURL, state string) (string, error) {
	if redirectURL == "" {
		return "", fmt.Errorf("redirect url is required")
	}
	escaped := url.QueryEscape(redirectURL)
	return fmt.Sprintf("https://open.work.weixin.qq.com/wwopen/sso/qrConnect?appid=%s&agentid=%d&redirect_uri=%s&state=%s",
		c.config.CorpID, c.config.AgentID, escaped, state), nil
}

// OAuthUserInfo 企业微信网页授权获取的用户信息
type OAuthUserInfo struct {
	ErrCode    int    `json:"errcode"`
	ErrMsg     string `json:"errmsg"`
	UserID     string `json:"UserId"`
	OpenID     string `json:"OpenId"`
	DeviceID   string `json:"DeviceId"`
	UserTicket string `json:"user_ticket"`
	ExpiresIn  int    `json:"expires_in"`
}

// GetUserIDByCode 通过网页授权 code 换取企业微信用户ID
func (c *WeChatClient) GetUserIDByCode(code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", fmt.Errorf("code is required")
	}
	token, err := c.GetAccessToken()
	if err != nil {
		return "", err
	}
	reqURL := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/auth/getuserinfo?access_token=%s&code=%s", token, url.QueryEscape(code))
	resp, err := wechatHTTPClient.Get(reqURL)
	if err != nil {
		return "", wechatRequestError("failed to get userinfo", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var info OAuthUserInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}
	if info.ErrCode != 0 {
		return "", fmt.Errorf("wechat api error: %d - %s", info.ErrCode, info.ErrMsg)
	}
	if info.UserID != "" {
		return info.UserID, nil
	}
	if info.OpenID != "" {
		return info.OpenID, nil
	}
	return "", fmt.Errorf("empty userid/openid from wechat")
}

// TemplateCard 模板卡片消息，兼容 text_notice 与 button_interaction
type TemplateCard struct {
	CardType              string              `json:"card_type"`
	Source                *CardSource         `json:"source,omitempty"`
	MainTitle             *MainTitle          `json:"main_title,omitempty"`
	EmphasisContent       *EmphasisContent    `json:"emphasis_content,omitempty"`
	QuoteArea             *QuoteArea          `json:"quote_area,omitempty"`
	SubTitleText          string              `json:"sub_title_text,omitempty"`
	HorizontalContentList []HorizontalContent `json:"horizontal_content_list,omitempty"`
	JumpList              []JumpItem          `json:"jump_list,omitempty"`
	ButtonList            []Button            `json:"button_list,omitempty"`
	CardAction            *CardAction         `json:"card_action,omitempty"`
}

// NormalizeTemplateCard sets default style for template cards (e.g. source and card type).
func NormalizeTemplateCard(card TemplateCard) TemplateCard {
	if strings.TrimSpace(card.CardType) == "" {
		card.CardType = "text_notice"
	}
	if card.Source == nil {
		card.Source = &CardSource{Desc: GetSystemName(), DescColor: 1}
		return card
	}
	if strings.TrimSpace(card.Source.Desc) == "" {
		card.Source.Desc = GetSystemName()
	}
	if card.Source.DescColor == 0 {
		card.Source.DescColor = 1
	}
	return card
}

// CardSource 卡片来源信息
type CardSource struct {
	IconURL   string `json:"icon_url,omitempty"`
	Desc      string `json:"desc,omitempty"`
	DescColor int    `json:"desc_color,omitempty"`
}

// MainTitle 主标题
type MainTitle struct {
	Title string `json:"title"`
	Desc  string `json:"desc,omitempty"`
}

// EmphasisContent 关键数据显示
type EmphasisContent struct {
	Title string `json:"title,omitempty"`
	Desc  string `json:"desc,omitempty"`
}

// QuoteArea 引用区域
type QuoteArea struct {
	Type      int    `json:"type,omitempty"`
	URL       string `json:"url,omitempty"`
	AppID     string `json:"appid,omitempty"`
	PagePath  string `json:"pagepath,omitempty"`
	Title     string `json:"title,omitempty"`
	QuoteText string `json:"quote_text,omitempty"`
}

// HorizontalContent 横向内容
type HorizontalContent struct {
	Type    int    `json:"type,omitempty"`
	KeyName string `json:"keyname"`
	Value   string `json:"value,omitempty"`
	URL     string `json:"url,omitempty"`
	MediaID string `json:"media_id,omitempty"`
	UserID  string `json:"userid,omitempty"`
}

// JumpItem 跳转信息
type JumpItem struct {
	Type     int    `json:"type,omitempty"`
	Title    string `json:"title"`
	URL      string `json:"url,omitempty"`
	AppID    string `json:"appid,omitempty"`
	PagePath string `json:"pagepath,omitempty"`
}

// Button 按钮
type Button struct {
	Text string `json:"text"`
	Key  string `json:"key"`
	URL  string `json:"url,omitempty"`
}

// CardAction 卡片点击动作
type CardAction struct {
	Type     int    `json:"type"`
	URL      string `json:"url,omitempty"`
	AppID    string `json:"appid,omitempty"`
	PagePath string `json:"pagepath,omitempty"`
}

// TemplateCardMessage 模板卡片消息
type TemplateCardMessage struct {
	ToUser       string       `json:"touser"`
	MsgType      string       `json:"msgtype"`
	AgentID      int          `json:"agentid"`
	TemplateCard TemplateCard `json:"template_card"`
}

// SendResponse 发送消息响应
type SendResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	MsgID   string `json:"msgid"`
}

// SendTemplateCard 发送模板卡片消息
func (c *WeChatClient) SendTemplateCard(toUser string, card TemplateCard) (*SendResponse, error) {
	token, err := c.GetAccessToken()
	if err != nil {
		return nil, err
	}

	card = NormalizeTemplateCard(card)

	msg := TemplateCardMessage{
		ToUser:       toUser,
		MsgType:      "template_card",
		AgentID:      c.config.AgentID,
		TemplateCard: card,
	}

	jsonData, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal message: %w", err)
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token=%s", token)
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, wechatRequestError("failed to send message", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result SendResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if result.ErrCode != 0 {
		return &result, fmt.Errorf("wechat api error: %d - %s", result.ErrCode, result.ErrMsg)
	}

	return &result, nil
}

// NewsArticle 图文消息文章
type NewsArticle struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url,omitempty"`
	PicURL      string `json:"picurl,omitempty"`
}

// NewsMessage 图文消息
type NewsMessage struct {
	ToUser  string `json:"touser"`
	MsgType string `json:"msgtype"`
	AgentID int    `json:"agentid"`
	News    struct {
		Articles []NewsArticle `json:"articles"`
	} `json:"news"`
}

// SendNewsMessage 发送图文消息
func (c *WeChatClient) SendNewsMessage(toUser string, articles []NewsArticle) (*SendResponse, error) {
	token, err := c.GetAccessToken()
	if err != nil {
		return nil, err
	}

	msg := NewsMessage{
		ToUser:  toUser,
		MsgType: "news",
		AgentID: c.config.AgentID,
	}
	msg.News.Articles = articles

	jsonData, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal message: %w", err)
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token=%s", token)
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, wechatRequestError("failed to send message", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result SendResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if result.ErrCode != 0 {
		return &result, fmt.Errorf("wechat api error: %d - %s", result.ErrCode, result.ErrMsg)
	}

	return &result, nil
}

// WeChatSimpleUser 企业微信精简成员信息
type WeChatSimpleUser struct {
	UserID     string `json:"userid"`
	Name       string `json:"name"`
	Department []int  `json:"department"`
	OpenUserID string `json:"open_userid"`
}

// UserSimpleListResponse 企业微信精简成员列表响应
type UserSimpleListResponse struct {
	ErrCode  int                `json:"errcode"`
	ErrMsg   string             `json:"errmsg"`
	UserList []WeChatSimpleUser `json:"userlist"`
}

// WeChatDetailUser 企业微信详细成员信息
type WeChatDetailUser struct {
	UserID         string `json:"userid"`
	Name           string `json:"name"`
	Department     []int  `json:"department"`
	MainDepartment int    `json:"main_department"`
	Email          string `json:"email"`
	Mobile         string `json:"mobile"`
	OpenUserID     string `json:"open_userid"`
	Status         int    `json:"status"` // 1=已激活 2=已禁用 4=未激活 5=退出企业
}

// UserDetailListResponse 企业微信详细成员列表响应
type UserDetailListResponse struct {
	ErrCode  int                `json:"errcode"`
	ErrMsg   string             `json:"errmsg"`
	UserList []WeChatDetailUser `json:"userlist"`
}

// WeChatDepartment 企业微信部门信息
type WeChatDepartment struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID int    `json:"parentid"`
	Order    int    `json:"order"`
}

// DepartmentListResponse 企业微信部门列表响应
type DepartmentListResponse struct {
	ErrCode    int                `json:"errcode"`
	ErrMsg     string             `json:"errmsg"`
	Department []WeChatDepartment `json:"department"`
}

func decodeWeComDirectoryResponse(body []byte, result any) error {
	var status struct {
		ErrCode *int   `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &status); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}
	if status.ErrCode == nil {
		return fmt.Errorf("企微通讯录响应缺少状态码")
	}
	if *status.ErrCode != 0 {
		return fmt.Errorf("wechat api error: %d - %s", *status.ErrCode, status.ErrMsg)
	}
	if err := json.Unmarshal(body, result); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}
	return nil
}

// GetDepartmentList 获取部门及其子部门列表
func (c *WeChatClient) GetDepartmentList(id int) (*DepartmentListResponse, error) {
	token, err := c.GetAccessToken()
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/department/list?access_token=%s", token)
	if id > 0 {
		url = fmt.Sprintf("%s&id=%d", url, id)
	}

	resp, err := wechatHTTPClient.Get(url)
	if err != nil {
		return nil, wechatRequestError("failed to get department list", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result DepartmentListResponse
	if err := decodeWeComDirectoryResponse(body, &result); err != nil {
		return nil, err
	}
	if result.Department == nil {
		return nil, fmt.Errorf("企微部门列表响应缺少部门数据")
	}

	return &result, nil
}

// GetDepartmentSimpleList 获取部门成员精简列表
func (c *WeChatClient) GetDepartmentSimpleList(departmentID int) (*UserSimpleListResponse, error) {
	if departmentID <= 0 {
		return nil, fmt.Errorf("invalid department id: %d", departmentID)
	}

	token, err := c.GetAccessToken()
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/user/simplelist?access_token=%s&department_id=%d", token, departmentID)
	resp, err := wechatHTTPClient.Get(url)
	if err != nil {
		return nil, wechatRequestError("failed to get department members", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result UserSimpleListResponse
	if err := decodeWeComDirectoryResponse(body, &result); err != nil {
		return nil, err
	}
	if result.UserList == nil {
		return nil, fmt.Errorf("企微成员列表响应缺少成员数据")
	}

	return &result, nil
}

// GetDepartmentDetailList 获取部门成员详细列表（包含邮箱、手机等信息）
func (c *WeChatClient) GetDepartmentDetailList(departmentID int) (*UserDetailListResponse, error) {
	if departmentID <= 0 {
		return nil, fmt.Errorf("invalid department id: %d", departmentID)
	}

	token, err := c.GetAccessToken()
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/user/list?access_token=%s&department_id=%d", token, departmentID)
	resp, err := wechatHTTPClient.Get(url)
	if err != nil {
		return nil, wechatRequestError("failed to get department detail members", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result UserDetailListResponse
	if err := decodeWeComDirectoryResponse(body, &result); err != nil {
		return nil, err
	}
	if result.UserList == nil {
		return nil, fmt.Errorf("企微成员列表响应缺少成员数据")
	}

	return &result, nil
}

// SendWorkflowNotification 发送工作流通知
func (c *WeChatClient) SendWorkflowNotification(toUser, title, subTitle string, contents []HorizontalContent, handleURL string) (*SendResponse, error) {
	card := TemplateCard{
		CardType: "button_interaction",
		MainTitle: &MainTitle{
			Title: title,
		},
		SubTitleText:          subTitle,
		HorizontalContentList: contents,
		ButtonList: []Button{
			{
				Text: "去处理",
				Key:  "handle",
				URL:  handleURL,
			},
		},
	}

	return c.SendTemplateCard(toUser, card)
}

// SendConfirmNotification 发送确认通知（带确认/拒绝按钮）
func (c *WeChatClient) SendConfirmNotification(toUser, title, subTitle string, contents []HorizontalContent, confirmKey, rejectKey string) (*SendResponse, error) {
	card := TemplateCard{
		CardType: "button_interaction",
		MainTitle: &MainTitle{
			Title: title,
		},
		SubTitleText:          subTitle,
		HorizontalContentList: contents,
		ButtonList: []Button{
			{
				Text: "确认",
				Key:  confirmKey,
			},
			{
				Text: "拒绝",
				Key:  rejectKey,
			},
		},
	}

	return c.SendTemplateCard(toUser, card)
}

// TextMessage 文本消息
type TextMessage struct {
	ToUser  string      `json:"touser"`
	MsgType string      `json:"msgtype"`
	AgentID int         `json:"agentid"`
	Text    TextContent `json:"text"`
}

// TextContent 文本内容
type TextContent struct {
	Content string `json:"content"`
}

// SendTextMessage 发送文本消息
func (c *WeChatClient) SendTextMessage(toUser, content string) (*SendResponse, error) {
	token, err := c.GetAccessToken()
	if err != nil {
		return nil, err
	}

	msg := TextMessage{
		ToUser:  toUser,
		MsgType: "text",
		AgentID: c.config.AgentID,
		Text: TextContent{
			Content: content,
		},
	}

	jsonData, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal message: %w", err)
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token=%s", token)
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, wechatRequestError("failed to send message", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result SendResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if result.ErrCode != 0 {
		return &result, fmt.Errorf("wechat api error: %d - %s", result.ErrCode, result.ErrMsg)
	}

	return &result, nil
}
