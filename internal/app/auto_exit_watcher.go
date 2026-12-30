package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cs2backup/internal/backup"
	"cs2backup/internal/settings"
)

const (
	// DefaultAutoExitPollInterval is the background cs2.exe polling cadence in production.
	DefaultAutoExitPollInterval = 5 * time.Second
	// DefaultAutoExitSettleDelay waits briefly after cs2.exe exits so CS2 finishes flushing configs to disk.
	DefaultAutoExitSettleDelay = 3 * time.Second
	// AutoBackupCompletedEvent notifies visible desktop UI views to refresh account/snapshot state.
	AutoBackupCompletedEvent = "app:auto-backup-completed"
)

// AutoBackupCompletedPayload carries lightweight metadata emitted on AutoBackupCompletedEvent.
type AutoBackupCompletedPayload struct {
	AccountID  string `json:"account_id"`
	SnapshotID string `json:"snapshot_id"`
	Reason     string `json:"reason"`
}

// AutoExitWatcherOptions configures injectable seams for deterministic testing of the CS2 exit watcher.
// Any omitted field falls back to its production implementation.
type AutoExitWatcherOptions struct {
	IsCS2Running    func() (bool, error)
	ActiveAccountID func() string
	PollInterval    time.Duration
	SettleDelay     time.Duration
	Now             func() time.Time
	EventEmitter    EventEmitterFunc
}

type resolvedWatcherOptions struct {
	isCS2Running    func() (bool, error)
	activeAccountID func() string
	pollInterval    time.Duration
	settleDelay     time.Duration
	now             func() time.Time
	eventEmitter    EventEmitterFunc
}

// ConfigureAutoExitWatcher overrides watcher dependencies (intended for deterministic tests).
func (s *AppService) ConfigureAutoExitWatcher(opts AutoExitWatcherOptions) {
	s.watcherMu.Lock()
	s.watcherOpts = opts
	s.watcherCustom = true
	s.watcherMu.Unlock()
}

// HasCustomAutoExitWatcher reports whether custom watcher seams were configured via ConfigureAutoExitWatcher.
func (s *AppService) HasCustomAutoExitWatcher() bool {
	s.watcherMu.Lock()
	defer s.watcherMu.Unlock()
	return s.watcherCustom
}

func (s *AppService) resolveAutoExitWatcherOptions() resolvedWatcherOptions {
	s.watcherMu.Lock()
	opts := s.watcherOpts
	s.watcherMu.Unlock()

	isRunning := opts.IsCS2Running
	if isRunning == nil {
		isRunning = s.IsCS2Running
	}

	activeAccount := opts.ActiveAccountID
	if activeAccount == nil {
		activeAccount = func() string {
			s.mu.RLock()
			steamSvc := s.steamService
			s.mu.RUnlock()
			if steamSvc == nil {
				return ""
			}
			return steamSvc.GetActiveAccountID()
		}
	}

	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = DefaultAutoExitPollInterval
	}

	settleDelay := opts.SettleDelay
	if settleDelay < 0 {
		settleDelay = 0
	} else if settleDelay == 0 && !s.HasCustomAutoExitWatcher() {
		settleDelay = DefaultAutoExitSettleDelay
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return resolvedWatcherOptions{
		isCS2Running:    isRunning,
		activeAccountID: activeAccount,
		pollInterval:    pollInterval,
		settleDelay:     settleDelay,
		now:             nowFn,
		eventEmitter:    opts.EventEmitter,
	}
}

func (s *AppService) isAutoExitBackupEnabled() bool {
	s.mu.RLock()
	store := s.settingsStore
	s.mu.RUnlock()
	if store == nil {
		return settings.DefaultSettings().AutoBackupOnCS2Exit
	}
	return store.IsAutoBackupOnCS2ExitEnabled()
}

// StartAutoExitWatcher launches the lightweight background cs2.exe exit watcher.
// If a watcher is already running, it is stopped cleanly before starting the new loop.
func (s *AppService) StartAutoExitWatcher(parentCtx context.Context) {
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	s.StopAutoExitWatcher()

	opts := s.resolveAutoExitWatcherOptions()
	watchCtx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})

	s.watcherMu.Lock()
	s.watcherCancel = cancel
	s.watcherDone = done
	s.watcherMu.Unlock()

	go func() {
		defer close(done)
		s.runAutoExitWatcherLoop(watchCtx, opts)
	}()
}

