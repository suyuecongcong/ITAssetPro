package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const newPurchaseFileLimit = 10 << 20

var errNewPurchaseAttachment = errors.New("申请附件不存在、重复、已提交或不属于本人，请重新上传")

type NewPurchaseHandler struct{}

func NewNewPurchaseHandler() *NewPurchaseHandler { return &NewPurchaseHandler{} }

func (h *NewPurchaseHandler) Templates(c *gin.Context) {
	var files []model.NewPurchaseAttachment
	if err := model.DB.Omit("data").Where("is_template = ?", true).Order("created_at DESC").Find(&files).Error; err != nil {
		util.InternalError(c, "读取模板失败")
		return
	}
	util.Success(c, files)
}

func (h *NewPurchaseHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, newPurchaseFileLimit+(1<<20))
	if err := c.Request.ParseMultipartForm(newPurchaseFileLimit); err != nil {
		util.BadRequest(c, "请选择附件，每个附件不能超过10MB")
		return
	}
	if c.Request.MultipartForm != nil {
		defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
	}
	kind := c.PostForm("kind")
	if kind != "template" && kind != "application" {
		util.BadRequest(c, "附件类型错误")
		return
	}
	if kind == "template" && !middleware.HasRole(c, model.RoleAdmin) && !middleware.HasRole(c, model.RoleITEngineer) {
		util.Forbidden(c, "仅管理员和IT工程师可以上传新购模板")
		return
	}
	file, err := c.FormFile("file")
	if err != nil || file.Size <= 0 || file.Size > newPurchaseFileLimit {
		util.BadRequest(c, "请选择附件，每个附件不能超过10MB")
		return
	}
	name := filepath.Base(strings.ReplaceAll(file.Filename, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	if name == "" || len(name) > 255 {
		util.BadRequest(c, "附件名称无效")
		return
	}
	src, err := file.Open()
	if err != nil {
		util.BadRequest(c, "读取附件失败")
		return
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, newPurchaseFileLimit+1))
	if err != nil || len(data) == 0 || len(data) > newPurchaseFileLimit {
		util.BadRequest(c, "附件为空或超过10MB")
		return
	}
	attachment := model.NewPurchaseAttachment{ID: util.GenerateID(), OwnerID: middleware.GetCurrentUserID(c), IsTemplate: kind == "template", Name: name, Size: int64(len(data)), Data: data}
	if err := model.DB.Create(&attachment).Error; err != nil {
		util.InternalError(c, "保存附件失败")
		return
	}
	util.Success(c, attachment)
}

func (h *NewPurchaseHandler) Download(c *gin.Context) {
	var file model.NewPurchaseAttachment
	if err := model.DB.First(&file, "id = ?", c.Param("id")).Error; err != nil {
		util.NotFound(c, "附件不存在")
		return
	}
	if !file.IsTemplate && file.OwnerID != middleware.GetCurrentUserID(c) {
		var wf model.WorkflowInstance
		if file.WorkflowID == "" || model.DB.Preload("Steps").First(&wf, "id = ?", file.WorkflowID).Error != nil || !canAccessWorkflowForCurrentUser(c, &wf) {
			util.Forbidden(c, "无权下载该附件")
			return
		}
	}
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(file.Name))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "application/octet-stream", file.Data)
}

func (h *NewPurchaseHandler) Create(c *gin.Context) {
	var req struct {
		Description   string   `json:"description"`
		DepartmentID  string   `json:"department_id"`
		AttachmentIDs []string `json:"attachment_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "申请参数错误")
		return
	}
	req.Description = strings.TrimSpace(req.Description)
	if req.Description == "" || len(req.Description) > 10000 || len(req.AttachmentIDs) == 0 || len(req.AttachmentIDs) > 5 {
		util.BadRequest(c, "请填写新购需求并上传1至5个申请附件")
		return
	}
	userID := middleware.GetCurrentUserID(c)
	deptID, _ := model.GetUserDepartmentID(userID)
	if req.DepartmentID != "" {
		selected, err := strconv.ParseInt(req.DepartmentID, 10, 64)
		depts, deptErr := model.GetUserAllDepartmentIDs(userID)
		valid := false
		for _, id := range depts {
			if selected == id {
				valid = true
			}
		}
		if err != nil || deptErr != nil || !valid {
			util.BadRequest(c, "请选择本人所属的处理部门")
			return
		}
		deptID = selected
	}
	if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeNewPurchase); err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	id, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败")
		return
	}
	var attachments []model.NewPurchaseAttachment
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		seen := map[int64]bool{}
		for _, value := range req.AttachmentIDs {
			fileID, parseErr := strconv.ParseInt(value, 10, 64)
			if parseErr != nil || fileID <= 0 || seen[fileID] {
				return errNewPurchaseAttachment
			}
			seen[fileID] = true
			var file model.NewPurchaseAttachment
			if operationErr := tx.Omit("data").First(&file, "id = ? AND owner_id = ? AND is_template = ? AND workflow_id = ?", fileID, userID, false, "").Error; operationErr != nil {
				return errNewPurchaseAttachment
			}
			attachments = append(attachments, file)
		}
		wf := model.WorkflowInstance{ID: id, AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeNewPurchase, CurrentStep: 2, TotalSteps: 2, CurrentRole: model.RoleITEngineer, Status: model.WorkflowStatusPending, InitiatorID: userID, FormData: model.FormData{"description": req.Description, "department_id": fmt.Sprint(deptID), "attachments": attachments}}
		if operationErr := tx.Create(&wf).Error; operationErr != nil {
			return operationErr
		}
		now := time.Now()
		step := model.WorkflowStep{ID: util.GenerateID(), InstanceID: id, StepNo: 1, Role: model.RoleEmployee, HandlerID: &userID, Action: model.StepActionApprove, Comment: "提交新购申请", HandledAt: &now}
		if operationErr := tx.Create(&step).Error; operationErr != nil {
			return operationErr
		}
		for _, file := range attachments {
			result := tx.Model(&model.NewPurchaseAttachment{}).Where("id = ? AND workflow_id = ?", file.ID, "").Update("workflow_id", id)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errNewPurchaseAttachment
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errNewPurchaseAttachment) {
			util.BadRequest(c, err.Error())
		} else {
			util.InternalError(c, "提交新购失败，请稍后重试")
		}
		return
	}
	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), id)
		}
	})
	util.Success(c, gin.H{"workflow_id": id})
}

func (h *WorkflowHandler) NewPurchasePage(c *gin.Context) {
	var wf model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Preload("Steps").First(&wf, "id = ?", c.Param("id")).Error; err != nil || wf.BusinessType != model.BusinessTypeNewPurchase {
		util.NotFound(c, "新购流程不存在")
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &wf) {
		return
	}
	var files []model.NewPurchaseAttachment
	if err := model.DB.Omit("data").Where("workflow_id = ?", wf.ID).Find(&files).Error; err != nil {
		util.InternalError(c, "读取申请附件失败")
		return
	}
	var user model.User
	model.DB.First(&user, middleware.GetCurrentUserID(c))
	roles := middleware.GetCurrentRoles(c)
	canConfirm := false
	for _, role := range roles {
		if wf.Status == model.WorkflowStatusPending && canHandleWorkflowStep(&wf, role) {
			canConfirm = true
		}
	}
	c.HTML(http.StatusOK, "workflow_new_purchase.html", gin.H{"title": util.TitleWithSystemName("新购申请"), "workflow": &wf, "attachments": files, "role": middleware.GetCurrentRole(c), "roles": roles, "user": user, "roles_str": strings.Join(roles, ","), "can_confirm": canConfirm})
}
