package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/license"
	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/router"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

func main() {
	configPathFlag := flag.String("config", "", "config file path (default: ./config.yaml or env CONFIG_PATH)")
	sqliteFileFlag := flag.String("sqlite", "", "sqlite db file path override (env: DB_SQLITE_FILE)")
	flag.Parse()

	// 加载配置
	configPath := ""
	if configPathFlag != nil && *configPathFlag != "" {
		configPath = *configPathFlag
		if err := config.LoadConfig(configPath); err != nil {
			log.Fatalf("Failed to load config from %s: %v", configPath, err)
		}
	} else if envPath := os.Getenv("CONFIG_PATH"); envPath != "" {
		configPath = envPath
		if err := config.LoadConfig(configPath); err != nil {
			log.Fatalf("Failed to load config from %s: %v", configPath, err)
		}
	} else {
		exePath, _ := os.Executable()
		exeDir := filepath.Dir(exePath)
		candidates := []string{
			filepath.Join(exeDir, "config.yaml"),
			"config.yaml",
			filepath.Join(exeDir, "config", "config.yaml"),
			filepath.Join("config", "config.yaml"),
		}
		var lastErr error
		for _, p := range candidates {
			if err := config.LoadConfig(p); err == nil {
				lastErr = nil
				break
			} else {
				lastErr = err
			}
		}
		if lastErr != nil {
			log.Fatalf("Failed to load config from config.yaml: %v", lastErr)
		}
	}

	cfg := config.GetConfig()

	// 数据库配置兜底：未配置远程数据库时，默认使用本地 sqlite 并自动生成 ./data/itassetpro.db
	if cfg.Database.Type == "" {
		cfg.Database.Type = "sqlite"
	}

	// 可选：允许通过 flag/env 覆盖 sqlite 文件路径，避免依赖固定的 ./data 目录
	if sqliteFileFlag != nil && *sqliteFileFlag != "" {
		cfg.Database.SQLiteFile = *sqliteFileFlag
	} else if envSQLite := os.Getenv("DB_SQLITE_FILE"); envSQLite != "" {
		cfg.Database.SQLiteFile = envSQLite
	}
	if cfg.Database.Type != "postgresql" && cfg.Database.SQLiteFile == "" {
		cfg.Database.SQLiteFile = "./data/itassetpro.db"
	}

	// 初始化企业微信客户端（如果配置可用）
	if cfg.WeChat.CorpID != "" && cfg.WeChat.Secret != "" {
		util.InitDefaultWeChatClient(util.WeChatConfig{
			CorpID:        cfg.WeChat.CorpID,
			AgentID:       cfg.WeChat.AgentID,
			Secret:        cfg.WeChat.Secret,
			ContactSecret: cfg.WeChat.ContactSecret,
		})
	} else {
		log.Printf("WeChat integration not configured, skip initializing client")
	}

	// 初始化Snowflake
	if err := util.InitSnowflake(cfg.Snowflake.MachineID); err != nil {
		log.Fatalf("Failed to init snowflake: %v", err)
	}

	// 初始化JWT
	util.InitJWT(cfg.JWT.Secret)

	// 确保 sqlite 文件所在目录存在（不再强依赖 ./data 目录）
	if cfg.Database.Type != "postgresql" {
		dir := filepath.Dir(cfg.Database.SQLiteFile)
		if dir != "." && dir != "" {
			_ = os.MkdirAll(dir, 0o750)
		}
	}

	// 初始化数据库
	if err := model.InitDB(&cfg.Database); err != nil {
		log.Fatalf("Failed to init database: %v", err)
	}

	// 初始化授权系统
	{
		status := license.GetLicenseStatus()
		log.Printf("[LICENSE] 授权状态: %s | 资产: %v/%v | 设备码: %s",
			status["version"], status["asset_count"], status["asset_limit"], status["device_code"])
		if warning, ok := status["clock_warning"].(string); ok && warning != "" {
			log.Printf("[LICENSE] 警告: %s", warning)
		}
	}

	// 从数据库加载AI配置（同步到全局配置，供后续向量初始化使用）
	_ = util.GetAIConfig()

	// 初始化本地向量数据库 (chromem-go)
	vectorEnabled := isVectorConfigEnabled(cfg)
	if vectorEnabled {
		if err := service.InitChromemDB(); err != nil {
			log.Printf("Warning: Failed to init chromem vector DB: %v", err)
		} else {
			log.Printf("Chromem vector DB initialized successfully")
			service.AppLog("system", "向量数据库初始化成功")
			if _, err := service.RefreshToolDefinitionEmbeddings(context.Background()); err != nil {
				log.Printf("Warning: failed to refresh tool definitions: %v", err)
			}
		}
	} else {
		log.Printf("Vector config missing or disabled, skipping vector DB init")
	}

	// 初始化并启动待办通知服务
	service.InitTodoNotifier(cfg)
	if notifier := service.GetTodoNotifier(); notifier != nil {
		ctx := context.Background()
		notifier.StartScheduler(ctx)
	}
	// 初始化企微自动同步调度
	service.InitWeComSyncScheduler(context.Background())
	// 初始化资产净值月度刷新调度
	service.InitAssetNetValueScheduler(context.Background())

	// 初始化向量同步调度器
	if vectorEnabled {
		service.InitVectorSyncScheduler(context.Background())
	}

	// 确保上传目录存在
	_ = os.MkdirAll(cfg.Upload.Path, 0o750)

	// 设置Gin模式
	if cfg.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 创建Gin引擎
	// 开启 EnableDecoderUseNumber：让 ShouldBindJSON 把 JSON 数字解析成 json.Number，
	// 避免在解码到 map[string]interface{} 时把 >2^53 的雪花 ID 丢精度（统一由 toInt64Value 处理）。
	binding.EnableDecoderUseNumber = true
	r := gin.Default()
	r.MaxMultipartMemory = 32 << 20 // 32MB，匹配三张照片各 ≤10MB 的 multipart 上传

	// 安全：显式设置信任代理列表，避免默认信任所有代理
	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatalf("Failed to set trusted proxies: %v", err)
	}

	// 安全中间件
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.CSRF())

	// 初始化通知 worker pool
	service.InitNotifyPool(4)

	// 设置路由
	router.SetupRouter(r)

	// 启动服务器（支持优雅关闭）
	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("Server starting on %s", addr)
	log.Printf("Visit: http://localhost:%d", cfg.Server.Port)

	srv := &http.Server{Addr: addr, Handler: r}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// 等待中断信号，优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("Server forced to shutdown: %v", err)
	}
	service.ShutdownNotifyPool()
	log.Println("Server exited")
}

func isVectorConfigEnabled(cfg *config.Config) bool {
	return cfg != nil && cfg.AI.EnableVector
}
