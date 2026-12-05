// main.js — 入口文件：页面路由分发
// 所有页面处理函数由各模块文件定义在全局作用域

const pageHandlers = {
  login: initLoginPage,
  "assets-list": initAssetsListPage,
  "asset-receive-batch": initAssetReceiveBatchPage,
  "asset-detail": initAssetDetailPage,
  dashboard: initDashboardPage,
  "workflow-pending": initWorkflowPendingPage,
  "workflow-purchase": initPurchaseEntryPage,
  "workflow-receive": initAssetReceivePage,
  "workflow-it-assign": initITAssignPage,
  "workflow-purchase-reimbursement": initPurchaseReimbursementPage,
  "workflow-finance": initFinanceCardPage,
  "workflow-scrap": initWorkflowScrapPage,
  "workflow-repair": initWorkflowRepairPage,
  "workflow-return": initWorkflowReturnPage,
  "workflow-transfer": initWorkflowTransferPage,
  "workflow-warranty-expiring": initWorkflowWarrantyExpiringPage,
  "workflow-general-apply": initWorkflowGeneralApplyPage,
  "workflow-general-return": initWorkflowGeneralReturnPage,
  "workflow-general-assign": initWorkflowGeneralAssignPage,
  "workflow-general-assign-confirm": initWorkflowGeneralAssignConfirmPage,
  repairs: initRepairsPage,
  "users-list": initUsersPage,
  "departments-list": initDepartmentsPage,
  "personnel-management": initPersonnelManagementPage,
  "admin-dashboard": initAdminDashboard,
  "admin-wecom-sync": initAdminDashboard,
  "admin-categories": initAdminCategoriesPage,
  "admin-notifications": initAdminNotificationsPage,
  "admin-database": initAdminDatabasePage,
  "admin-workflow-settings": initAdminWorkflowSettingsPage,
  "admin-permissions": initAdminPermissionsPage,
  "admin-logs": initAdminLogsPage,
  "admin-inventory": initAdminInventoryPage,
  "admin-print-settings": initAdminPrintSettingsPage,
  "admin-message-queue": initAdminMessageQueuePage,
  "admin-knowledge-base": initAdminKnowledgeBasePage,
  print: initPrintPage,
  suppliers: initSuppliersPage,
  "general-assets": initGeneralAssetsPage,
  "admin-assets": initAdminAssetsPage,
  "intangible-assets": initIntangibleAssetsPage,
};

document.addEventListener("DOMContentLoaded", () => {
  const page = document.body.dataset.page;

  // 初始化移动端菜单
  MobileMenu.init();

  // 登录后的页面才需要导航/角色刷新；开放页（如资产批量领用）跳过以避免未登录请求
  if (page !== "asset-receive-batch") {
    initNavbar();
    loadRoleLabels();
    refreshNavRoleBadges();
  }

  const handler = pageHandlers[page];
  if (handler) handler();
});
