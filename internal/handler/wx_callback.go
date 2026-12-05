package handler

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// WxCallbackHandler 企业微信回调处理器
type WxCallbackHandler struct{}

// NewWxCallbackHandler 创建企业微信回调处理器
func NewWxCallbackHandler() *WxCallbackHandler {
	return &WxCallbackHandler{}
}

// WxCallbackMessage 企业微信回调消息
type WxCallbackMessage struct {
	XMLName      xml.Name `xml:"xml"`
	ToUserName   string   `xml:"ToUserName"`
	FromUserName string   `xml:"FromUserName"`
	CreateTime   int64    `xml:"CreateTime"`
	MsgType      string   `xml:"MsgType"`
	Event        string   `xml:"Event"`
	EventKey     string   `xml:"EventKey"`
	TaskId       string   `xml:"TaskId"`
	AgentID      int      `xml:"AgentID"`
}

func resolveLocalUserIDByWeComID(wecomUserID string) (int64, bool) {
	wecomUserID = strings.TrimSpace(wecomUserID)
	if wecomUserID == "" {
		return 0, false
	}

	var wxUser model.WxUser
	if err := model.DB.Where("wx_user_id = ?", wecomUserID).First(&wxUser).Error; err == nil && wxUser.UserID > 0 {
		return wxUser.UserID, true
	}

	var user model.User
	if err := model.DB.Where("wx_user_id = ?", wecomUserID).First(&user).Error; err == nil && user.ID > 0 {
		return user.ID, true
	}
	if err := model.DB.Where("username = ?", wecomUserID).First(&user).Error; err == nil && user.ID > 0 {
		return user.ID, true
	}

	return 0, false
}

// Verify 验证企业微信回调URL
func (h *WxCallbackHandler) Verify(c *gin.Context) {
	msgSignature := c.Query("msg_signature")
	timestamp := c.Query("timestamp")
	nonce := c.Query("nonce")
	echostr := c.Query("echostr")

	cfg := config.GetConfig()
	token := cfg.WeChat.Token

	if h.verifySignature(token, timestamp, nonce, echostr, msgSignature) {
		c.String(200, echostr)
	} else {
		c.String(403, "verification failed")
	}
}

// verifySignature 验证签名
func (h *WxCallbackHandler) verifySignature(token, timestamp, nonce, echostr, signature string) bool {
	arr := []string{token, timestamp, nonce, echostr}
	sort.Strings(arr)
	str := strings.Join(arr, "")
	hash := sha1.Sum([]byte(str))
	return hex.EncodeToString(hash[:]) == signature
}

// Callback 处理企业微信回调
func (h *WxCallbackHandler) Callback(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		util.BadRequest(c, "读取请求体失败")
		return
	}

	var msg WxCallbackMessage
	if err := xml.Unmarshal(body, &msg); err != nil {
		util.BadRequest(c, "解析XML失败")
		return
	}

	// 处理不同类型的事件
	switch msg.Event {
	case "template_card_event":
		h.handleTemplateCardEvent(c, &msg)
	default:
		c.String(200, "success")
	}
}

// handleTemplateCardEvent 处理模板卡片事件
func (h *WxCallbackHandler) handleTemplateCardEvent(c *gin.Context, msg *WxCallbackMessage) {
	eventKey := msg.EventKey

	switch {
	case strings.HasPrefix(eventKey, "confirm_borrow_"):
		h.handleConfirmBorrow(c, msg)
	case strings.HasPrefix(eventKey, "confirm_return_"):
		h.handleConfirmReturn(c, msg)
	case strings.HasPrefix(eventKey, "reject_"):
		h.handleReject(c, msg)
	default:
		c.String(200, "success")
	}
}

