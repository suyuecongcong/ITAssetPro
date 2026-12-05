package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
)

// wecomSyncScheduler 负责企业微信成员自动同步
type wecomSyncScheduler struct {
	mu          sync.Mutex
	settings    *model.WeComSyncSettings
	timer       *time.Timer
	stopCh      chan struct{}
	running     bool
	executing   bool
	lastStarted time.Time
}

var globalWeComSync *wecomSyncScheduler
var wecomSyncOnce sync.Once
var ErrWeComSyncRunning = errors.New("wecom sync is running")

// InitWeComSyncScheduler 初始化并启动调度器
func InitWeComSyncScheduler(ctx context.Context) {
	wecomSyncOnce.Do(func() {
		globalWeComSync = &wecomSyncScheduler{
			stopCh: make(chan struct{}),
		}
	})
	if globalWeComSync != nil {
		globalWeComSync.start(ctx)
	}
}

// GetWeComSyncScheduler 获取全局调度器
func GetWeComSyncScheduler() *wecomSyncScheduler {
	return globalWeComSync
}

func (s *wecomSyncScheduler) start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	settings, err := model.LoadWeComSyncSettings()
	if err != nil {
		logger.Error("wecom sync: load settings failed:", "error", err)

	}
	s.settings = settings
	s.running = true
	go s.loop(ctx)
}

// ReloadSettings 更新配置并重新调度
func (s *wecomSyncScheduler) ReloadSettings(settings *model.WeComSyncSettings) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.settings = settings
	if s.timer != nil {
		s.timer.Stop()
	}
	if s.stopCh != nil {
		close(s.stopCh)
	}
	s.stopCh = make(chan struct{})
	s.running = true
	ctx := context.Background()
	go s.loop(ctx)
	s.mu.Unlock()
}

// loop 主循环，根据 settings 计算下次执行
func (s *wecomSyncScheduler) loop(ctx context.Context) {
	for {
		s.mu.Lock()
		settings := s.settings
		stopCh := s.stopCh
		if settings == nil {
			settings, _ = model.LoadWeComSyncSettings()
			s.settings = settings
		}
		if settings == nil || !settings.Enabled {
			s.mu.Unlock()
			return
		}
		delay := nextDelay(settings)
		if delay <= 0 {
			delay = time.Minute
		}
		s.timer = time.NewTimer(delay)
		s.mu.Unlock()

		select {
		case <-stopCh:
			return
		case <-ctx.Done():
			return
		case <-s.timer.C:
			s.runOnce(ctx)
		}
	}
}

// nextDelay 计算到下次执行的等待时间
func nextDelay(settings *model.WeComSyncSettings) time.Duration {
	if settings == nil {
		return time.Hour
	}
	settings.Normalize()
	now := time.Now()
	if strings.EqualFold(settings.Mode, "daily") {
		t, _ := time.Parse("15:04", settings.DailyTime)
		next := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
		if !next.After(now) {
			next = next.Add(24 * time.Hour)
		}
		return next.Sub(now)
	}
	mins := settings.IntervalMinutes
	if mins <= 0 {
		mins = 60
	}
	return time.Duration(mins) * time.Minute
}

