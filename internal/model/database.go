package model

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	"ITAssetPro/config"
	pkglogger "ITAssetPro/internal/pkg/logger"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// DB 全局数据库实例
var DB *gorm.DB

// InitDB 初始化数据库连接
func InitDB(cfg *config.DatabaseConfig) error {
	baseDB, err := openDatabase(cfg)
	if err != nil {
		return err
	}
	DB = baseDB

	// 自动迁移
	if err := autoMigrate(); err != nil {
		return fmt.Errorf("failed to migrate database: %w", err)
	}

	// 回填入库时间（一次性迁移）
	if err := backfillInboundDate(); err != nil {
		pkglogger.Error("Warning: failed to backfill inbound_date:", "error", err)
	}

	// 根据存储的设置尝试切换数据库（例如远程 PostgreSQL）
	if err := maybeSwitchDatabaseFromSettings(); err != nil {
		pkglogger.Error("Warning: failed to switch database based on stored settings:", "error", err)

	}

	// 初始化测试数据
	if err := initSeedData(); err != nil {
		if os.Getenv("ITASSETPRO_DEPLOYMENT") != "" {
			return fmt.Errorf("failed to initialize deployment data: %w", err)
		}
		pkglogger.Error("Warning: failed to init seed data:", "error", err)

	}
	if err := ensureTodoNotificationSettingsDefaults(); err != nil {
		pkglogger.Error("Warning: failed to ensure todo notification defaults:", "error", err)

	}
	if err := EnsureToolDefinitionDefaults(); err != nil {
		pkglogger.Error("Warning: failed to ensure tool definition defaults:", "error", err)

	}
	if err := EnsureGovernedAIToolDefaults(DB); err != nil {
		pkglogger.Error("Warning: failed to ensure governed AI tool defaults:", "error", err)

	}
	if err := EnsureWorkflowTemplateDefaults(); err != nil {
		pkglogger.Error("Warning: failed to ensure workflow template defaults:", "error", err)

	}
	if err := ensureAssetCategoryDefinitions(); err != nil {
		pkglogger.Error("Warning: failed to ensure asset category definitions:", "error", err)

	}

	return nil
}

// autoMigrate 自动迁移数据库表（可通过配置关闭）
func autoMigrate() error {
	if DB == nil {
		return fmt.Errorf("database is not initialized")
	}
	cfg := config.GetConfig()
	enabled := true
	if cfg != nil && cfg.Database.AutoMigrate != nil && !*cfg.Database.AutoMigrate {
		pkglogger.Info("AutoMigrate disabled by config")
		enabled = false
	}
	return PrepareDatabaseSchema(DB, enabled)
}

// PrepareDatabaseSchema runs the production schema migration when enabled and
// always validates the resulting schema before the database is used.
func PrepareDatabaseSchema(db *gorm.DB, autoMigrateEnabled bool) error {
	if db == nil {
		return validateSchemaFor(db)
	}
	if !autoMigrateEnabled {
		if err := ValidateDatabaseMigrations(db); err != nil {
			return err
		}
		return validateSchemaFor(db)
	}
	return autoMigrateFor(db)
}

func autoMigrateFor(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("db is nil")
	}
	if err := RunDatabaseMigrations(db); err != nil {
		return err
	}
	// 先在禁用外键检查的情况下创建存在循环依赖的核心表
	if err := migrateWithoutForeignKeysFor(db, []interface{}{&User{}, &Department{}}); err != nil {
		return err
	}
	if err := db.AutoMigrate(registeredModels()...); err != nil {
		return err
	}
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_intangible_asset_flows_posting_key ON intangible_asset_flows(posting_key)").Error; err != nil {
		return fmt.Errorf("create intangible posting key index: %w", err)
	}
	if err := backfillWithdrawnPurchaseAssets(db); err != nil {
		return err
	}
	if err := backfillLegacyGeneralStockBatches(db); err != nil {
		return err
	}
	if err := backfillLegacyIntangibleAssignments(db); err != nil {
		return err
	}
	return validateSchemaFor(db)
}