// handleConfirmBorrow 处理确认领用
func (h *WxCallbackHandler) handleConfirmBorrow(c *gin.Context, msg *WxCallbackMessage) {
	// 从EventKey中解析资产ID
	// 格式: confirm_borrow_<asset_id>
	parts := strings.Split(msg.EventKey, "_")
	if len(parts) < 3 {
		c.String(200, "success")
		return
	}
	assetIDStr := parts[len(parts)-1]
	assetID, err := strconv.ParseInt(strings.TrimSpace(assetIDStr), 10, 64)
	if err != nil || assetID <= 0 {
		c.String(200, "success")
		return
	}

	// 查找用户
	localUserID, ok := resolveLocalUserIDByWeComID(msg.FromUserName)
	if !ok {
		c.String(200, "success")
		return
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, assetID).Error; err != nil {
		c.String(200, "success")
		return
	}
	if asset.Status != model.ITAssetStatusPendingAccept || asset.PendingUserID == nil {
		c.String(200, "success")
		return
	}
	if *asset.PendingUserID != localUserID {
		c.String(200, "success")
		return
	}

	fromUserID := asset.ResponsibleUserID
	fromDeptID := asset.ResponsibleDepartmentID
	toUserID := *asset.PendingUserID

	asset.ResponsibleUserID = asset.PendingUserID
	asset.ResponsibleDepartmentID = asset.PendingDepartmentID
	asset.Location = asset.PendingLocation
	asset.PendingUserID = nil
	asset.PendingDepartmentID = nil
	asset.PendingLocation = ""
	asset.Status = model.ITAssetStatusInUse
	asset.UpdatedAt = time.Now()

	if err := model.DB.Save(&asset).Error; err != nil {
		c.String(200, "success")
		return
	}

	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   model.ITFlowTypeOutbound,
		FromUserID: fromUserID,
		ToUserID:   &toUserID,
		FromDeptID: fromDeptID,
		ToDeptID:   asset.ResponsibleDepartmentID,
		OperatorID: localUserID,
		Reason:     "企业微信确认领用",
	}
	model.DB.Create(&flow)

	c.String(200, "success")
}

// handleConfirmReturn 处理确认归还
func (h *WxCallbackHandler) handleConfirmReturn(c *gin.Context, msg *WxCallbackMessage) {
	c.String(200, "success")
}

// handleReject 处理拒绝
func (h *WxCallbackHandler) handleReject(c *gin.Context, msg *WxCallbackMessage) {
	// 支持：reject_borrow_<asset_id> 或 reject_<asset_id>
	parts := strings.Split(msg.EventKey, "_")
	if len(parts) < 2 {
		c.String(200, "success")
		return
	}
	assetIDStr := parts[len(parts)-1]
	assetID, err := strconv.ParseInt(strings.TrimSpace(assetIDStr), 10, 64)
	if err != nil || assetID <= 0 {
		c.String(200, "success")
		return
	}

	localUserID, ok := resolveLocalUserIDByWeComID(msg.FromUserName)
	if !ok {
		c.String(200, "success")
		return
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, assetID).Error; err != nil {
		c.String(200, "success")
		return
	}
	if asset.Status != model.ITAssetStatusPendingAccept || asset.PendingUserID == nil {
		c.String(200, "success")
		return
	}
	if *asset.PendingUserID != localUserID {
		c.String(200, "success")
		return
	}

	fromUserID := asset.ResponsibleUserID
	fromDeptID := asset.ResponsibleDepartmentID

	asset.PendingUserID = nil
	asset.PendingDepartmentID = nil
	asset.PendingLocation = ""
	asset.Status = model.ITAssetStatusIdle
	asset.UpdatedAt = time.Now()

	if err := model.DB.Save(&asset).Error; err != nil {
		c.String(200, "success")
		return
	}

	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   model.ITFlowTypeOutbound,
		FromUserID: fromUserID,
		FromDeptID: fromDeptID,
		OperatorID: localUserID,
		Reason:     "企业微信拒绝领用",
	}
	model.DB.Create(&flow)

	c.String(200, "success")
}
