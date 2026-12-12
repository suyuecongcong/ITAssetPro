package router

import (
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"time"

	"ITAssetPro/internal/handler"
	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
	"ITAssetPro/web"

	"github.com/gin-gonic/gin"
)

// SetupRouter 设置路由
func SetupRouter(r *gin.Engine) {
	// 加载模板（包含根目录与子目录）
	funcMap := template.FuncMap{
		"safe": func(s string) template.HTML {
			return template.HTML(s)
		},
		"safeURL": func(s string) template.URL {
			return template.URL(s)
		},
		"json": func(v interface{}) template.JS {
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
		"toJson": func(v interface{}) template.JS {
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
		"hasRole": func(roles []string, role string) bool {
			for _, r := range roles {
				if r == role {
					return true
				}
			}
			return false
		},
		"hasAnyRole": func(roles []string, candidates ...string) bool {
			if len(roles) == 0 || len(candidates) == 0 {
				return false
			}
			for _, c := range candidates {
				for _, r := range roles {
					if r == c {
						return true
					}
				}
			}
			return false
		},
		"systemName": util.GetSystemName,
	}

	var templateFiles []string
	if err := fs.WalkDir(web.FS, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".html") {
			templateFiles = append(templateFiles, path)
		}
		return nil
	}); err != nil {
		panic(err)
	}
	if len(templateFiles) == 0 {
		panic("no html templates found under embedded templates")
	}
	sort.Strings(templateFiles)

	tmpl := template.New("global").Funcs(funcMap)
	if _, err := tmpl.ParseFS(web.FS, templateFiles...); err != nil {
		panic(err)
	}
	r.SetHTMLTemplate(tmpl)

	// 静态文件
	staticSub, err := fs.Sub(web.FS, "static")
	if err != nil {
		panic(err)
	}
	r.StaticFS("/static", http.FS(staticSub))
	r.StaticFileFS("/favicon.ico", "favicon.ico", http.FS(staticSub))

	// 创建处理器
	authHandler := handler.NewAuthHandler()
	dashboardHandler := handler.NewDashboardHandler()
	assetHandler := handler.NewAssetHandler()
	generalAssetHandler := handler.NewGeneralAssetHandler()
	adminHandler := handler.NewAdminHandler()
	supplierHandler := handler.NewSupplierHandler()
	inventoryHandler := handler.NewInventoryHandler()
	workflowHandler := handler.NewWorkflowHandler()
	repairHandler := handler.NewRepairHandler()
	userHandler := handler.NewUserHandler()
	departmentHandler := handler.NewDepartmentHandler()
	wxCallbackHandler := handler.NewWxCallbackHandler()
	chatHandler := handler.NewChatHandler()
	chatActionHandler := handler.NewChatActionHandler()
	tailwindHandler := handler.NewTailwindHandler()
	toolHandler := handler.NewToolHandler()
	licenseHandler := handler.NewLicenseHandler()
	intangibleAssetHandler := handler.NewIntangibleAssetHandler()
	adminAssetHandler := handler.NewAdminAssetHandler()
	generalRepairHandler := handler.NewGeneralRepairHandler()
	openAPIHandler := handler.NewOpenAPIHandler()

	// 公开路由
	public := r.Group("")
	{
		public.GET("/.well-known/appspecific/com.chrome.devtools.json", func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		})
		public.GET("/", func(c *gin.Context) {
			c.Redirect(http.StatusFound, "/login")
		})
		public.GET("/login", authHandler.LoginPage)
		public.GET("/login/wecom", authHandler.WeComLogin)
		public.GET("/login/wecom/callback", authHandler.WeComCallback)
		public.GET("/login/wecom/web", authHandler.WeComWebLogin)
		public.GET("/login/wecom/web/callback", authHandler.WeComWebCallback)
		public.POST("/api/login", middleware.LoginRateLimit(), authHandler.Login)
		public.GET("/logout", authHandler.Logout)
		// 企业微信 JS-SDK 签名（供外部 H5 调用，不要求登录态）
		public.GET("/api/wecom/jsconfig", handler.GetWeComJSConfig)
		public.GET("/assets/:id", middleware.OptionalJWT(), assetHandler.DetailPage)
		public.GET("/assets/:id/repairs", middleware.OptionalJWT(), assetHandler.DetailPage)
		public.GET("/asset-receive/:assetNo/:eventId", middleware.IPRateLimit(10, time.Minute), assetHandler.ReceiveConfirmPage)
		public.POST("/asset-receive/:assetNo/:eventId/confirm", middleware.IPRateLimit(5, time.Minute), assetHandler.ReceiveConfirm)
		public.POST("/asset-receive/:assetNo/:eventId/cancel", middleware.IPRateLimit(5, time.Minute), assetHandler.ReceiveCancel)
		public.GET("/asset-receive/batch/:eventId", middleware.IPRateLimit(10, time.Minute), assetHandler.BatchReceivePage)
		public.POST("/asset-receive/batch/:eventId/confirm", middleware.IPRateLimit(5, time.Minute), assetHandler.BatchReceiveConfirm)
		public.POST("/asset-receive/batch/:eventId/cancel", middleware.IPRateLimit(5, time.Minute), assetHandler.BatchReceiveCancel)

		// 企业微信回调
		public.GET("/wx/callback", wxCallbackHandler.Verify)
		public.POST("/wx/callback", wxCallbackHandler.Callback)
		// API 开放平台
		openAPI := r.Group("/open/v1")
		openAPI.Use(middleware.APIKeyAuth())
		{
			// GET 查询接口
			openAPI.GET("/assets", middleware.RequireScope(model.ScopeAssetsRead), openAPIHandler.ListAssets)
			openAPI.GET("/assets/count", middleware.RequireScope(model.ScopeAssetsRead), openAPIHandler.CountAssets)
			openAPI.GET("/assets/by-sn/:sn", middleware.RequireScope(model.ScopeAssetsRead), openAPIHandler.GetAssetBySN)
			openAPI.GET("/assets/by-sn/:sn/assignee-history", middleware.RequireScope(model.ScopeAssetAssigneeHistoryRead), openAPIHandler.ListAssetAssigneeHistory)
			openAPI.PUT("/assets/by-sn/:sn/specifications", middleware.RequireScope(model.ScopeAssetSpecificationsWrite), openAPIHandler.UpdateAssetSpecificationsBySN)
			openAPI.GET("/assets/:id", middleware.RequireScope(model.ScopeAssetsRead), openAPIHandler.GetAsset)
			openAPI.GET("/flows", middleware.RequireScope(model.ScopeFlowsRead), openAPIHandler.ListFlows)
			openAPI.GET("/flows/stats", middleware.RequireScope(model.ScopeFlowsRead), openAPIHandler.FlowStats)
			openAPI.GET("/repairs", middleware.RequireScope(model.ScopeRepairsRead), openAPIHandler.ListRepairs)
			openAPI.GET("/repairs/stats", middleware.RequireScope(model.ScopeRepairsRead), openAPIHandler.RepairStats)
			openAPI.GET("/departments", middleware.RequireScope(model.ScopeDepartmentsRead), openAPIHandler.ListDepartments)
			openAPI.GET("/users", middleware.RequireScope(model.ScopeUsersRead), openAPIHandler.ListUsers)
			openAPI.GET("/suppliers", middleware.RequireScope(model.ScopeSuppliersRead), openAPIHandler.ListSuppliers)
			openAPI.GET("/inventory/plans", middleware.RequireScope(model.ScopeInventoryRead), openAPIHandler.ListInventoryPlans)
			openAPI.GET("/inventory/stats", middleware.RequireScope(model.ScopeInventoryRead), openAPIHandler.InventoryStats)
			openAPI.GET("/dashboard/finance-trend", middleware.RequireScope(model.ScopeDashboardRead), openAPIHandler.FinanceTrend)
			openAPI.GET("/dashboard/data-panel", middleware.RequireScope(model.ScopeDashboardRead), openAPIHandler.DataPanel)
			openAPI.GET("/endpoints", openAPIHandler.ListEndpoints)
			// 通用资产
			openAPI.GET("/general/items", middleware.RequireScope(model.ScopeGeneralRead), openAPIHandler.ListGeneralItems)
			openAPI.GET("/general/orders", middleware.RequireScope(model.ScopeGeneralRead), openAPIHandler.ListGeneralOrders)
			openAPI.POST("/push/general-item", middleware.RequireScope(model.ScopeGeneralWrite), openAPIHandler.PushGeneralItem)
			// 无形资产
			openAPI.GET("/intangible-assets", middleware.RequireScope(model.ScopeIntangibleRead), openAPIHandler.ListIntangibleAssets)
			openAPI.GET("/intangible-assets/expiring", middleware.RequireScope(model.ScopeIntangibleRead), openAPIHandler.GetExpiringIntangibleAssets)
			openAPI.POST("/push/intangible-asset", middleware.RequireScope(model.ScopeIntangibleWrite), openAPIHandler.PushIntangibleAsset)
			// 行政资产
			openAPI.GET("/admin-assets", middleware.RequireScope(model.ScopeAdminAssetRead), openAPIHandler.ListAdminAssets)
			openAPI.POST("/push/admin-asset", middleware.RequireScope(model.ScopeAdminAssetWrite), openAPIHandler.PushAdminAsset)
			// 工作流
			openAPI.GET("/workflows/pending", middleware.RequireScope(model.ScopeWorkflowsRead), openAPIHandler.ListPendingWorkflows)
			openAPI.GET("/workflows/stats", middleware.RequireScope(model.ScopeWorkflowsRead), openAPIHandler.WorkflowStats)
			// 类别
			openAPI.GET("/categories", middleware.RequireScope(model.ScopeCategoriesRead), openAPIHandler.ListCategories)
			// 操作日志
			openAPI.GET("/logs", middleware.RequireScope(model.ScopeLogsRead), openAPIHandler.ListOperationLogs)
			// POST 推送接口
			openAPI.POST("/push/asset", middleware.RequireScope(model.ScopeAssetsWrite), openAPIHandler.PushAsset)
			openAPI.POST("/push/repair", middleware.RequireScope(model.ScopeRepairsWrite), openAPIHandler.PushRepair)
			openAPI.POST("/push/raw", middleware.RequireScope(model.ScopePushData), openAPIHandler.PushRawData)
			openAPI.POST("/push/supplier", middleware.RequireScope(model.ScopeSuppliersWrite), openAPIHandler.PushSupplier)
			// 设备查询（代理外部 API）
			openAPI.GET("/device/:sn", middleware.RequireScope(model.ScopeDeviceLookup), openAPIHandler.LookupDevice)
			openAPI.POST("/device/:sn/sync", middleware.RequireScope(model.ScopeDeviceLookup), openAPIHandler.SyncDevice)
			// 批量同步（供外部系统推送）
			openAPI.POST("/devices/sync-batch", middleware.RequireScope(model.ScopeDeviceLookup), openAPIHandler.SyncDevicesBatch)
		}
	}

	// 需要认证的路由
	auth := r.Group("")
	auth.Use(middleware.JWTAuth())
	{
		// 仪表盘
		auth.GET("/dashboard", dashboardHandler.Index)
		auth.GET("/api/dashboard/stats", dashboardHandler.GetStats)
		auth.GET("/api/dashboard/data-panel", dashboardHandler.GetDataPanelStats)
		auth.GET("/api/dashboard/finance-trend", dashboardHandler.GetFinanceTrend)
		auth.GET("/api/dashboard/department-costs", dashboardHandler.GetDepartmentCostStats)
		auth.GET("/api/dashboard/department-costs/export", dashboardHandler.ExportDepartmentCostStats)
		auth.GET("/api/dashboard/records/all", dashboardHandler.GetAllRecords)
		auth.GET("/api/dashboard/records/all/export", dashboardHandler.ExportAllRecords)
		auth.GET("/api/dashboard/records/inout", dashboardHandler.GetInOutRecords)
		auth.GET("/api/dashboard/records/inout/export", dashboardHandler.ExportInOutRecords)
		auth.GET("/api/dashboard/records/receive-return", dashboardHandler.GetReceiveReturnRecords)
		auth.GET("/api/dashboard/records/receive-return/export", dashboardHandler.ExportReceiveReturnRecords)
		auth.GET("/api/dashboard/records/scrap", dashboardHandler.GetScrapRecords)
		auth.GET("/api/dashboard/records/scrap/export", dashboardHandler.ExportScrapRecords)
		auth.GET("/api/dashboard/records/maintenance", dashboardHandler.GetMaintenanceRecords)
		auth.GET("/api/dashboard/records/maintenance/export", dashboardHandler.ExportMaintenanceRecords)
		auth.GET("/suppliers", supplierHandler.ListPage)
		auth.GET("/api/suppliers", supplierHandler.List)
		auth.POST("/api/suppliers", supplierHandler.Create)
		auth.PUT("/api/suppliers/:id", supplierHandler.Update)

		// 当前用户
		auth.GET("/api/me", authHandler.GetCurrentUser)
		auth.GET("/api/user/departments", userHandler.GetCurrentUserDepartments)
		auth.POST("/api/me/change-password", userHandler.ChangePassword)
		auth.GET("/api/regions", userHandler.ListRegions)
		auth.GET("/api/storage-locations", userHandler.ListStorageLocations)
		auth.GET("/api/role-labels", adminHandler.GetRoleLabels)
		auth.GET("/api/categories", adminHandler.ListCategories)
		// 资产管理
		auth.GET("/assets", assetHandler.ListPage)
		auth.GET("/general-assets", generalAssetHandler.ListPage)
		auth.GET("/api/assets", assetHandler.List)
		auth.GET("/api/assets/code-suggestion", assetHandler.GetAssetCodeSuggestion)
		auth.GET("/api/assets/model-suggestions", assetHandler.GetAssetModelSuggestions)
		auth.GET("/api/assets/pending-returns", assetHandler.GetPendingReturns)
		auth.GET("/api/assets/pending-accept", assetHandler.GetPendingAccept)
		auth.GET("/api/assets/:id", assetHandler.Get)
		auth.GET("/api/assets/export/template", assetHandler.ExportTemplate)
		auth.GET("/api/assets/export", assetHandler.ExportData)
		auth.GET("/api/assets/labels", assetHandler.LabelData)
		auth.POST("/api/assets/import", assetHandler.Import)
		auth.POST("/api/assets", assetHandler.Create)
		auth.PUT("/api/assets/:id", assetHandler.Update)
		auth.DELETE("/api/assets/:id", assetHandler.Delete)
		auth.POST("/api/assets/:id/allocate", assetHandler.Allocate)
		auth.POST("/api/assets/:id/status-change", assetHandler.CreateAssetStatusChange)
		auth.POST("/api/assets/allocate/batch", assetHandler.AllocateBatch)
		auth.POST("/api/assets/:id/accept", assetHandler.Accept)
		auth.POST("/api/assets/:id/request-return", assetHandler.RequestReturn)
		auth.POST("/api/assets/:id/confirm-return", assetHandler.ConfirmReturn)
		auth.GET("/api/assets/:id/flows", assetHandler.GetFlows)
		auth.GET("/api/assets/assignable/users", assetHandler.GetAssignableUsers)
		auth.GET("/api/assets/assignable/departments", assetHandler.GetAssignableDepartments)

		// 无形资产管理
		auth.GET("/api/intangible-assets", intangibleAssetHandler.List)
		auth.GET("/api/intangible-assets/expiring", intangibleAssetHandler.GetExpiringSoon)
		auth.GET("/api/intangible-assets/:id", intangibleAssetHandler.Get)
		auth.POST("/api/intangible-assets/inbound-workflow", intangibleAssetHandler.CreateInboundWorkflow)
		auth.PUT("/api/intangible-assets/:id", intangibleAssetHandler.Update)
		auth.GET("/api/intangible-assets/:id/allocations", intangibleAssetHandler.ListAllocations)
		auth.POST("/api/intangible-assets/:id/assign-workflow", intangibleAssetHandler.AssignWorkflow)
		auth.POST("/api/intangible-assets/:id/return-workflow", intangibleAssetHandler.ReturnWorkflow)
		auth.POST("/api/intangible-assets/:id/scrap-workflow", intangibleAssetHandler.ScrapWorkflow)
		auth.GET("/intangible-assets", intangibleAssetHandler.ListPage)

		// 通用资产管理
		auth.GET("/api/general-items", generalAssetHandler.ListItems)
		auth.GET("/api/general-assets/categories", generalAssetHandler.ListCategories)
		auth.GET("/api/general-assets/categories/:value/schema", generalAssetHandler.GetCategorySchema)
		auth.GET("/api/general-assets/:id/batches", generalAssetHandler.ListBatches)
		auth.GET("/api/general-assets/:id/units", generalAssetHandler.ListUnits)
		auth.GET("/api/general-assets/:id/allocations", generalAssetHandler.ListAllocations)
		auth.GET("/api/it-assets/:id/components", generalAssetHandler.ListITBoundComponents)
		auth.POST("/api/general-assets/outbound-workflows", generalAssetHandler.CreateOutboundWorkflow)
		auth.POST("/api/general-assets/return-workflows", generalAssetHandler.CreateReturnWorkflow)
		auth.POST("/api/general-items", generalAssetHandler.CreateItem)
		auth.PUT("/api/general-items/:id", generalAssetHandler.UpdateItem)
		auth.POST("/api/general-items/stock-adjust", generalAssetHandler.AdjustStock)
		auth.POST("/api/general-orders/apply", generalAssetHandler.CreateApplyOrder)
		auth.POST("/api/general-orders/assign", generalAssetHandler.CreateAssignOrder)
		auth.POST("/api/general-orders/return", generalAssetHandler.CreateReturnOrder)
		auth.GET("/api/general-orders", generalAssetHandler.ListOrders)
		auth.GET("/api/general-orders/:id", generalAssetHandler.GetOrder)
		auth.GET("/api/general-holdings/me", generalAssetHandler.GetMyHoldings)
		auth.GET("/api/general-holdings/users/:id", generalAssetHandler.GetUserHoldings)
		auth.GET("/api/general-repairs", generalRepairHandler.List)
		auth.GET("/api/general-repairs/:id", generalRepairHandler.Get)
		auth.POST("/api/general-repairs", generalRepairHandler.Create)
		auth.PUT("/api/general-repairs/:id", generalRepairHandler.Handle)
		auth.POST("/api/general-items/scrap-workflow", generalAssetHandler.CreateScrapWorkflow)
		auth.POST("/api/general-items/scrap", generalAssetHandler.Scrap)
		// 行政资产管理
		auth.GET("/api/admin-assets", adminAssetHandler.List)
		auth.GET("/api/admin-assets/:id", adminAssetHandler.Get)
		auth.PUT("/api/admin-assets/:id", adminAssetHandler.Update)
		auth.POST("/api/admin-assets/inbound-workflow", adminAssetHandler.CreateInboundWorkflow)
		auth.GET("/admin-assets", adminAssetHandler.ListPage)

		// 行政耗材管理
		auth.GET("/api/admin-consumables", adminAssetHandler.ListConsumables)
		auth.POST("/api/admin-consumables", adminAssetHandler.CreateConsumable)
		auth.PUT("/api/admin-consumables/:id", adminAssetHandler.UpdateConsumable)
		auth.POST("/api/admin-consumables/stock-adjust", adminAssetHandler.AdjustConsumableStock)
		auth.POST("/api/admin-consumables/:id/inbound-workflow", adminAssetHandler.InboundConsumableWorkflow)
		auth.POST("/api/admin-consumables/:id/return-workflow", adminAssetHandler.ReturnConsumableWorkflow)

		// 行政资产领用/退回
		auth.POST("/api/admin-assets/:id/checkout-workflow", adminAssetHandler.CheckoutFixedWorkflow)
		auth.POST("/api/admin-assets/:id/return-workflow", adminAssetHandler.ReturnFixedWorkflow)
		auth.POST("/api/admin-assets/:id/scrap-workflow", adminAssetHandler.ScrapFixedWorkflow)
		auth.POST("/api/admin-consumables/checkout-workflow", adminAssetHandler.CheckoutConsumableWorkflow)
		auth.POST("/api/admin-consumables/scrap-workflow", adminAssetHandler.ScrapConsumableWorkflow)
		auth.GET("/api/admin-flows", adminAssetHandler.ListFlows)

		// 打印列表（资产标签 & 验收转固）
		auth.GET("/print", assetHandler.PrintIndexPage)
		auth.GET("/api/print/acceptance-capitalization", assetHandler.ListAcceptanceCapitalizationPrint)
		auth.POST("/api/print/acceptance-capitalization/export", assetHandler.ExportAcceptanceCapitalizationPrint)
		auth.GET("/api/print/asset-outbound", assetHandler.ListAssetOutboundPrint)
		auth.POST("/api/print/asset-outbound/export", assetHandler.ExportAssetOutboundPrint)
		auth.GET("/api/print/asset-change/history", assetHandler.GetAssetChangeHistory)
		auth.POST("/api/print/asset-change/export", assetHandler.ExportAssetChange)
		auth.POST("/api/print/asset-change/pending", assetHandler.SetAssetChangePending)
		auth.GET("/admin/api/print-asset-change-template", adminHandler.GetPrintAssetChangeTemplate)

		// 盘点任务（员工自助）
		auth.GET("/api/inventory/tasks", inventoryHandler.GetMyInventoryTasks)
		auth.GET("/api/inventory/tasks/:id", inventoryHandler.GetInventoryTaskDetail)
		auth.GET("/api/inventory/tasks/:id/qrcode", inventoryHandler.GetMyInventoryTaskQRCode)
		auth.POST("/api/inventory/tasks/:id/complete", inventoryHandler.CompleteInventoryTask)
		auth.POST("/api/inventory/tasks/:id/confirm", inventoryHandler.ConfirmInventoryTask)
		auth.GET("/api/inventory/records/:id/photos/:kind", inventoryHandler.GetInventoryRecordPhoto)
		auth.GET("/api/inventory/check-by-asset", inventoryHandler.CheckInventoryTaskByAsset)

		// 工作流
		auth.GET("/workflow/pending", workflowHandler.PendingListPage)
		auth.GET("/workflow/purchase-entry", workflowHandler.PurchaseEntryPage)
		auth.GET("/workflow/:id/purchase-entry", workflowHandler.PurchaseEntryDetailPage)
		auth.GET("/workflow/:id/asset-receive", workflowHandler.AssetReceivePage)
		auth.GET("/workflow/:id/it-assign", workflowHandler.ITAssignPage)
		auth.GET("/workflow/:id/purchase-reimbursement", workflowHandler.PurchaseReimbursementPage)
		auth.GET("/workflow/:id/finance-card", workflowHandler.FinanceCardPage)
		auth.GET("/workflow/:id/scrap", workflowHandler.ScrapPage)
		auth.GET("/workflow/:id/new-purchase", workflowHandler.NewPurchasePage)
		purchaseHandler := handler.NewNewPurchaseHandler()
		auth.GET("/api/new-purchases/templates", purchaseHandler.Templates)
		auth.POST("/api/new-purchases/attachments", purchaseHandler.Upload)
		auth.GET("/api/new-purchases/attachments/:id", purchaseHandler.Download)
		auth.POST("/api/new-purchases", purchaseHandler.Create)
		auth.GET("/workflow/:id/repair", workflowHandler.RepairPage)
		auth.GET("/workflow/:id/return", workflowHandler.ReturnPage)
		auth.GET("/workflow/:id/general-apply", workflowHandler.GeneralApplyPage)
		auth.GET("/workflow/:id/general-assign", workflowHandler.GeneralAssignPage)
		auth.GET("/workflow/:id/general-return", workflowHandler.GeneralReturnPage)
		auth.GET("/workflow/:id/general-scrap", workflowHandler.GeneralScrapPage)
		auth.GET("/workflow/:id/admin-inbound", workflowHandler.AdminInboundPage)
		auth.GET("/workflow/:id/admin-receive", workflowHandler.AdminReceivePage)
		auth.GET("/workflow/:id/admin-finance", workflowHandler.AdminFinancePage)
		auth.GET("/workflow/:id/admin-checkout", workflowHandler.AdminCheckoutPage)
		auth.GET("/workflow/:id/admin-return", workflowHandler.AdminReturnPage)
		auth.GET("/workflow/:id/admin-scrap", workflowHandler.AdminScrapPage)
		auth.GET("/workflow/:id/admin-consumable-apply", workflowHandler.AdminConsumableApplyPage)
		auth.GET("/workflow/:id/admin-consumable-inbound", workflowHandler.AdminConsumableInboundPage)
		auth.GET("/workflow/:id/admin-consumable-return", workflowHandler.AdminConsumableReturnPage)
		auth.GET("/workflow/:id/admin-consumable-scrap", workflowHandler.AdminConsumableScrapPage)
		auth.GET("/workflow/:id/intangible-inbound", workflowHandler.IntangibleInboundPage)
		auth.GET("/workflow/:id/intangible-register", workflowHandler.IntangibleRegisterPage)
		auth.GET("/workflow/:id/intangible-finance", workflowHandler.IntangibleFinancePage)
		auth.GET("/workflow/:id/intangible-assign", workflowHandler.IntangibleAssignPage)
		auth.GET("/workflow/:id/intangible-return", workflowHandler.IntangibleReturnPage)
		auth.GET("/workflow/:id/intangible-scrap", workflowHandler.IntangibleScrapPage)
		auth.GET("/workflow/:id/general-receive", workflowHandler.GeneralPurchaseReceivePage)
		auth.GET("/workflow/:id/general-it-confirm", workflowHandler.GeneralPurchaseITConfirmPage)
		auth.GET("/workflow/:id/general-reimbursement", workflowHandler.GeneralPurchaseReimbursementPage)
		auth.GET("/workflow/:id/transfer", workflowHandler.TransferPage)
		auth.GET("/workflow/:id/warranty-expiring", workflowHandler.WarrantyExpiringPage)
		auth.GET("/workflow/:id/view", workflowHandler.GenericWorkflowPage)
		auth.GET("/api/workflow/pending", workflowHandler.GetPendingList)
		auth.GET("/api/workflow/pending-stats", workflowHandler.GetPendingStats)
		auth.GET("/api/workflow/my-asset-flows", workflowHandler.GetMyAssetFlows)
		auth.GET("/api/workflow/:id", workflowHandler.GetWorkflow)
		auth.GET("/api/workflow/:id/detail", workflowHandler.GetWorkflowDetail)
		auth.GET("/api/workflow/purchase-entry/template", workflowHandler.ExportPurchaseEntryTemplate)
		auth.POST("/api/workflow/purchase-entry/import-preview", workflowHandler.ImportPurchaseEntryPreview)
		auth.POST("/api/workflow/purchase-entry", workflowHandler.CreatePurchaseEntry)
		auth.POST("/api/workflow/:id/handle", workflowHandler.HandleStep)
		auth.GET("/api/workflow/drafts", workflowHandler.ListFormDrafts)
		auth.POST("/api/workflow/drafts", workflowHandler.SaveFormDraft)
		auth.PUT("/api/workflow/drafts/:id", workflowHandler.UpdateFormDraft)
		auth.DELETE("/api/workflow/drafts/:id", workflowHandler.DeleteFormDraft)
		auth.GET("/api/workflow/:id/delegate-candidates", workflowHandler.GetDelegateCandidates)
		auth.POST("/api/workflow/:id/delegate", workflowHandler.DelegateWorkflow)
		auth.POST("/api/workflow/:id/withdraw", workflowHandler.WithdrawWorkflow)
		auth.POST("/api/assets/:id/scrap", assetHandler.CreateScrapWorkflow)
		auth.POST("/api/assets/:id/transfer", assetHandler.RequestTransfer)

		// 维修管理 API（用于资产页面）
		auth.GET("/api/repairs", repairHandler.List)
		auth.POST("/api/repairs", repairHandler.Create)
		auth.POST("/api/repairs/:id/handle", repairHandler.Handle)
		auth.GET("/api/repairs/my", repairHandler.GetMyRepairs)
		auth.GET("/api/repairs/my-assets", repairHandler.GetMyAssets)

		// 智能问答
		auth.POST("/api/chat/ask", chatHandler.Ask)
		auth.POST("/api/chat/stream", chatHandler.Stream)
		auth.POST("/api/chat/actions/:proposal_id/confirm", middleware.IPRateLimit(5, time.Minute), chatActionHandler.ConfirmAction)
		auth.POST("/api/chat/actions/:proposal_id/cancel", middleware.IPRateLimit(5, time.Minute), chatActionHandler.CancelAction)
		auth.GET("/api/chat/suggestions", chatHandler.Suggestions)
		auth.GET("/api/chat/history", chatHandler.History)
		auth.GET("/api/chat/sessions", chatHandler.Sessions)
		auth.POST("/api/chat/session", chatHandler.CreateSession)
		auth.POST("/api/chat/clear", chatHandler.ClearHistory)
		auth.DELETE("/api/chat/session/:id", chatHandler.DeleteSession)

		// 工具API（供AI意图模型调用，需要管理员权限）
		auth.GET("/api/tools/assets/count", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetsCount)
		auth.GET("/api/tools/assets/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetsList)
		auth.GET("/api/tools/assets/detail", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetDetail)
		auth.GET("/api/tools/assets/overview", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetsOverview)
		auth.GET("/api/tools/assets/category-overview", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetsCategoryOverview)
		auth.GET("/api/tools/assets/brand-overview", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetsBrandOverview)
		auth.GET("/api/tools/assets/department-overview", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetsDepartmentOverview)
		auth.GET("/api/tools/flows/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetFlowsList)
		auth.GET("/api/tools/flows/stats", middleware.RoleAuth(model.RoleAdmin), toolHandler.AssetFlowsStats)
		auth.GET("/api/tools/repairs/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.RepairsList)
		auth.GET("/api/tools/repairs/stats", middleware.RoleAuth(model.RoleAdmin), toolHandler.RepairsStats)
		auth.GET("/api/tools/inventory/latest", middleware.RoleAuth(model.RoleAdmin), toolHandler.InventoryLatest)
		auth.GET("/api/tools/inventory/stats", middleware.RoleAuth(model.RoleAdmin), toolHandler.InventoryStats)
		auth.GET("/api/tools/inventory/plans", middleware.RoleAuth(model.RoleAdmin), toolHandler.InventoryPlanList)
		auth.GET("/api/tools/inventory/my-tasks", middleware.RoleAuth(model.RoleAdmin), toolHandler.InventoryMyTasks)
		auth.GET("/api/tools/suppliers/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.SuppliersList)
		auth.GET("/api/tools/departments/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.DepartmentsList)
		auth.GET("/api/tools/users/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.UsersList)
		auth.GET("/api/tools/users/assets", middleware.RoleAuth(model.RoleAdmin), toolHandler.UserAssets)
		auth.GET("/api/tools/workflow/pending", middleware.RoleAuth(model.RoleAdmin), toolHandler.WorkflowPendingList)
		auth.GET("/api/tools/workflow/pending-stats", middleware.RoleAuth(model.RoleAdmin), toolHandler.WorkflowPendingStats)
		auth.GET("/api/tools/workflow/my-asset-flows", middleware.RoleAuth(model.RoleAdmin), toolHandler.WorkflowMyAssetFlows)
		auth.GET("/api/tools/repairs/my", middleware.RoleAuth(model.RoleAdmin), toolHandler.RepairsMyList)
		auth.GET("/api/tools/repairs/my-assets", middleware.RoleAuth(model.RoleAdmin), toolHandler.RepairsMyAssets)
		auth.GET("/api/tools/receive-events/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.ReceiveEventsList)
		auth.GET("/api/tools/receive-events/stats", middleware.RoleAuth(model.RoleAdmin), toolHandler.ReceiveEventsStats)
		auth.GET("/api/tools/receive-batch-events/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.ReceiveBatchEventsList)
		auth.GET("/api/tools/operation-logs/list", middleware.RoleAuth(model.RoleAdmin), toolHandler.OperationLogsList)
		auth.GET("/api/tools/chat/sessions", middleware.RoleAuth(model.RoleAdmin), toolHandler.ChatSessionsList)
		auth.GET("/api/tools/chat/histories", middleware.RoleAuth(model.RoleAdmin), toolHandler.ChatHistoriesList)
		auth.GET("/api/tools/chat/usage-stats", middleware.RoleAuth(model.RoleAdmin), toolHandler.ChatUsageStats)
		auth.GET("/api/tools/dashboard/finance-trend", middleware.RoleAuth(model.RoleAdmin), toolHandler.DashboardFinanceTrend)
		auth.GET("/api/tools/dashboard/data-panel", middleware.RoleAuth(model.RoleAdmin), toolHandler.DashboardDataPanel)
		auth.GET("/api/tools/dashboard/department-costs", middleware.RoleAuth(model.RoleAdmin), toolHandler.DashboardDepartmentCosts)

		// Tailwind CSS 编译（需要管理员权限）
		auth.GET("/api/tailwind/status", middleware.RoleAuth(model.RoleAdmin), tailwindHandler.GetCSSStatus)
		auth.GET("/api/tailwind/content", middleware.RoleAuth(model.RoleAdmin), tailwindHandler.GetCSSContent)
		auth.POST("/api/tailwind/compile", middleware.RoleAuth(model.RoleAdmin), tailwindHandler.CompileCSS)
		auth.POST("/api/tailwind/watch", middleware.RoleAuth(model.RoleAdmin), tailwindHandler.WatchCSS)
		auth.POST("/api/tailwind/rebuild", middleware.RoleAuth(model.RoleAdmin), tailwindHandler.RebuildCSS)

	}

	// 管理员专属路由
	admin := auth.Group("")
	admin.Use(middleware.RoleAuth(model.RoleAdmin))
	{
		admin.GET("/admin", adminHandler.Index)
		admin.GET("/admin/categories", adminHandler.CategoryPage)
		admin.GET("/admin/knowledge-base", adminHandler.KnowledgeBasePage)
		admin.GET("/admin/api/knowledge-base", adminHandler.ListKnowledgeBase)
		admin.POST("/admin/api/knowledge-base", adminHandler.UpsertKnowledgeBase)
		admin.PUT("/admin/api/knowledge-base/:id", adminHandler.UpsertKnowledgeBase)
		admin.DELETE("/admin/api/knowledge-base/:id", adminHandler.DeleteKnowledgeBase)
		admin.POST("/admin/api/knowledge-base/refresh", adminHandler.RefreshKnowledgeBaseEmbeddings)
		admin.GET("/admin/api/tool-definitions", adminHandler.ListToolDefinitions)
		admin.POST("/admin/api/tool-definitions", adminHandler.UpsertToolDefinition)
		admin.PUT("/admin/api/tool-definitions/:id", adminHandler.UpsertToolDefinition)
		admin.DELETE("/admin/api/tool-definitions/:id", adminHandler.DeleteToolDefinition)
		admin.POST("/admin/api/tool-definitions/refresh", adminHandler.RefreshToolDefinitions)
		admin.GET("/admin/api/ai-tools", adminHandler.ListAITools)
		admin.POST("/admin/api/ai-tools/:id/versions", adminHandler.CreateAIToolVersion)
		admin.POST("/admin/api/ai-tool-versions/:id/approve", adminHandler.ApproveAIToolVersion)
		admin.POST("/admin/api/ai-tool-versions/:id/reject", adminHandler.RejectAIToolVersion)
		admin.POST("/admin/api/ai-tools/:id/enable", adminHandler.EnableAITool)
		admin.POST("/admin/api/ai-tools/:id/disable", adminHandler.DisableAITool)
		admin.GET("/admin/api/ai-tool-settings", adminHandler.GetAIToolSettings)
		admin.PUT("/admin/api/ai-tool-settings", adminHandler.UpdateAIToolSettings)
		admin.GET("/admin/api/ai-tool-audits", adminHandler.ListAIToolAudits)

		// 向量数据库同步管理
		admin.GET("/admin/api/vector-sync/settings", adminHandler.GetVectorSyncSettings)
		admin.PUT("/admin/api/vector-sync/settings", adminHandler.UpdateVectorSyncSettings)
		admin.POST("/admin/api/vector-sync/trigger", adminHandler.TriggerVectorSync)
		admin.GET("/admin/api/chromem/status", adminHandler.GetChromemStatus)
		admin.GET("/admin/api/vector/diagnostics", adminHandler.GetVectorDiagnostics)
		admin.GET("/admin/api/vector-logs", adminHandler.QueryVectorLogs)
		admin.GET("/admin/api/vector-collection", adminHandler.QueryVectorCollectionDocs)

		// AI配置管理
		admin.GET("/admin/api/ai-config", adminHandler.GetAIConfig)
		admin.PUT("/admin/api/ai-config", adminHandler.UpdateAIConfig)
		admin.POST("/admin/api/ai-config/test", adminHandler.TestAIConfig)
		admin.GET("/admin/api/categories", adminHandler.ListCategories)
		admin.POST("/admin/api/categories", adminHandler.CreateCategory)
		admin.PUT("/admin/api/categories/:id", adminHandler.UpdateCategory)
		admin.DELETE("/admin/api/categories/:id", adminHandler.DeleteCategory)

		// 人员管理（统一用户和部门管理）
		admin.GET("/admin/personnel", userHandler.PersonnelPage)

		// 用户管理（兼容旧路由）
		admin.GET("/api/users", userHandler.List)
		admin.GET("/api/users/:id", userHandler.Get)
		admin.PUT("/api/users/:id", userHandler.Update)
		admin.POST("/api/users/:id/reset-password", userHandler.ResetPassword)
		admin.DELETE("/api/users/:id", userHandler.Delete)
		admin.GET("/api/wecom/departments", userHandler.GetWeComDepartments)
		admin.GET("/api/wecom/departments/:id/members", userHandler.GetWeComDepartmentMembers)
		admin.POST("/api/wecom/departments/:id/sync", userHandler.SyncWeComUsers)
		admin.POST("/api/regions", userHandler.CreateRegion)
		admin.PUT("/api/regions/:name/roles", userHandler.UpdateRegionRoles)
		admin.POST("/api/storage-locations", userHandler.CreateStorageLocation)
		admin.DELETE("/api/storage-locations/:name", userHandler.DeleteStorageLocation)
		admin.PUT("/api/storage-locations/:name/parent", userHandler.UpdateStorageLocationParent)
		admin.PUT("/api/storage-locations/:name/roles", userHandler.UpdateStorageLocationRoles)
		// 企业微信自动同步设置
		admin.GET("/admin/api/wecom-sync/settings", adminHandler.GetWeComSyncSettings)
		admin.PUT("/admin/api/wecom-sync/settings", adminHandler.UpdateWeComSyncSettings)
		admin.POST("/admin/api/wecom-sync/trigger", adminHandler.TriggerWeComSync)
		admin.GET("/admin/api/wecom-sync/logs", adminHandler.ListWeComSyncLogs)
		admin.POST("/api/admin/roles/:role/reset-password", adminHandler.ResetRolePassword)
		admin.GET("/api/admin/role-labels", adminHandler.GetRoleLabels)
		admin.PUT("/api/admin/role-labels", adminHandler.UpdateRoleLabels)

		// 部门管理
		admin.GET("/api/departments", userHandler.GetDepartments)
		admin.POST("/api/departments", departmentHandler.Create)
		admin.PUT("/api/departments/:id", departmentHandler.Update)
		admin.DELETE("/api/departments/:id", departmentHandler.Delete)
		admin.PUT("/api/departments/:id/managers", userHandler.UpdateDepartmentManagers)
		admin.PUT("/api/departments/:id/it-engineers", userHandler.UpdateDepartmentITEngineers)
		admin.PUT("/api/departments/:id/roles", userHandler.UpdateDepartmentRoles)
		admin.POST("/api/departments/:id/users", departmentHandler.AssignUsers)
		admin.DELETE("/api/departments/:id/users/:user_id", departmentHandler.RemoveUser)
		admin.GET("/api/departments/:id/users", departmentHandler.GetUsers)
		admin.POST("/api/departments/:id/assign-from-wx", departmentHandler.AssignFromWx)
		admin.POST("/api/departments/import-from-wx", departmentHandler.ImportFromWx)

		// 企微部门参考
		admin.GET("/api/wx-departments", departmentHandler.GetWxDepartments)
		admin.GET("/api/wx-departments/:wx_id/members", departmentHandler.GetWxDepartmentMembers)

		// 待办通知设置
		admin.GET("/admin/notifications", adminHandler.NotificationSettingsPage)
		admin.GET("/admin/message-queue", adminHandler.MessageQueuePage)
		admin.GET("/admin/database", adminHandler.DatabaseSettingsPage)
		admin.GET("/admin/api/server-settings", adminHandler.GetServerSettings)
		admin.PUT("/admin/api/server-settings", adminHandler.UpdateServerSettings)
		admin.GET("/admin/api/database-settings", adminHandler.GetDatabaseSettings)
		admin.PUT("/admin/api/database-settings", adminHandler.UpdateDatabaseSettings)
		admin.GET("/admin/api/notifications", adminHandler.ListNotificationSettings)
		admin.GET("/admin/api/notifications/:id/logs", adminHandler.ListNotificationLogs)
		admin.GET("/admin/api/message-queue/logs", adminHandler.ListMessageQueueLogs)
		admin.GET("/admin/api/message-queue/templates", adminHandler.ListMessageQueueTemplates)
		admin.POST("/admin/api/notifications", adminHandler.CreateNotificationSetting)
		admin.PUT("/admin/api/notifications/:id", adminHandler.UpdateNotificationSetting)
		admin.DELETE("/admin/api/notifications/:id", adminHandler.DeleteNotificationSetting)

		// 打印模板设置
		admin.GET("/admin/print-settings", adminHandler.PrintLabelTemplatePage)
		admin.GET("/admin/api/print-label-template", adminHandler.GetPrintLabelTemplate)
		admin.PUT("/admin/api/print-label-template", adminHandler.UpdatePrintLabelTemplate)
		admin.GET("/admin/api/print-acceptance-capitalization-template", adminHandler.GetPrintAcceptanceCapitalizationTemplate)
		admin.PUT("/admin/api/print-acceptance-capitalization-template", adminHandler.UpdatePrintAcceptanceCapitalizationTemplate)
		admin.POST("/admin/api/print-acceptance-capitalization-template/restore", adminHandler.RestoreDefaultAcceptanceCapitalizationTemplate)
		admin.GET("/admin/api/print-asset-outbound-template", adminHandler.GetPrintAssetOutboundTemplate)
		admin.PUT("/admin/api/print-asset-outbound-template", adminHandler.UpdatePrintAssetOutboundTemplate)
		// asset change template GET is exposed below for资产相关角色；PUT仍在 admin 组

		admin.GET("/admin/workflow-settings", adminHandler.WorkflowSettingsPage)
		admin.GET("/admin/api/workflow-templates", adminHandler.ListWorkflowTemplates)
		admin.PUT("/admin/api/workflow-templates/:business_type", adminHandler.UpdateWorkflowTemplate)
		admin.GET("/admin/api/workflow-role-users", adminHandler.WorkflowRoleUsers)

		admin.GET("/admin/permissions", adminHandler.PermissionsPage)
		admin.GET("/admin/api/permissions", adminHandler.GetPermissions)
		admin.PUT("/admin/api/permissions", adminHandler.UpdatePermissions)

		// 企业微信成员同步（独立页面）
		admin.GET("/admin/wecom-sync", adminHandler.WeComSyncPage)

		// 操作日志
		admin.GET("/admin/logs", adminHandler.LogsPage)
		admin.GET("/admin/api/logs", adminHandler.ListLogs)
		admin.GET("/admin/api/logs/op-types", adminHandler.GetLogOpTypes)
		admin.GET("/admin/api/logs/roles", adminHandler.GetLogRoles)

		// 盘点管理
		admin.GET("/admin/inventory", adminHandler.InventoryPage)
		admin.GET("/admin/api/inventory/plans", adminHandler.ListInventoryPlans)
		admin.POST("/admin/api/inventory/plans", adminHandler.CreateInventoryPlan)
		admin.PUT("/admin/api/inventory/plans/:id", adminHandler.UpdateInventoryPlan)
		admin.POST("/admin/api/inventory/plans/:id/cancel", adminHandler.CancelInventoryPlan)
		admin.GET("/admin/api/inventory/plans/:id/tasks", adminHandler.ListInventoryTasks)
		admin.GET("/admin/api/inventory/plans/:id/tasks/export", adminHandler.ExportInventoryTasks)
		admin.GET("/admin/api/inventory/plans/:id/photos/download", adminHandler.DownloadInventoryPlanPhotos)
		admin.GET("/admin/api/inventory/plans/:id/photos/stats", adminHandler.GetInventoryPlanPhotoStats)
		admin.GET("/admin/api/inventory/health", adminHandler.GetInventoryHealthMetrics)
		admin.GET("/admin/api/inventory/assets/:asset_id/history", adminHandler.ListInventoryAssetHistory)
		admin.GET("/admin/api/inventory/tasks/:id/qrcode", inventoryHandler.GetInventoryTaskQRCode)
		admin.POST("/admin/api/inventory/tasks/:id/rollback", adminHandler.RollbackInventoryTask)
		admin.DELETE("/api/suppliers/:id", supplierHandler.Delete)

		// 授权管理
		// API 开放平台
		admin.GET("/admin/api-store", adminHandler.APIStorePage)
		admin.GET("/admin/api/api-keys", adminHandler.ListAPIKeys)
		admin.POST("/admin/api/api-keys", adminHandler.CreateAPIKey)
		admin.PUT("/admin/api/api-keys/:id", adminHandler.UpdateAPIKey)
		admin.DELETE("/admin/api/api-keys/:id", adminHandler.RevokeAPIKey)
		admin.POST("/admin/api/api-keys/:id/regenerate", adminHandler.RegenerateAPIKey)
		admin.GET("/admin/api/access-logs", adminHandler.ListAccessLogs)
		admin.GET("/admin/api/access-stats", adminHandler.GetAccessStats)
		admin.POST("/admin/api/test-call", adminHandler.TestAPICall)
		// 第三方 API 管理
		admin.GET("/admin/api/external-apis", adminHandler.ListExternalAPIs)
		admin.POST("/admin/api/external-apis", adminHandler.CreateExternalAPI)
		admin.PUT("/admin/api/external-apis/:id", adminHandler.UpdateExternalAPI)
		admin.DELETE("/admin/api/external-apis/:id", adminHandler.DeleteExternalAPI)
		admin.POST("/admin/api/external-apis/test", adminHandler.TestExternalAPI)

		admin.GET("/admin/license", licenseHandler.ListPage)
		admin.GET("/admin/api/license/device", licenseHandler.GetDeviceCode)
		admin.POST("/admin/api/license/activate", licenseHandler.Activate)
		admin.POST("/admin/api/license/revoke/:id", licenseHandler.Revoke)
		admin.GET("/admin/api/license/status", licenseHandler.GetStatus)

	}

	// 更新仍需管理员
	admin.PUT("/admin/api/print-asset-change-template", adminHandler.UpdatePrintAssetChangeTemplate)
}