// migrateWithoutForeignKeys 在禁用外键约束的情况下迁移模型，用于解决循环依赖
func migrateWithoutForeignKeysFor(db *gorm.DB, models []interface{}) error {
	original := db.Config.DisableForeignKeyConstraintWhenMigrating
	db.Config.DisableForeignKeyConstraintWhenMigrating = true
	defer func() {
		db.Config.DisableForeignKeyConstraintWhenMigrating = original
	}()
	for _, model := range models {
		if err := db.AutoMigrate(model); err != nil {
			return err
		}
	}
	return nil
}

// backfillInboundDate 一次性回填入库时间：对 inbound_date 为空的资产，从资产流水或创建时间填充
func backfillInboundDate() error {
	if DB == nil {
		return nil
	}
	// 检查是否需要回填
	var nullCount int64
	DB.Model(&ITAsset{}).Where("inbound_date IS NULL").Count(&nullCount)
	if nullCount == 0 {
		return nil
	}
	pkglogger.Info("Backfilling inbound_date for assets", "count", nullCount)

	// 从 it_asset_flows 中获取每个资产的首次入库时间
	type flowTime struct {
		AssetID   int64
		CreatedAt time.Time
	}
	var flows []flowTime
	DB.Model(&ITAssetFlow{}).
		Select("asset_id, MIN(created_at) as created_at").
		Where("flow_type = ?", ITFlowTypeInbound).
		Group("asset_id").
		Scan(&flows)

	flowMap := make(map[int64]time.Time, len(flows))
	for _, f := range flows {
		flowMap[f.AssetID] = f.CreatedAt
	}

	// 分批回填
	var assets []ITAsset
	DB.Where("inbound_date IS NULL").FindInBatches(&assets, 100, func(tx *gorm.DB, batch int) error {
		for i := range assets {
			if t, ok := flowMap[assets[i].ID]; ok {
				assets[i].InboundDate = &t
			} else {
				t := assets[i].CreatedAt
				assets[i].InboundDate = &t
			}
			tx.Model(&assets[i]).Update("inbound_date", assets[i].InboundDate)
		}
		return nil
	})
	return nil
}

// initSeedData 初始化测试数据
func initSeedData() error {
	mode := os.Getenv("ITASSETPRO_DEPLOYMENT")
	if mode == "" {
		return seedInitialDatabase(DB, mode)
	}
	return DB.Transaction(func(tx *gorm.DB) error { return seedInitialDatabase(tx, mode) })
}