// StopAutoExitWatcher cancels the background CS2 exit watcher and waits for its goroutine to exit.
func (s *AppService) StopAutoExitWatcher() {
	s.watcherMu.Lock()
	cancel := s.watcherCancel
	done := s.watcherDone
	s.watcherCancel = nil
	s.watcherDone = nil
	s.watcherMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (s *AppService) runAutoExitWatcherLoop(ctx context.Context, opts resolvedWatcherOptions) {
	wasRunning := false
	// Sample initial state immediately so if CS2 was already running at app startup,
	// its exit is caught on the very next transition.
	if s.isAutoExitBackupEnabled() {
		if running, err := opts.isCS2Running(); err == nil {
			wasRunning = running
		}
	}

	ticker := time.NewTicker(opts.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !s.isAutoExitBackupEnabled() {
				wasRunning = false
				continue
			}

			running, err := opts.isCS2Running()
			if err != nil {
				// Transient process-enumeration error: preserve previous state.
				continue
			}

			if running {
				wasRunning = true
				continue
			}

			if !wasRunning {
				continue
			}

			// Detected running -> exited (true -> false) transition.
			wasRunning = false

			if opts.settleDelay > 0 {
				timer := time.NewTimer(opts.settleDelay)
				select {
				case <-ctx.Done():
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					return
				case <-timer.C:
				}
			}

			// Re-check whether CS2 restarted during the settle window.
			runningAfterSettle, settleErr := opts.isCS2Running()
			if settleErr != nil {
				continue
			}
			if runningAfterSettle {
				wasRunning = true
				continue
			}

			// Re-check preference in case the user disabled auto-backup during settle.
			if !s.isAutoExitBackupEnabled() {
				continue
			}

			s.executeAutoExitBackup(ctx, opts)
		}
	}
}

func (s *AppService) executeAutoExitBackup(watchCtx context.Context, opts resolvedWatcherOptions) {
	accountID := strings.TrimSpace(opts.activeAccountID())
	if accountID == "" {
		return
	}

	s.mu.RLock()
	backupSvc := s.backupService
	s.mu.RUnlock()
	if backupSvc == nil {
		return
	}
	if backupSvc.GetSteamPath() == "" || backupSvc.GetBackupPath() == "" {
		return
	}

	res, err := backupSvc.CreateAutoExitSnapshotIfChanged(accountID, backup.AutoExitSnapshotNote)
	if err != nil {
		s.LogWarning(fmt.Sprintf("CS2 退出自动备份跳过 [AccountID %s]: %v", accountID, err))
		return
	}
	if res == nil || !res.Created || res.Snapshot == nil {
		return
	}

	s.LogSuccessDetail(
		"backup",
		fmt.Sprintf("%s/%s", accountID, res.Snapshot.ID),
		fmt.Sprintf(
			"CS2 退出自动备份完成 [AccountID %s, 快照 %s, 文件数 %d, 变动 %d 项]",
			accountID, res.Snapshot.ID, res.Snapshot.TotalFiles, len(res.Changes),
		),
		res.Changes,
	)

	if len(res.DroppedVersions) > 0 {
		s.LogInfo(fmt.Sprintf(
			"账号 [%s] 历史版本超出上限 %d，已清理最旧的 %d 个: %s",
			accountID, backupSvc.GetRetentionLimit(), len(res.DroppedVersions), strings.Join(res.DroppedVersions, ", "),
		))
	}

	payload := AutoBackupCompletedPayload{
		AccountID:  accountID,
		SnapshotID: res.Snapshot.ID,
		Reason:     res.Reason,
	}

	if opts.eventEmitter != nil {
		opts.eventEmitter(watchCtx, AutoBackupCompletedEvent, payload)
	} else {
		s.emitEvent(AutoBackupCompletedEvent, payload)
	}
}