// runOnce 执行一次同步
func (s *wecomSyncScheduler) runOnce(ctx context.Context) {
	s.mu.Lock()
	// 避免卡死：超过2分钟未结束则强制释放
	if s.executing && time.Since(s.lastStarted) > 10*time.Minute {
		// 清理可能卡住的状态
		s.executing = false
	}
	if s.executing {
		s.mu.Unlock()
		return
	}
	s.executing = true
	s.lastStarted = time.Now()
	settings := s.settings
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.executing = false
		s.mu.Unlock()
	}()
	if settings == nil || !settings.Enabled || settings.DepartmentID <= 0 {
		return
	}
	started := time.Now()
	logEntry := &model.WeComSyncLog{
		Mode:            settings.Mode,
		DepartmentID:    settings.DepartmentID,
		IncludeChildren: settings.IncludeChildren,
		IntervalMinutes: settings.IntervalMinutes,
		DailyTime:       settings.DailyTime,
		Status:          "running",
		StartedAt:       started,
		CreatedAt:       started,
	}
	_ = model.AddWeComSyncLog(logEntry)

	result, err := SyncWeComUsersDirect(settings.DepartmentID, settings.IncludeChildren, settings.DefaultRole, settings.DefaultStatus)
	status := "success"
	synced, updated, restored, skipped := 0, 0, 0, 0
	if result != nil {
		synced, updated, restored, skipped = result.Synced, result.Updated, result.Restored, result.Skipped
	}
	summary := fmt.Sprintf("同步 %d，更新 %d，恢复 %d，跳过 %d", synced, updated, restored, skipped)
	errMsg := ""
	if err != nil {
		status = "failed"
		errMsg = err.Error()
		summary = "执行失败"
	}
	finished := time.Now()
	update := map[string]interface{}{
		"status":      status,
		"summary":     summary,
		"error":       errMsg,
		"synced":      synced,
		"updated":     updated,
		"restored":    restored,
		"skipped":     skipped,
		"finished_at": &finished,
	}
	model.DB.Model(logEntry).Updates(update)

	// 更新 settings 的最近运行信息
	settings.LastRunAt = &finished
	settings.LastResult = fmt.Sprintf("%s (%s)", status, summary)
	next := time.Now().Add(nextDelay(settings))
	settings.NextRunAt = &next
	_ = model.SaveWeComSyncSettings(settings)
}

// ManualRun 手动触发一次，返回日志
func (s *wecomSyncScheduler) ManualRun(ctx context.Context) (*model.WeComSyncLog, error) {
	s.mu.Lock()
	if s.timer == nil {
		// 确保启动过调度器（以加载 settings）
		ctxBg := context.Background()
		s.mu.Unlock()
		s.start(ctxBg)
		s.mu.Lock()
	}
	// 避免卡死：超过2分钟未结束则强制释放
	if s.executing && time.Since(s.lastStarted) > 2*time.Minute {
		s.executing = false
	}
	if s.executing {
		s.mu.Unlock()
		return nil, ErrWeComSyncRunning
	}
	s.executing = true
	s.lastStarted = time.Now()
	settings := s.settings
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.executing = false
		s.mu.Unlock()
	}()
	if settings == nil || settings.DepartmentID <= 0 {
		return nil, fmt.Errorf("未配置部门")
	}
	started := time.Now()
	logEntry := &model.WeComSyncLog{
		Mode:            settings.Mode,
		DepartmentID:    settings.DepartmentID,
		IncludeChildren: settings.IncludeChildren,
		IntervalMinutes: settings.IntervalMinutes,
		DailyTime:       settings.DailyTime,
		Status:          "running",
		StartedAt:       started,
		CreatedAt:       started,
	}
	if err := model.AddWeComSyncLog(logEntry); err != nil {
		logger.Error("wecom sync: add log failed:", "error", err)

	}
	result, err := SyncWeComUsersDirect(settings.DepartmentID, settings.IncludeChildren, settings.DefaultRole, settings.DefaultStatus)
	status := "success"
	synced, updated, restored, skipped := 0, 0, 0, 0
	if result != nil {
		synced, updated, restored, skipped = result.Synced, result.Updated, result.Restored, result.Skipped
	}
	summary := fmt.Sprintf("同步 %d，更新 %d，恢复 %d，跳过 %d", synced, updated, restored, skipped)
	errMsg := ""
	if err != nil {
		status = "failed"
		errMsg = err.Error()
		summary = "执行失败"
	}
	finished := time.Now()
	update := map[string]interface{}{
		"status":      status,
		"summary":     summary,
		"error":       errMsg,
		"synced":      synced,
		"updated":     updated,
		"restored":    restored,
		"skipped":     skipped,
		"finished_at": &finished,
	}
	model.DB.Model(logEntry).Updates(update)

	settings.LastRunAt = &finished
	settings.LastResult = fmt.Sprintf("%s (%s)", status, summary)
	next := time.Now().Add(nextDelay(settings))
	settings.NextRunAt = &next
	_ = model.SaveWeComSyncSettings(settings)
	return logEntry, err
}