func seedInitialDatabase(tx *gorm.DB, mode string) error {
	// 检查是否已有数据
	var count int64
	if err := tx.Model(&User{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	password := "admin123"
	if mode != "" {
		password = os.Getenv("ITASSETPRO_ADMIN_PASSWORD")
		if len(password) < 12 || len(password) > 72 {
			return fmt.Errorf("first deployment requires ITASSETPRO_ADMIN_PASSWORD with 12 to 72 bytes")
		}
	}
	adminPasswordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	pkglogger.Info("Initializing seed data...")

	// 部门数据现在完全从企业微信同步，不再创建默认部门

	// 创建资产类别
	var categoryCount int64
	if err := tx.Model(&AssetCategory{}).Count(&categoryCount).Error; err != nil {
		return err
	}
	if categoryCount == 0 {
		for _, cat := range DefaultAssetCategories() {
			cat.ID = 0
			if err := tx.Create(&cat).Error; err != nil {
				return err
			}
		}
	}

	admin := User{ID: 100, Username: "admin", PasswordHash: string(adminPasswordHash), RealName: "系统管理员", Role: RoleAdmin, DepartmentID: nil, Status: UserStatusActive}
	if err := tx.Create(&admin).Error; err != nil {
		return err
	}
	if mode == "production" {
		return nil
	}

	// 初始化默认待办通知设置
	var todoSettingCount int64
	if err := tx.Model(&TodoNotificationSetting{}).Count(&todoSettingCount).Error; err != nil {
		return err
	}
	if todoSettingCount == 0 {
		defaults := []TodoNotificationSetting{
			{
				Name:            "即时待办提醒",
				TriggerType:     TodoTriggerImmediate,
				Enabled:         true,
				IntervalMinutes: 0,
				TargetRoles:     StringList{RoleAssetAdmin, RoleITEngineer, RoleFinance, RolePurchase},
			},
			{
				Name:            "逾期待办提醒",
				TriggerType:     TodoTriggerOverdue,
				Enabled:         true,
				IntervalMinutes: 60,
				TargetRoles:     StringList{RoleAssetAdmin, RoleITEngineer, RoleFinance, RolePurchase},
			},
		}
		for _, setting := range defaults {
			if err := tx.Create(&setting).Error; err != nil {
				return err
			}
		}
	}

	// 创建示例资产
	now := time.Now()
	warrantyEnd := now.AddDate(3, 0, 0)
	assets := []ITAsset{
		{
			ID:                      1,
			AssetNo:                 "ZC-2025-NB-00000001",
			Category:                CategoryLaptop,
			Name:                    "ThinkPad X1 Carbon",
			Brand:                   "Lenovo",
			Model:                   "X1 Carbon Gen 11",
			SN:                      "PF3XXXXX",
			Specifications:          Specifications{CPU: "i7-1365U", Memory: "16GB", Storage: "512GB SSD"},
			PurchaseDate:            &now,
			PurchasePrice:           12999.00,
			Supplier:                "联想官方商城",
			WarrantyYears:           3,
			WarrantyEndDate:         &warrantyEnd,
			Status:                  AssetStatusInUse,
			Location:                "平台研发部-工位A01",
			ResponsibleUserID:       int64Ptr(5),
			ResponsibleDepartmentID: int64Ptr(6),
		},
		{
			ID:              2,
			AssetNo:         "ZC-2025-NB-00000002",
			Category:        CategoryLaptop,
			Name:            "MacBook Pro 14",
			Brand:           "Apple",
			Model:           "MacBook Pro 14 M3",
			SN:              "C02XXXXXXX",
			Specifications:  Specifications{CPU: "M3 Pro", Memory: "18GB", Storage: "512GB SSD"},
			PurchaseDate:    &now,
			PurchasePrice:   16999.00,
			Supplier:        "Apple官方商城",
			WarrantyYears:   1,
			WarrantyEndDate: &warrantyEnd,
			Status:          AssetStatusIdle,
			Location:        "总部-资产仓库",
		},
	}
	for _, asset := range assets {
		if mode == "test" {
			asset.ResponsibleUserID = nil
			asset.ResponsibleDepartmentID = nil
		}
		if err := tx.Create(&asset).Error; err != nil {
			return err
		}
	}

	pkglogger.Info("Seed data initialized successfully")

	return nil
}

func ensureTodoNotificationSettingsDefaults() error {
	defaults := []TodoNotificationSetting{
		{
			Name:            "采购入库-资产接收提醒",
			TriggerType:     TodoTriggerPurchaseEntryAssetAdmin,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleAssetAdmin},
		},
		{
			Name:            "采购入库-IT确认提醒",
			TriggerType:     TodoTriggerPurchaseEntryITEngineer,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleITEngineer},
		},
		{
			Name:            "采购入库-财务建卡提醒",
			TriggerType:     TodoTriggerPurchaseEntryFinance,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleFinance},
		},
		{
			Name:            "报废-IT评估提醒",
			TriggerType:     TodoTriggerScrapITEngineer,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleITEngineer},
		},
		{
			Name:            "报废-资产管理员提醒",
			TriggerType:     TodoTriggerScrapAssetAdmin,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleAssetAdmin},
		},
		{
			Name:            "报废-财务确认提醒",
			TriggerType:     TodoTriggerScrapFinance,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleFinance},
		},
		{
			Name:            "报废-采购处理提醒",
			TriggerType:     TodoTriggerScrapPurchase,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RolePurchase},
		},
		{
			Name:            "资产领用确认通知",
			TriggerType:     TodoTriggerAssetReceiveConfirmed,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleAssetAdmin, RoleITEngineer},
		},
		{
			Name:            "资产领用取消通知",
			TriggerType:     TodoTriggerAssetReceiveCanceled,
			Enabled:         true,
			IntervalMinutes: 0,
			TargetRoles:     StringList{RoleAssetAdmin, RoleITEngineer},
		},
	}

	for _, setting := range defaults {
		var count int64
		if err := DB.Model(&TodoNotificationSetting{}).Where("trigger_type = ?", setting.TriggerType).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		if err := DB.Create(&setting).Error; err != nil {
			return err
		}
	}
	return nil
}

