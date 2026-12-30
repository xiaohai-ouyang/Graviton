package main

import (
	"strings"
	"time"

	"graviton/internal/appservice"
	"graviton/internal/storage"
)

func (a *App) GetQuotaRefreshSettings() (storage.QuotaRefreshSettings, error) {
	sf, _, err := a.storageMgr.LoadSettings()
	if err != nil {
		return storage.QuotaRefreshSettings{}, appservice.NewAppError("STORAGE_ERROR", "无法读取额度刷新设置")
	}
	if sf.QuotaRefresh != nil {
		return *sf.QuotaRefresh, nil
	}
	return storage.QuotaRefreshSettings{
		Enabled: true, CurrentMinutes: 5, OtherMinutes: 30,
		QianwenMinutes: 5, DeepSeekMinutes: 5, MiniMaxMinutes: 5,
	}, nil
}

func (a *App) SaveQuotaRefreshSettings(settings storage.QuotaRefreshSettings) error {
	for _, minutes := range []int{settings.CurrentMinutes, settings.OtherMinutes, settings.QianwenMinutes, settings.DeepSeekMinutes, settings.MiniMaxMinutes} {
		if minutes < 0 || minutes > 1440 {
			return appservice.NewAppError("INVALID_INTERVAL", "刷新间隔应为 0 到 1440 之间的整数")
		}
	}
	sf, _, err := a.storageMgr.LoadSettings()
	if err != nil {
		return appservice.NewAppError("STORAGE_ERROR", "无法读取额度刷新设置")
	}
	sf.QuotaRefresh = &settings
	if err := a.storageMgr.SaveSettings(sf); err != nil {
		return appservice.NewAppError("SAVE_FAILED", "无法保存额度刷新设置")
	}
	a.wakeQuotaRefresh("")
	return nil
}

// A wake-up never blocks a settings save or client launch.
func (a *App) wakeQuotaRefresh(switchedID string) {
	select {
	case a.quotaWake <- switchedID:
	default:
	}
}

// One scheduling pass at a time, with at most three accounts in flight.
// The ticker only checks local timestamps. Manual refreshes also move the deadline.
func (a *App) startAutoRefreshLoop() {
	go func() {
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		schedule := quotaSchedule{attempts: make(map[string]time.Time), startup: true}
		for {
			select {
			case <-a.stopAuto:
				return
			case id := <-a.quotaWake:
				if id != "" {
					schedule.switchedID = id
				}
			case <-timer.C:
			}
			a.refreshDueQuotas(&schedule, time.Now())
			timer.Reset(10 * time.Second)
		}
	}()
}

type quotaSchedule struct {
	attempts   map[string]time.Time
	startup    bool
	switchedID string
}

// Remember failed attempts too, so outages and stale reset timestamps don't cause a retry every tick.
func (s *quotaSchedule) due(now time.Time, key string, minutes int, refreshed string, resets ...string) bool {
	if minutes <= 0 {
		return false
	}
	last, _ := time.Parse(time.RFC3339, refreshed)
	if attempted := s.attempts[key]; attempted.After(last) {
		last = attempted
	}
	if s.startup || now.Sub(last) >= time.Duration(minutes)*time.Minute {
		return true
	}
	for _, value := range resets {
		reset, err := time.Parse(time.RFC3339, value)
		if err == nil && reset.After(last) && !now.Before(reset.Add(30*time.Second)) {
			return true
		}
	}
	return false
}

func runQuotaBatch[T any](a *App, schedule *quotaSchedule, now time.Time, prefix string, ids map[string]bool, refresh func(map[string]bool) ([]T, error)) bool {
	if len(ids) == 0 {
		return true
	}
	select {
	case <-a.stopAuto:
		return false
	default:
	}
	_, err := refresh(ids)
	if err != nil && strings.HasPrefix(err.Error(), "[BUSY]") {
		return false
	}
	for id := range ids {
		schedule.attempts[prefix+id] = now
	}
	return true
}

func (a *App) refreshDueQuotas(s *quotaSchedule, now time.Time) {
	cfg, err := a.GetQuotaRefreshSettings()
	if err != nil {
		return
	}
	if !cfg.Enabled {
		s.startup = false
		s.switchedID = ""
		return
	}

	ids := make(map[string]bool)
	if (cfg.CurrentMinutes > 0 || cfg.OtherMinutes > 0) && a.service != nil && !a.service.IsBusy() {
		accounts, err := a.service.ListAccounts()
		if err == nil {
			for _, acc := range accounts {
				if acc.IsForbidden || strings.Contains(acc.ErrorMessage, "invalid_grant") {
					continue
				}
				minutes := cfg.OtherMinutes
				if acc.IsCurrent || acc.ID == s.switchedID {
					minutes = cfg.CurrentMinutes
				}
				resets := []string{acc.ResetTime}
				for _, g := range acc.Groups {
					for _, b := range g.Buckets {
						resets = append(resets, b.ResetTime)
					}
				}
				if (acc.ID == s.switchedID && minutes > 0) || s.due(now, "ag/"+acc.ID, minutes, acc.LastRefreshedAt, resets...) {
					ids[acc.ID] = true
				}
			}
			if runQuotaBatch(a, s, now, "ag/", ids, a.refreshQuotas) {
				s.switchedID = ""
			}
		}
	}

	ids = make(map[string]bool)
	qs, _ := a.ListQianwenAccounts()
	for _, acc := range qs {
		q := acc.Quota
		var resets []string
		if q.Personal != nil {
			for _, cycle := range q.Personal.Cycles {
				resets = append(resets, cycle.ResetTime)
			}
		}
		if q.Team != nil {
			resets = append(resets, q.Team.ResetTime)
			for _, seat := range q.Team.SeatGroups {
				resets = append(resets, seat.NextResetTime)
			}
		}
		if !q.AuthExpired && s.due(now, "qw/"+acc.ID, cfg.QianwenMinutes, q.LastRefreshedAt, resets...) {
			ids[acc.ID] = true
		}
	}
	runQuotaBatch(a, s, now, "qw/", ids, a.refreshQianwenAccounts)

	ids = make(map[string]bool)
	ds, _ := a.ListDeepSeekAccounts()
	for _, acc := range ds {
		if !acc.Balance.AuthInvalid && s.due(now, "ds/"+acc.ID, cfg.DeepSeekMinutes, acc.Balance.LastRefreshedAt) {
			ids[acc.ID] = true
		}
	}
	runQuotaBatch(a, s, now, "ds/", ids, a.refreshDeepSeekAccounts)

	ids = make(map[string]bool)
	ms, _ := a.ListMiniMaxAccounts()
	for _, acc := range ms {
		q := acc.Quota
		if !q.AuthInvalid && !q.NotSubscribed && s.due(now, "mm/"+acc.ID, cfg.MiniMaxMinutes, q.LastRefreshedAt, q.Interval.ResetAt, q.Weekly.ResetAt) {
			ids[acc.ID] = true
		}
	}
	runQuotaBatch(a, s, now, "mm/", ids, a.refreshMiniMaxAccounts)
	s.startup = false
}
