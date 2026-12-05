package service

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
)

const settingAssetNetValueLastRunMonth = "asset.net_value.last_run_month"

type assetNetValueScheduler struct {
	mu      sync.Mutex
	timer   *time.Timer
	stopCh  chan struct{}
	running bool
}

var (
	globalAssetNetValueScheduler *assetNetValueScheduler
	assetNetValueSchedulerOnce   sync.Once
)

func InitAssetNetValueScheduler(ctx context.Context) {
	assetNetValueSchedulerOnce.Do(func() {
		globalAssetNetValueScheduler = &assetNetValueScheduler{
			stopCh: make(chan struct{}),
		}
	})
	if globalAssetNetValueScheduler != nil {
		globalAssetNetValueScheduler.start(ctx)
	}
}

func (s *assetNetValueScheduler) start(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	stopCh := s.stopCh
	s.mu.Unlock()

	go s.loop(ctx, stopCh)
}

func (s *assetNetValueScheduler) loop(ctx context.Context, stopCh chan struct{}) {
	if err := refreshAssetNetValueMonthly(ctx, time.Now()); err != nil {
		logger.Error("asset net value scheduler: initial refresh failed:", "error", err)

	}

	for {
		now := time.Now()
		delay := nextMonthlyRunDelay(now)
		timer := time.NewTimer(delay)

		s.mu.Lock()
		s.timer = timer
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-stopCh:
			timer.Stop()
			return
		case runAt := <-timer.C:
			if err := refreshAssetNetValueMonthly(ctx, runAt); err != nil {
				logger.Error("asset net value scheduler: monthly refresh failed:", "error", err)

			}
		}
	}
}

func nextMonthlyRunDelay(now time.Time) time.Duration {
	loc := now.Location()
	next := time.Date(now.Year(), now.Month()+1, 1, 0, 5, 0, 0, loc)
	if !next.After(now) {
		next = next.AddDate(0, 1, 0)
	}
	return next.Sub(now)
}

func refreshAssetNetValueMonthly(ctx context.Context, asOf time.Time) error {
	_ = ctx
	currentMonth := asOf.Format("2006-01")
	lastMonth, err := model.GetSettingValue(settingAssetNetValueLastRunMonth)
	if err != nil {
		return fmt.Errorf("load last run month: %w", err)
	}
	if lastMonth == currentMonth {
		return nil
	}

	type assetFinance struct {
		ID                int64
		OriginalValue     float64
		DepreciationYears int
		PurchaseDate      *time.Time
		CreatedAt         time.Time
		NetValue          float64
	}

	var assets []assetFinance
	if err := model.DB.Model(&model.Asset{}).
		Select("id, original_value, depreciation_years, purchase_date, created_at, net_value").
		Where("original_value > 0 AND depreciation_years > 0").
		Find(&assets).Error; err != nil {
		return fmt.Errorf("query assets failed: %w", err)
	}

	updated := 0
	for _, asset := range assets {
		purchaseDate := asset.CreatedAt
		if asset.PurchaseDate != nil {
			purchaseDate = *asset.PurchaseDate
		}
		netValue := calculateAssetNetValue(asset.OriginalValue, asset.DepreciationYears, purchaseDate, asOf)
		if math.Abs(netValue-asset.NetValue) < 0.005 {
			continue
		}
		if err := model.DB.Model(&model.Asset{}).Where("id = ?", asset.ID).Update("net_value", netValue).Error; err != nil {
			logger.Error("asset net value scheduler: update asset failed id=%d err=", "data", asset.ID, "error", err)

			continue
		}
		updated++
	}

	if err := model.SetSettingValue(settingAssetNetValueLastRunMonth, currentMonth); err != nil {
		return fmt.Errorf("save last run month: %w", err)
	}

	logger.Info("asset net value scheduler: month= refreshed / assets", "data", currentMonth, updated, len(assets))
	return nil
}

func calculateAssetNetValue(originalValue float64, depreciationYears int, purchaseDate time.Time, asOf time.Time) float64 {
	if originalValue <= 0 {
		return 0
	}
	if depreciationYears <= 0 {
		return roundAssetFinanceAmount(originalValue)
	}
	monthsElapsed := calcMonthsElapsed(purchaseDate, asOf)
	if monthsElapsed <= 0 {
		return roundAssetFinanceAmount(originalValue)
	}
	depMonths := depreciationYears * 12
	if depMonths <= 0 {
		return roundAssetFinanceAmount(originalValue)
	}
	depreciation := (float64(monthsElapsed) / float64(depMonths)) * originalValue
	if depreciation > originalValue {
		depreciation = originalValue
	}
	netValue := originalValue - depreciation
	if netValue < 0 {
		netValue = 0
	}
	return roundAssetFinanceAmount(netValue)
}

func calcMonthsElapsed(from time.Time, to time.Time) int {
	y1, m1, d1 := from.Date()
	y2, m2, d2 := to.Date()
	months := (y2-y1)*12 + int(m2-m1)
	if d2 < d1 {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

func roundAssetFinanceAmount(value float64) float64 {
	return float64(int64(value*100+0.5)) / 100
}