func ensureAssetCategoryDefinitions() error {
	if DB == nil {
		return nil
	}

	legacyToCanonical := map[string]string{
		"desktop":       CategoryPC,
		"laptop":        CategoryNB,
		"display":       CategoryMON,
		"monitor":       CategoryMON,
		"printer":       CategoryPTR,
		"projector":     CategoryPRJ,
		"server":        CategorySVR,
		"workstation":   CategoryWST,
		"industrial_pc": CategoryWST,
		"network":       CategorySW,
		"other":         CategoryWST,
		"pc":            CategoryPC,
		"nb":            CategoryNB,
		"mon":           CategoryMON,
		"ptr":           CategoryPTR,
		"prj":           CategoryPRJ,
		"svr":           CategorySVR,
		"svt":           CategorySVT,
		"wst":           CategoryWST,
		"gpu":           CategoryGPU,
		"mhd":           CategoryMHD,
		"sto":           CategorySTO,
		"sw":            CategorySW,
		"rt":            CategoryRT,
		"fw":            CategoryFW,
		"ac":            CategoryAC,
		"ap":            CategoryAP,
	}

	for from, to := range legacyToCanonical {
		if from == "" || to == "" || from == to {
			continue
		}
		if err := DB.Model(&Asset{}).Where("category = ?", from).Update("category", to).Error; err != nil {
			return err
		}
		if err := DB.Model(&AssetCategory{}).Where("value = ?", from).Update("value", to).Error; err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "unique") {
				return err
			}
		}
	}

	for _, cat := range defaultAssetCategoryDefinitions() {
		var existing AssetCategory
		err := DB.Where("value = ?", cat.Value).First(&existing).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				toCreate := cat
				toCreate.ID = 0
				if createErr := DB.Create(&toCreate).Error; createErr != nil {
					return createErr
				}
				existing = toCreate
			} else {
				return err
			}
		}
		updates := map[string]interface{}{"built_in": true}
		if cat.AssetType == AssetTypeGeneral {
			updates["asset_type"] = cat.AssetType
			updates["tracking_mode"] = cat.TrackingMode
			updates["returnable"] = cat.Returnable
			updates["repairable"] = cat.Repairable
			updates["finance_required"] = cat.FinanceRequired
			updates["field_schema"] = cat.FieldSchema
			updates["issue_target_types"] = cat.IssueTargetTypes
		}
		if err := DB.Model(&existing).Updates(updates).Error; err != nil {
			return err
		}
	}

	legacyValues := make([]string, 0, len(legacyToCanonical))
	for from := range legacyToCanonical {
		legacyValues = append(legacyValues, from)
	}
	if len(legacyValues) > 0 {
		if err := DB.Where("built_in = ? AND value IN ?", true, legacyValues).Delete(&AssetCategory{}).Error; err != nil {
			return err
		}
	}

	return nil
}

// int64Ptr 返回int64指针
func int64Ptr(i int64) *int64 {
	return &i
}

// GetDB 获取数据库实例
func GetDB() *gorm.DB {
	return DB
}

