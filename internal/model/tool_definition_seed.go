package model

import (
	"strings"
	"time"
)

// EnsureToolDefinitionDefaults seeds default tool definitions if missing,
// and updates Description/ParamsSchema/Tags for existing ones.
func EnsureToolDefinitionDefaults() error {
	defaults := defaultToolDefinitions()
	for _, tool := range defaults {
		var existing ToolDefinition
		err := DB.Where("name = ?", tool.Name).First(&existing).Error
		if err != nil {
			// 不存在，新建
			tool.CreatedAt = time.Now()
			tool.UpdatedAt = tool.CreatedAt
			if err := DB.Create(&tool).Error; err != nil {
				return err
			}
			continue
		}
		// 已存在，更新关键字段（Description, ParamsSchema, Tags）
		updates := map[string]interface{}{}
		if strings.TrimSpace(tool.Description) != "" && tool.Description != existing.Description {
			updates["description"] = tool.Description
		}
		if strings.TrimSpace(tool.ParamsSchema) != "" && tool.ParamsSchema != existing.ParamsSchema {
			updates["params_schema"] = tool.ParamsSchema
		}
		if strings.TrimSpace(tool.Tags) != "" && tool.Tags != existing.Tags {
			updates["tags"] = tool.Tags
		}
		if len(updates) > 0 {
			updates["updated_at"] = time.Now()
			if err := DB.Model(&existing).Updates(updates).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func defaultToolDefinitions() []ToolDefinition {
	base := []ToolDefinition{
		// ── 通用统计/列表 ──
		{Name: "assets_count", Title: "资产数量统计", Description: "统计资产总数量，可按状态/分类/部门筛选。问'多少台'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"status":"idle","category":"NB","responsible_department_id":1}`, ResponseSchema: `{"total":123}`, Tags: "资产,统计,数量,多少", Enabled: true},
		{Name: "assets_list", Title: "资产列表", Description: "查询资产列表，问'有哪些/列出'时使用。支持按关键词/状态/分类筛选", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"status":"idle","category":"NB","keyword":"ThinkPad","page":1,"page_size":10}`, ResponseSchema: `{"total":123,"items":[...]}`, Tags: "资产,列表,搜索,哪些", Enabled: true},
		{Name: "asset_detail", Title: "资产详情", Description: "查询单个资产完整详情：配置、价格、购买日期、保修、使用人等。需提供资产编号或ID", Endpoint: "/api/tools/assets/detail", Method: "GET", ParamsSchema: `{"asset_no":"TY-DZ-0054","id":123}`, ResponseSchema: `{"item":{...}}`, Tags: "资产,详情,配置,价格,购买,保修,编号", Enabled: true},
		{Name: "asset_search", Title: "资产搜索", Description: "按关键词模糊搜索资产（名称、编号、品牌、型号、序列号、使用人等）", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"keyword":"ThinkPad","page":1,"page_size":10}`, ResponseSchema: `{"total":10,"items":[...]}`, Tags: "资产,搜索,查找,关键词", Enabled: true},

		// ── 按状态统计（count） ──
		{Name: "assets_idle_count", Title: "闲置资产数量", Description: "统计闲置资产有多少台。问'闲置多少台/闲置数量'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"status":"idle"}`, ResponseSchema: `{"total":184}`, Tags: "资产,闲置,统计,数量,多少", Enabled: true},
		{Name: "assets_in_use_count", Title: "在用资产数量", Description: "统计在用资产有多少台。问'在用多少台/使用中多少'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"status":"in_use"}`, ResponseSchema: `{"total":200}`, Tags: "资产,在用,使用中,统计,数量,多少", Enabled: true},
		{Name: "assets_pending_accept_count", Title: "待接受资产数量", Description: "统计待接受资产有多少台", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"status":"pending_accept"}`, ResponseSchema: `{"total":5}`, Tags: "资产,待接受,统计,数量", Enabled: true},
		{Name: "assets_pending_return_count", Title: "待归还资产数量", Description: "统计待归还资产有多少台", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"status":"pending_return"}`, ResponseSchema: `{"total":3}`, Tags: "资产,待归还,统计,数量", Enabled: true},
		{Name: "assets_maintenance_count", Title: "维修中资产数量", Description: "统计维修中资产有多少台", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"status":"maintenance"}`, ResponseSchema: `{"total":2}`, Tags: "资产,维修,统计,数量", Enabled: true},
		{Name: "assets_disposed_count", Title: "已处置资产数量", Description: "统计已处置/报废资产有多少台", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"status":"disposed"}`, ResponseSchema: `{"total":10}`, Tags: "资产,处置,报废,统计,数量", Enabled: true},

		// ── 按状态列表（list） ──
		{Name: "assets_idle_list", Title: "闲置资产列表", Description: "列出闲置资产有哪些。问'闲置有哪些/闲置列表'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"status":"idle","category":"NB","page":1,"page_size":10}`, ResponseSchema: `{"total":184,"items":[...]}`, Tags: "资产,闲置,列表,哪些", Enabled: true},
		{Name: "assets_in_use_list", Title: "在用资产列表", Description: "列出在用资产有哪些。问'在用有哪些/在用列表'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"status":"in_use","category":"NB","page":1,"page_size":10}`, ResponseSchema: `{"total":200,"items":[...]}`, Tags: "资产,在用,列表,哪些", Enabled: true},
		{Name: "assets_pending_accept_list", Title: "待接受资产列表", Description: "列出待接受的资产", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"status":"pending_accept","page":1,"page_size":10}`, ResponseSchema: `{"total":5,"items":[...]}`, Tags: "资产,待接受,列表", Enabled: true},
		{Name: "assets_pending_return_list", Title: "待归还资产列表", Description: "列出待归还的资产", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"status":"pending_return","page":1,"page_size":10}`, ResponseSchema: `{"total":3,"items":[...]}`, Tags: "资产,待归还,列表", Enabled: true},
		{Name: "assets_maintenance_list", Title: "维修中资产列表", Description: "列出维修中的资产", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"status":"maintenance","page":1,"page_size":10}`, ResponseSchema: `{"total":2,"items":[...]}`, Tags: "资产,维修,列表", Enabled: true},
		{Name: "assets_disposed_list", Title: "已处置资产列表", Description: "列出已处置/报废的资产", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"status":"disposed","page":1,"page_size":10}`, ResponseSchema: `{"total":10,"items":[...]}`, Tags: "资产,处置,报废,列表", Enabled: true},

		// ── 按分类统计/列表 ──
		{Name: "assets_category_count", Title: "按分类统计资产数量", Description: "按分类统计资产数量。问'笔记本多少台/显示器多少/台式机多少'时使用。category值使用标准编码：SVR/SVT/PC/NB/WST/MON/GPU/MHD/STO/SW/RT/FW/AC/AP/PTR/PRJ", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"category":"NB","status":"idle"}`, ResponseSchema: `{"total":50}`, Tags: "资产,分类,笔记本,显示器,台式机,打印机,服务器,统计,数量,多少", Enabled: true},
		{Name: "assets_category_list", Title: "按分类列出资产", Description: "按分类列出资产列表。问'笔记本有哪些/显示器列表'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"category":"NB","status":"idle","page":1,"page_size":10}`, ResponseSchema: `{"total":50,"items":[...]}`, Tags: "资产,分类,笔记本,显示器,台式机,列表,哪些", Enabled: true},

		// ── 按部门统计 ──
		{Name: "assets_department_count", Title: "部门资产数量", Description: "统计某部门的资产数量", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"responsible_department_id":1}`, ResponseSchema: `{"total":30}`, Tags: "资产,部门,统计,数量", Enabled: true},
		{Name: "assets_by_department", Title: "部门资产列表", Description: "列出指定部门的资产", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"responsible_department_id":1,"page":1,"page_size":10}`, ResponseSchema: `{"total":30,"items":[...]}`, Tags: "资产,部门,列表", Enabled: true},

		// ── 质保相关 ──
		{Name: "assets_warranty_expiring_count", Title: "即将到保资产数量", Description: "统计未来90天内即将到保的资产数量。问'即将到保多少台/保修快到期有多少'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"warranty":"expiring_90"}`, ResponseSchema: `{"total":12}`, Tags: "资产,质保,保修,到期,即将到期,统计,数量", Enabled: true},
		{Name: "assets_warranty_expiring_list", Title: "即将到保资产列表", Description: "列出未来90天内即将到保的资产。问'即将到保有哪些设备'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"warranty":"expiring_90","page":1,"page_size":10}`, ResponseSchema: `{"total":12,"items":[...]}`, Tags: "资产,质保,保修,到期,即将到期,列表", Enabled: true},
		{Name: "assets_warranty_expired_count", Title: "已过保资产数量", Description: "统计已过保资产数量。问'过保有多少台/保修已到期多少'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"warranty":"expired"}`, ResponseSchema: `{"total":20}`, Tags: "资产,质保,保修,已过保,过保,到期,统计", Enabled: true},
		{Name: "assets_warranty_expired_list", Title: "已过保资产列表", Description: "列出已过保资产。问'过保设备有哪些'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"warranty":"expired","page":1,"page_size":10}`, ResponseSchema: `{"total":20,"items":[...]}`, Tags: "资产,质保,保修,已过保,过保,到期,列表", Enabled: true},

		// ── 按地点 ──
		{Name: "assets_location_count", Title: "按地点统计资产数量", Description: "统计某地点资产数量。问'苏州总部有多少台设备/某地资产数量'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"location":"苏州总部"}`, ResponseSchema: `{"total":88}`, Tags: "资产,地点,位置,统计,数量,园区,总部", Enabled: true},
		{Name: "assets_location_list", Title: "按地点列出资产", Description: "按地点列出资产。问'苏州总部有哪些设备/某地资产列表'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"location":"苏州总部","page":1,"page_size":10}`, ResponseSchema: `{"total":88,"items":[...]}`, Tags: "资产,地点,位置,列表,总部,园区", Enabled: true},

		// ── 按归属 ──
		{Name: "assets_ownership_count", Title: "按归属统计资产数量", Description: "按资产归属统计数量。ownership: public=公共资产, personal=个人资产", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"ownership":"public"}`, ResponseSchema: `{"total":320}`, Tags: "资产,归属,公共资产,个人资产,统计,数量", Enabled: true},
		{Name: "assets_ownership_list", Title: "按归属列出资产", Description: "按资产归属列出设备。问'公共资产有哪些/个人资产列表'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"ownership":"personal","page":1,"page_size":10}`, ResponseSchema: `{"total":50,"items":[...]}`, Tags: "资产,归属,公共资产,个人资产,列表", Enabled: true},

		// ── 按采购时间 ──
		{Name: "assets_purchase_period_count", Title: "按采购时间统计资产数量", Description: "按采购时间范围统计资产数量。问'今年采购了多少台/近一年买了多少设备'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"purchase_date_start":"2025-01-01","purchase_date_end":"2025-12-31"}`, ResponseSchema: `{"total":42}`, Tags: "资产,采购,购买,时间,今年,去年,近一年,统计", Enabled: true},
		{Name: "assets_purchase_period_list", Title: "按采购时间列出资产", Description: "按采购时间范围列出资产。问'今年采购了哪些设备/近半年买了什么'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"purchase_date_start":"2025-01-01","purchase_date_end":"2025-12-31","page":1,"page_size":10}`, ResponseSchema: `{"total":42,"items":[...]}`, Tags: "资产,采购,购买,时间,今年,去年,近一年,列表", Enabled: true},

		// ── 用户自己的资产 ──
		{Name: "my_assets_list", Title: "我的资产列表", Description: "查询当前用户名下的资产列表。用户说'我的/我名下/名下的设备'时使用", Endpoint: "/api/tools/assets/list", Method: "GET", ParamsSchema: `{"responsible_user_id":100,"page":1,"page_size":10}`, ResponseSchema: `{"total":5,"items":[...]}`, Tags: "资产,我的,名下,用户,列表,哪些", Enabled: true},
		{Name: "my_assets_count", Title: "我的资产数量", Description: "统计当前用户名下资产数量。用户说'我有多少台/我名下多少'时使用", Endpoint: "/api/tools/assets/count", Method: "GET", ParamsSchema: `{"responsible_user_id":100}`, ResponseSchema: `{"total":5}`, Tags: "资产,我的,名下,用户,统计,数量,多少", Enabled: true},

		// ── 流转/维修 ──
		{Name: "asset_flows_list", Title: "资产流转记录", Description: "查询资产流转/分配/归还记录", Endpoint: "/api/tools/flows/list", Method: "GET", ParamsSchema: `{"asset_id":123,"limit":20}`, ResponseSchema: `{"items":[...]}`, Tags: "流转,分配,归还,记录", Enabled: true},
		{Name: "asset_flows_stats", Title: "资产流转统计", Description: "按流转类型统计记录数量。问'流转统计/领用归还多少次'时使用", Endpoint: "/api/tools/flows/stats", Method: "GET", ParamsSchema: `{"asset_id":123,"user_id":1001}`, ResponseSchema: `{"total":25,"by_type":{"分配领用":10,"确认领用":8,"归还":7}}`, Tags: "流转,统计,领用,归还,数量", Enabled: true},
		{Name: "repairs_list", Title: "维修申请列表", Description: "查询维修申请记录", Endpoint: "/api/tools/repairs/list", Method: "GET", ParamsSchema: `{"status":"pending","limit":20}`, ResponseSchema: `{"items":[...]}`, Tags: "维修,申请,列表", Enabled: true},
		{Name: "repairs_pending_list", Title: "待处理维修列表", Description: "查询待处理的维修申请", Endpoint: "/api/tools/repairs/list", Method: "GET", ParamsSchema: `{"status":"pending","limit":20}`, ResponseSchema: `{"items":[...]}`, Tags: "维修,待处理,列表", Enabled: true},

		// ── 盘点 ──
		{Name: "inventory_latest", Title: "最近盘点计划", Description: "查询最近一次盘点计划的信息和完成情况。问'最近盘点/上次盘点/什么时候盘点的'时使用", Endpoint: "/api/tools/inventory/latest", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"item":{...}}`, Tags: "盘点,最近,上次,时间,计划", Enabled: true},
		{Name: "inventory_stats", Title: "盘点统计", Description: "统计盘点完成情况：已盘点多少台、未盘点多少、正常/缺失/异常数量。问'盘点了多少台/盘点完成情况'时使用", Endpoint: "/api/tools/inventory/stats", Method: "GET", ParamsSchema: `{"plan_id":1}`, ResponseSchema: `{"任务总数":100,"已完成":80}`, Tags: "盘点,统计,完成,数量,多少", Enabled: true},
		{Name: "inventory_plan_list", Title: "盘点计划列表", Description: "查询盘点计划列表。问'盘点计划有哪些/历史盘点'时使用", Endpoint: "/api/tools/inventory/plans", Method: "GET", ParamsSchema: `{"status":"completed","limit":5}`, ResponseSchema: `{"total":3,"items":[...]}`, Tags: "盘点,计划,列表,历史", Enabled: true},
		{Name: "inventory_my_tasks", Title: "我的盘点任务", Description: "查询当前用户的盘点任务列表。问'我的盘点任务/我有哪些盘点待办'时使用", Endpoint: "/api/tools/inventory/my-tasks", Method: "GET", ParamsSchema: `{"status":"pending","page":1,"page_size":20}`, ResponseSchema: `{"total":12,"items":[...]}`, Tags: "盘点,我的,任务,待办,清点", Enabled: true},

		// ── 工作流 ──
		{Name: "workflow_pending_list", Title: "工作流待办列表", Description: "查询工作流待办列表，可按状态和业务类型筛选。问'待办审批有哪些/流程待处理列表'时使用", Endpoint: "/api/tools/workflow/pending", Method: "GET", ParamsSchema: `{"status":"pending","business_type":"repair","page":1,"page_size":20}`, ResponseSchema: `{"total":20,"items":[...]}`, Tags: "工作流,待办,审批,流程,工单,列表", Enabled: true},
		{Name: "workflow_pending_stats", Title: "工作流待办统计", Description: "统计工作流待办与处理情况。问'待办审批有多少/流程统计'时使用", Endpoint: "/api/tools/workflow/pending-stats", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"pending":8,"processed":15,"completed":32}`, Tags: "工作流,待办,审批,统计,流程", Enabled: true},
		{Name: "workflow_my_asset_flows", Title: "我的资产流转", Description: "查询当前用户的资产流转历史（领用/归还/确认等）。问'我的流转记录/我的领用归还历史'时使用", Endpoint: "/api/tools/workflow/my-asset-flows", Method: "GET", ParamsSchema: `{"status":"completed","page":1,"page_size":20}`, ResponseSchema: `{"total":12,"items":[...]}`, Tags: "工作流,流转,领用,归还,我的,历史", Enabled: true},

		// ── 资产总览/汇总 ──
		{Name: "assets_overview", Title: "资产总览", Description: "获取资产总览：各状态数量汇总（在用/闲置/维修/待接受/待归还/已处置）。问'资产总览/资产概况/资产分布/各状态多少台'时使用", Endpoint: "/api/tools/assets/overview", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"总数":500,"在用":300,"闲置":150}`, Tags: "资产,总览,概况,汇总,分布,状态", Enabled: true},
		{Name: "assets_category_overview", Title: "按分类汇总", Description: "按设备分类汇总资产数量。问'各类设备多少台/笔记本和台式机各多少/设备分类统计'时使用", Endpoint: "/api/tools/assets/category-overview", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"NB":100,"PC":80}`, Tags: "资产,分类,汇总,统计,笔记本,台式机,显示器", Enabled: true},
		{Name: "assets_brand_overview", Title: "按品牌汇总", Description: "按品牌汇总资产数量。问'各品牌多少台/联想多少台/Dell多少台/品牌分布'时使用", Endpoint: "/api/tools/assets/brand-overview", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"联想":120,"Dell":80}`, Tags: "资产,品牌,汇总,统计,联想,Dell,HP", Enabled: true},
		{Name: "assets_department_overview", Title: "按部门汇总", Description: "按部门汇总资产数量。问'各部门多少台/哪个部门设备最多/部门资产分布'时使用", Endpoint: "/api/tools/assets/department-overview", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"研发部":80,"市场部":30}`, Tags: "资产,部门,汇总,统计,分布", Enabled: true},

		// ── 供应商 ──
		{Name: "suppliers_list", Title: "供应商列表", Description: "查询供应商列表。问'供应商有哪些/合作的供应商/供应商信息'时使用", Endpoint: "/api/tools/suppliers/list", Method: "GET", ParamsSchema: `{"keyword":"联想","limit":20}`, ResponseSchema: `{"total":5,"items":[...]}`, Tags: "供应商,列表,合作商,采购", Enabled: true},

		// ── 部门 ──
		{Name: "departments_list", Title: "部门列表", Description: "查询部门列表。问'有哪些部门/部门列表/组织架构'时使用", Endpoint: "/api/tools/departments/list", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"total":10,"items":[...]}`, Tags: "部门,列表,组织,架构", Enabled: true},

		// ── 用户 ──
		{Name: "users_list", Title: "用户列表", Description: "查询用户列表，可按关键词、角色筛选。问'有哪些用户/IT工程师有谁/管理员是谁'时使用", Endpoint: "/api/tools/users/list", Method: "GET", ParamsSchema: `{"keyword":"张三","role":"admin","limit":20}`, ResponseSchema: `{"total":10,"items":[...]}`, Tags: "用户,列表,人员,管理员,工程师", Enabled: true},
		{Name: "user_assets", Title: "用户名下资产", Description: "按用户姓名或用户名查询该用户名下的资产。问'张三有哪些设备/李四名下多少台'时使用", Endpoint: "/api/tools/users/assets", Method: "GET", ParamsSchema: `{"name":"张三"}`, ResponseSchema: `{"total":3,"items":[...]}`, Tags: "用户,资产,名下,设备,人员", Enabled: true},

		// ── 维修统计 ──
		{Name: "repairs_stats", Title: "维修统计", Description: "统计维修申请的各状态数量。问'维修单多少个/待处理维修多少/维修统计'时使用", Endpoint: "/api/tools/repairs/stats", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"总数":20,"待处理":5,"处理中":3,"已完成":12}`, Tags: "维修,统计,数量,待处理", Enabled: true},
		{Name: "repairs_my_list", Title: "我的维修单", Description: "查询当前用户提交的维修/扩容申请。问'我的维修单/我提交的报修'时使用", Endpoint: "/api/tools/repairs/my", Method: "GET", ParamsSchema: `{"status":"pending","limit":20}`, ResponseSchema: `{"total":6,"items":[...]}`, Tags: "维修,报修,我的,申请,列表", Enabled: true},
		{Name: "repairs_my_assets", Title: "我的可维修资产", Description: "查询当前用户在用资产（可发起维修/扩容）。问'我的维修资产/我名下可维修设备'时使用", Endpoint: "/api/tools/repairs/my-assets", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"total":8,"items":[...]}`, Tags: "维修,资产,我的,在用,扩容", Enabled: true},

		// ── 仪表盘财务 ──
		{Name: "dashboard_finance_trend", Title: "财务资产趋势", Description: "查询资产价值趋势（总值、折旧、剩余价值）。问'财务趋势/折旧趋势/净值变化'时使用", Endpoint: "/api/tools/dashboard/finance-trend", Method: "GET", ParamsSchema: `{"start":"2025-01-01","end":"2025-12-31"}`, ResponseSchema: `{"items":[{"month":"2025-01","total_value":120000,"depreciation":5000,"remaining_value":115000}]}`, Tags: "财务,趋势,折旧,净值,资产价值,仪表盘", Enabled: true},
		{Name: "dashboard_data_panel", Title: "数据面板概览", Description: "查询数据面板概览（分类、部门、质保到期统计）。问'数据面板/质保概览/设备分类占比'时使用", Endpoint: "/api/tools/dashboard/data-panel", Method: "GET", ParamsSchema: `{}`, ResponseSchema: `{"total_assets":500,"category_stats":[...]}`, Tags: "仪表盘,数据面板,分类,部门,质保,概览", Enabled: true},
		{Name: "dashboard_department_costs", Title: "部门费用统计", Description: "查询部门成本与折旧统计。问'部门费用/部门成本/部门折旧'时使用", Endpoint: "/api/tools/dashboard/department-costs", Method: "GET", ParamsSchema: `{"start":"2025-01-01","end":"2025-12-31"}`, ResponseSchema: `{"total_assets":120,"total_cost":800000,"items":[...]}`, Tags: "仪表盘,部门,成本,费用,折旧,财务", Enabled: true},

		// ── 领用事件/日志/聊天 ──
		{Name: "receive_events_list", Title: "领用事件列表", Description: "查询资产领用事件（单资产领用确认链接事件）。问'领用事件/确认链接记录'时使用", Endpoint: "/api/tools/receive-events/list", Method: "GET", ParamsSchema: `{"asset_id":123,"target_user_id":1001,"action":"confirmed","limit":20}`, ResponseSchema: `{"total":12,"items":[...]}`, Tags: "领用,事件,确认,链接,记录", Enabled: true},
		{Name: "receive_events_stats", Title: "领用事件统计", Description: "统计单资产/批量领用事件数量（确认、取消、已使用）。问'领用确认统计/领用事件有多少'时使用", Endpoint: "/api/tools/receive-events/stats", Method: "GET", ParamsSchema: `{"target_user_id":1001,"action":"confirm"}`, ResponseSchema: `{"all_total":20,"all_confirm":15,"all_cancel":5,"all_used":12}`, Tags: "领用,事件,统计,确认,取消,数量", Enabled: true},
		{Name: "receive_batch_events_list", Title: "批量领用事件列表", Description: "查询批量领用事件（批量确认/拒绝记录）。问'批量领用记录/批量确认记录'时使用", Endpoint: "/api/tools/receive-batch-events/list", Method: "GET", ParamsSchema: `{"target_user_id":1001,"action":"confirmed","limit":20}`, ResponseSchema: `{"total":8,"items":[...]}`, Tags: "批量领用,批量确认,事件,记录", Enabled: true},
		{Name: "operation_logs_list", Title: "操作日志列表", Description: "查询系统操作日志，可按操作类型或关键词筛选。问'最近谁做了什么/操作记录'时使用", Endpoint: "/api/tools/operation-logs/list", Method: "GET", ParamsSchema: `{"op_type":"asset_update","keyword":"TY-DZ-0054","limit":20}`, ResponseSchema: `{"total":35,"items":[...]}`, Tags: "日志,操作记录,审计,谁操作", Enabled: true},
		{Name: "chat_sessions_list", Title: "聊天会话列表", Description: "查询智能问答会话列表。问'最近会话/有哪些聊天会话'时使用", Endpoint: "/api/tools/chat/sessions", Method: "GET", ParamsSchema: `{"user_id":1001,"limit":20}`, ResponseSchema: `{"total":10,"items":[...]}`, Tags: "聊天,会话,智能问答,记录", Enabled: true},
		{Name: "chat_histories_list", Title: "聊天记录列表", Description: "查询智能问答历史记录，可按会话筛选。问'某会话聊了什么/聊天历史'时使用", Endpoint: "/api/tools/chat/histories", Method: "GET", ParamsSchema: `{"session_id":12,"user_id":1001,"limit":50}`, ResponseSchema: `{"total":80,"items":[...]}`, Tags: "聊天,历史,问答记录,会话明细", Enabled: true},
		{Name: "chat_usage_stats", Title: "聊天使用统计", Description: "统计智能问答使用情况：会话总数、消息总数、近30天活跃会话。问'聊天使用情况/问答活跃度'时使用", Endpoint: "/api/tools/chat/usage-stats", Method: "GET", ParamsSchema: `{"user_id":1001}`, ResponseSchema: `{"session_total":18,"message_total":260,"active_sessions_30d":8}`, Tags: "聊天,问答,统计,活跃,会话,消息", Enabled: true},
	}
	for i := range base {
		base[i].Name = strings.TrimSpace(base[i].Name)
	}
	return base
}