// registeredModels 返回所有需要同步/迁移的模型
func registeredModels() []interface{} {
	return []interface{}{
		&NewPurchaseAttachment{},
		&FormDraft{},
		&User{},
		&SessionToken{},
		&Department{},
		&DepartmentManagerAssignment{},
		&DepartmentITEngineerAssignment{},
		&DepartmentRoleAssignment{},
		&AppSetting{},
		&Asset{},
		&AssetCategory{},
		&AssetReceiveBatchEvent{},
		&AssetReceiveEvent{},
		&Supplier{},
		&ITAsset{},
		&ITInboundOrder{},
		&ITInboundOrderItem{},
		&ITOutboundOrder{},
		&ITOutboundOrderItem{},
		&ITReturnOrder{},
		&ITReturnOrderItem{},
		&ITRepairOrder{},
		&ITScrapOrder{},
		&ITScrapOrderItem{},
		&ITAssetFlow{},
		&AssetFlow{},
		&RepairRequest{},
		&WorkflowInstance{},
		&WorkflowStep{},
		&WorkflowDelegation{},
		&WorkflowTemplate{},
		&PrintRecord{},
		&AcceptanceCapitalizationPrint{},
		&WxUser{},
		&WxDepartment{},
		&WxMessage{},
		&TodoNotificationSetting{},
		&OperationLog{},
		&NotificationLog{},
		&InventoryTask{},
		&InventoryRecord{},
		&GeneralItem{},
		&GeneralStock{},
		&GeneralOrder{},
		&GeneralOrderItem{},
		&GeneralFlow{},
		&GeneralRepairOrder{},
		// Phase 2: 通用资产操作子表
		&GeneralInboundOrder{},
		&GeneralInboundOrderItem{},
		&GeneralOutboundOrder{},
		&GeneralOutboundOrderItem{},
		&GeneralReturnOrder{},
		&GeneralReturnOrderItem{},
		&GeneralAssetFlow{},
		&GeneralStockBatch{},
		&GeneralAssetUnit{},
		&GeneralAssetAllocation{},
		// Phase 3: 行政资产
		&AdminAsset{},
		&AdminConsumableItem{},
		&AdminConsumableStock{},
		&AdminInboundOrder{},
		&AdminInboundOrderItem{},
		&AdminOutboundOrder{},
		&AdminOutboundOrderItem{},
		&AdminReturnOrder{},
		&AdminReturnOrderItem{},
		&AdminRepairOrder{},
		&AdminScrapOrder{},
		&AdminScrapOrderItem{},
		&AdminAssetFlow{},
		&AdminConsumableInboundOrder{},
		&AdminConsumableInboundOrderItem{},
		&AdminConsumableOutboundOrder{},
		&AdminConsumableOutboundOrderItem{},
		&AdminConsumableReturnOrder{},
		&AdminConsumableReturnOrderItem{},
		&AdminConsumableFlow{},
		// Phase 4: 无形资产
		&IntangibleAsset{},
		&IntangibleInboundOrder{},
		&IntangibleInboundOrderItem{},
		&IntangibleOutboundOrder{},
		&IntangibleOutboundOrderItem{},
		&IntangibleScrapOrder{},
		&IntangibleScrapOrderItem{},
		&IntangibleAssetFlow{},
		&WeComSyncLog{},
		&AssetSnapshot{},
		&VectorDocument{},
		&ChatSession{},
		&ChatHistory{},
		&KnowledgeBaseEntry{},
		&ToolDefinition{},
		&AIToolVersion{},
		&AIActionProposal{},
		&AIToolAuditLog{},
		&ChatSessionMemory{},
		&License{},
		// API 开放平台
		&APIKey{},
		&APIAccessLog{},
		&ExternalAPIDef{},
	}
}

func openDatabase(cfg *config.DatabaseConfig) (*gorm.DB, error) {
	dialector, err := buildDialector(cfg)
	if err != nil {
		return nil, err
	}
	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Info),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

func buildDialector(cfg *config.DatabaseConfig) (gorm.Dialector, error) {
	if cfg == nil {
		return nil, fmt.Errorf("database config is nil")
	}
	if strings.EqualFold(cfg.Type, "postgresql") {
		if cfg.Port == 0 {
			cfg.Port = 5432
		}
		dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
			cfg.Host, cfg.Port, cfg.Username, cfg.Password, cfg.Database)
		return postgres.Open(dsn), nil
	}
	sqliteFile := strings.TrimSpace(cfg.SQLiteFile)
	if sqliteFile == "" {
		sqliteFile = "./data/itassetpro.db"
	}
	return sqlite.Open(sqliteFile + "?_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL"), nil
}

func maybeSwitchDatabaseFromSettings() error {
	if DB == nil {
		return fmt.Errorf("database not initialized")
	}
	settings, err := LoadDatabaseSettings()
	if err != nil {
		return err
	}
	if settings == nil || !strings.EqualFold(settings.Mode, "postgresql") {
		return nil
	}
	if strings.TrimSpace(settings.PostgresHost) == "" {
		return nil
	}
	targetCfg := &config.DatabaseConfig{
		Type:     "postgresql",
		Host:     settings.PostgresHost,
		Port:     settings.PostgresPort,
		Username: settings.PostgresUsername,
		Password: settings.PostgresPassword,
		Database: settings.PostgresDatabase,
	}
	newDB, err := openDatabase(targetCfg)
	if err != nil {
		return err
	}
	if err := autoMigrateFor(newDB); err != nil {
		return err
	}
	_ = closeDB(DB)
	DB = newDB
	return nil
}

func closeDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// OpenDatabase 对外暴露的数据库打开方法
func OpenDatabase(cfg *config.DatabaseConfig) (*gorm.DB, error) {
	return openDatabase(cfg)
}

// CloseDatabase 对外暴露的关闭方法
func CloseDatabase(db *gorm.DB) error {
	return closeDB(db)
}

// MeasureDBLatency 使用 Ping 测试数据库延迟（毫秒）
func MeasureDBLatency(db *gorm.DB) (float64, error) {
	if db == nil {
		return 0, fmt.Errorf("db is nil")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return 0, err
	}
	start := time.Now()
	if err := sqlDB.Ping(); err != nil {
		return 0, err
	}
	duration := time.Since(start)
	return float64(duration) / float64(time.Millisecond), nil
}

// SyncDatabaseData 将 source 中的数据同步至 target
func SyncDatabaseData(source, target *gorm.DB) error {
	if source == nil || target == nil {
		return fmt.Errorf("source or target db is nil")
	}
	if err := dropAllTables(target); err != nil {
		return err
	}
	if err := autoMigrateFor(target); err != nil {
		return err
	}
	return copyAllTables(source, target)
}

func dropAllTables(db *gorm.DB) error {
	models := registeredModels()
	disableFK := strings.EqualFold(db.Dialector.Name(), "postgres")
	if disableFK {
		if err := db.Exec("SET session_replication_role = 'replica'").Error; err != nil {
			return err
		}
		defer db.Exec("SET session_replication_role = 'origin'")
	}
	for i := len(models) - 1; i >= 0; i-- {
		model := models[i]
		if err := db.Migrator().DropTable(model); err != nil {
			// 如果表不存在或无法删除，忽略 not exist 错误
			msg := strings.ToLower(err.Error())
			if !strings.Contains(msg, "does not exist") && !strings.Contains(msg, "no such table") {
				return err
			}
		}
	}
	return nil
}

func copyAllTables(source, target *gorm.DB) error {
	models := registeredModels()
	disableFK := strings.EqualFold(target.Dialector.Name(), "postgres")
	if disableFK {
		if err := target.Exec("SET session_replication_role = 'replica'").Error; err != nil {
			return err
		}
		defer target.Exec("SET session_replication_role = 'origin'")
	}
	for _, model := range models {
		if err := copyTable(source, target, model); err != nil {
			return err
		}
	}
	return nil
}

func copyTable(source, target *gorm.DB, model interface{}) error {
	valType := reflect.TypeOf(model)
	for valType.Kind() == reflect.Pointer {
		valType = valType.Elem()
	}
	sliceType := reflect.SliceOf(valType)
	batchPtr := reflect.New(sliceType)
	batchSize := 500
	result := source.Model(model).FindInBatches(batchPtr.Interface(), batchSize, func(tx *gorm.DB, batch int) error {
		batchSlice := batchPtr.Elem()
		if batchSlice.Len() == 0 {
			return nil
		}
		if err := target.Session(&gorm.Session{CreateBatchSize: batchSize}).Create(batchPtr.Interface()).Error; err != nil {
			return err
		}
		batchSlice.SetLen(0)
		return nil
	})
	if result.Error != nil {
		return result.Error
	}
	return nil
}
