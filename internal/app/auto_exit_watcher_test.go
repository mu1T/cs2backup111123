package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cs2backup/internal/backup"
	"cs2backup/internal/settings"
	"cs2backup/internal/steam"
	"cs2backup/internal/testutil"
)

func setupWatcherTestEnv(t *testing.T, accountID, videoContent, launchOpts string) (*AppService, string, string, string) {
	t.Helper()
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backup")

	cfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(cfgDir, "cs2_video.txt")
	if err := os.WriteFile(videoPath, []byte(videoContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Seed a real Game CFG file to ensure Auto Exit Snapshot never backs up Game CFG.
	gameCfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	if err := os.MkdirAll(gameCfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameCfgDir, "autoexec.cfg"), []byte("echo hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	svc.SetSettingsAutoStartHooksForTesting(
		func() (bool, error) { return false, nil },
		func(bool) error { return nil },
	)
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}
	if launchOpts != "" {
		if err := svc.SetLaunchOptions(accountID, launchOpts); err != nil {
			t.Fatalf("SetLaunchOptions failed: %v", err)
		}
	}

	t.Cleanup(func() {
		svc.Shutdown()
	})
	return svc, steamDir, backupDir, videoPath
}

func waitForCondition(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s after %v", desc, timeout)
}

func TestAutoExitWatcher_RunningToExitedCreatesBaselineAndEmitsEvent(t *testing.T) {
	const accountID = "123456789"
	svc, _, backupDir, _ := setupWatcherTestEnv(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-novid -freq 240",
	)

	var running atomic.Bool
	var pollCount atomic.Int32
	var eventsMu sync.Mutex
	var events []AutoBackupCompletedPayload

	svc.ConfigureAutoExitWatcher(AutoExitWatcherOptions{
		IsCS2Running: func() (bool, error) {
			pollCount.Add(1)
			return running.Load(), nil
		},
		ActiveAccountID: func() string { return accountID },
		PollInterval:    10 * time.Millisecond,
		SettleDelay:     25 * time.Millisecond,
		EventEmitter: func(_ context.Context, name string, data ...interface{}) {
			if name == AutoBackupCompletedEvent && len(data) == 1 {
				if payload, ok := data[0].(AutoBackupCompletedPayload); ok {
					eventsMu.Lock()
					events = append(events, payload)
					eventsMu.Unlock()
				}
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.StartAutoExitWatcher(ctx)

	// CS2 has not run yet -> after several polls, zero snapshots created.
	waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= 4 }, "initial idle polls")
	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 0 {
		t.Fatalf("expected 0 snapshots before CS2 runs, got %d", len(snaps))
	}

	// Simulate CS2 launching and staying running across polls.
	running.Store(true)
	seenWhileRunning := pollCount.Load()
	waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= seenWhileRunning+2 }, "polls while CS2 running")

	// Simulate CS2 exiting (true -> false).
	running.Store(false)

	waitForCondition(t, 2*time.Second, func() bool {
		eventsMu.Lock()
		defer eventsMu.Unlock()
		return len(events) == 1
	}, "auto-backup-completed event")

	snaps, err = svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 {
		t.Fatalf("expected 1 baseline snapshot, got %d", len(snaps))
	}
	if snaps[0].Note != backup.AutoExitSnapshotNote {
		t.Errorf("snapshot note = %q, want %q", snaps[0].Note, backup.AutoExitSnapshotNote)
	}
	if !snaps[0].LaunchOptionsCaptured || snaps[0].LaunchOptions != "-novid -freq 240" {
		t.Errorf("unexpected snapshot launch options: captured=%v val=%q", snaps[0].LaunchOptionsCaptured, snaps[0].LaunchOptions)
	}

	eventsMu.Lock()
	ev := events[0]
	eventsMu.Unlock()
	if ev.AccountID != accountID || ev.SnapshotID != snaps[0].ID {
		t.Errorf("unexpected event payload: %+v", ev)
	}

	// Verify Game CFG was never backed up.
	if _, err := os.Stat(filepath.Join(backupDir, "cs2_cfg")); !os.IsNotExist(err) {
		t.Errorf("expected watcher never to back up Game CFG")
	}

	svc.StopAutoExitWatcher()
}

func TestAutoExitWatcher_SettleRestartAbortsThenSucceedsOnNextExit(t *testing.T) {
	const accountID = "11223344"
	svc, _, _, _ := setupWatcherTestEnv(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-freq 240",
	)

	// Deterministic call sequence:
	// 1 (init): true (CS2 already running at startup)
	// 2 (poll): false (exit detected -> enter settleDelay)
	// 3 (post-settle re-check): true (CS2 restarted during settle -> MUST abort and keep wasRunning=true!)
	// 4 (poll): true
	// 5 (poll): false (second exit -> enter settleDelay)
	// 6+ (post-settle re-check): false (still exited -> creates snapshot!)
	seq := []bool{true, false, true, true, false, false}
	var callIdx atomic.Int32
	var exitTime, postSettleTime atomic.Int64
	var eventCount atomic.Int32

	const settle = 35 * time.Millisecond

	svc.ConfigureAutoExitWatcher(AutoExitWatcherOptions{
		IsCS2Running: func() (bool, error) {
			idx := int(callIdx.Add(1)) - 1
			if idx == 1 {
				exitTime.Store(time.Now().UnixNano())
			}
			if idx == 2 {
				postSettleTime.Store(time.Now().UnixNano())
			}
			if idx < len(seq) {
				return seq[idx], nil
			}
			return false, nil
		},
		ActiveAccountID: func() string { return accountID },
		PollInterval:    10 * time.Millisecond,
		SettleDelay:     settle,
		EventEmitter: func(_ context.Context, name string, _ ...interface{}) {
			if name == AutoBackupCompletedEvent {
				eventCount.Add(1)
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.StartAutoExitWatcher(ctx)

	waitForCondition(t, 2*time.Second, func() bool { return eventCount.Load() == 1 }, "second exit snapshot event")
	svc.StopAutoExitWatcher()

	// Verify settle delay was genuinely waited before post-settle re-check.
	elapsed := time.Duration(postSettleTime.Load() - exitTime.Load())
	if elapsed < settle-5*time.Millisecond {
		t.Errorf("post-settle re-check fired too early: elapsed=%v, settle=%v", elapsed, settle)
	}

	// Only ONE snapshot must exist (the first exit was aborted due to restart during settle).
	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 {
		t.Fatalf("expected exactly 1 snapshot (first aborted, second succeeded), got %d", len(snaps))
	}
}

func TestAutoExitWatcher_UserdataLaunchOptionsChangesAndUnchangedNoop(t *testing.T) {
	const accountID = "33445566"
	svc, steamDir, _, videoPath := setupWatcherTestEnv(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-novid",
	)
	mgr := steam.NewLaunchOptionsManager(steamDir)

	// Seed baseline manually.
	if _, err := svc.CreateSnapshot(accountID, "基线"); err != nil {
		t.Fatal(err)
	}

	var running atomic.Bool
	var pollCount atomic.Int32
	var eventCount atomic.Int32

	svc.ConfigureAutoExitWatcher(AutoExitWatcherOptions{
		IsCS2Running: func() (bool, error) {
			pollCount.Add(1)
			return running.Load(), nil
		},
		ActiveAccountID: func() string { return accountID },
		PollInterval:    8 * time.Millisecond,
		SettleDelay:     15 * time.Millisecond,
		EventEmitter: func(_ context.Context, name string, _ ...interface{}) {
			if name == AutoBackupCompletedEvent {
				eventCount.Add(1)
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.StartAutoExitWatcher(ctx)

	triggerExitCycle := func() {
		running.Store(true)
		before := pollCount.Load()
		waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= before+2 }, "running poll")
		running.Store(false)
		afterExit := pollCount.Load()
		waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= afterExit+3 }, "post-exit polls")
	}

	// 1. Unchanged exit -> NO new snapshot, NO event.
	triggerExitCycle()
	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 || eventCount.Load() != 0 {
		t.Fatalf("expected unchanged exit to be no-op: snaps=%d events=%d", len(snaps), eventCount.Load())
	}

	// 2. Userdata-only change -> creates snapshot #2 and emits event #1.
	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1280" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	triggerExitCycle()
	waitForCondition(t, time.Second, func() bool { return eventCount.Load() == 1 }, "userdata change event")
	snaps, _ = svc.GetSnapshots(accountID)
	if len(snaps) != 2 || snaps[0].Note != backup.AutoExitSnapshotNote {
		t.Fatalf("expected 2 snapshots after userdata change, got %d (%+v)", len(snaps), snaps)
	}

	// 3. Launch Options-only change -> creates snapshot #3 and emits event #2.
	if err := mgr.SetLaunchOptions(accountID, "-novid +exec autoexec.cfg"); err != nil {
		t.Fatal(err)
	}
	triggerExitCycle()
	waitForCondition(t, time.Second, func() bool { return eventCount.Load() == 2 }, "launch options change event")
	snaps, _ = svc.GetSnapshots(accountID)
	if len(snaps) != 3 || snaps[0].LaunchOptions != "-novid +exec autoexec.cfg" {
		t.Fatalf("expected 3 snapshots with updated launch options, got %d (%+v)", len(snaps), snaps)
	}

	svc.StopAutoExitWatcher()
}

func TestAutoExitWatcher_ToggleOffEmptyAccountAndTransientErrors(t *testing.T) {
	const accountID = "77889900"
	svc, _, _, _ := setupWatcherTestEnv(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-novid",
	)

	// 1. Disable AutoBackupOnCS2Exit -> exit transitions must produce 0 snapshots.
	cfg := svc.GetAppSettings()
	cfg.AutoBackupOnCS2Exit = false
	if err := svc.SaveAppSettings(cfg); err != nil {
		t.Fatal(err)
	}

	var running atomic.Bool
	var injectErr atomic.Bool
	var activeID atomic.Value
	activeID.Store(accountID)
	var pollCount atomic.Int32
	var eventCount atomic.Int32

	svc.ConfigureAutoExitWatcher(AutoExitWatcherOptions{
		IsCS2Running: func() (bool, error) {
			pollCount.Add(1)
			if injectErr.Load() {
				return false, errors.New("transient toolhelp error")
			}
			return running.Load(), nil
		},
		ActiveAccountID: func() string { return activeID.Load().(string) },
		PollInterval:    8 * time.Millisecond,
		SettleDelay:     15 * time.Millisecond,
		EventEmitter: func(_ context.Context, name string, _ ...interface{}) {
			if name == AutoBackupCompletedEvent {
				eventCount.Add(1)
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.StartAutoExitWatcher(ctx)

	running.Store(true)
	time.Sleep(30 * time.Millisecond)
	running.Store(false)
	time.Sleep(50 * time.Millisecond)

	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 0 || eventCount.Load() != 0 {
		t.Fatalf("expected toggle-off suppression (0 snapshots), got snaps=%d events=%d", len(snaps), eventCount.Load())
	}

	// 2. Re-enable toggle, but activeAccountID is empty -> skips gracefully.
	cfg.AutoBackupOnCS2Exit = true
	if err := svc.SaveAppSettings(cfg); err != nil {
		t.Fatal(err)
	}
	activeID.Store("")
	running.Store(true)
	before := pollCount.Load()
	waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= before+2 }, "enabled polls")
	running.Store(false)
	after := pollCount.Load()
	waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= after+3 }, "empty account exit polls")

	snaps, _ = svc.GetSnapshots(accountID)
	if len(snaps) != 0 || eventCount.Load() != 0 {
		t.Fatalf("expected skip when active account is empty, got snaps=%d events=%d", len(snaps), eventCount.Load())
	}

	// 3. Transient isCS2Running error while running must NOT drop wasRunning state.
	activeID.Store(accountID)
	running.Store(true)
	before = pollCount.Load()
	waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= before+2 }, "running polls")
	injectErr.Store(true)
	before = pollCount.Load()
	waitForCondition(t, time.Second, func() bool { return pollCount.Load() >= before+2 }, "error polls")
	injectErr.Store(false)
	running.Store(false)

	waitForCondition(t, time.Second, func() bool { return eventCount.Load() == 1 }, "recovery exit snapshot")
	snaps, _ = svc.GetSnapshots(accountID)
	if len(snaps) != 1 {
		t.Fatalf("expected 1 snapshot after transient error + real exit, got %d", len(snaps))
	}

	svc.StopAutoExitWatcher()
}

func TestAutoExitWatcher_RetentionAndPinnedSnapshotExemption(t *testing.T) {
	const accountID = "66554433"
	svc, _, _, videoPath := setupWatcherTestEnv(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-freq 240",
	)
	if err := svc.SetBackupRetention(1); err != nil {
		t.Fatal(err)
	}

	pinnedSnap, err := svc.CreateSnapshot(accountID, "置顶版本")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleSnapshotPin(accountID, pinnedSnap.ID); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1600" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	oldUnpinned, err := svc.CreateSnapshot(accountID, "普通版本")
	if err != nil {
		t.Fatal(err)
	}

	// Modify file so auto-exit creates a new unpinned snapshot, pruning oldUnpinned while preserving pinnedSnap.
	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1280" }`), 0o644); err != nil {
		t.Fatal(err)
	}

	seq := []bool{true, false, false}
	var idx atomic.Int32
	var done atomic.Bool

	svc.ConfigureAutoExitWatcher(AutoExitWatcherOptions{
		IsCS2Running: func() (bool, error) {
			i := int(idx.Add(1)) - 1
			if i < len(seq) {
				return seq[i], nil
			}
			return false, nil
		},
		ActiveAccountID: func() string { return accountID },
		PollInterval:    8 * time.Millisecond,
		SettleDelay:     15 * time.Millisecond,
		EventEmitter: func(_ context.Context, name string, _ ...interface{}) {
			if name == AutoBackupCompletedEvent {
				done.Store(true)
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.StartAutoExitWatcher(ctx)
	waitForCondition(t, 2*time.Second, func() bool { return done.Load() }, "pruning auto-exit snapshot")
	svc.StopAutoExitWatcher()

	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 2 {
		t.Fatalf("expected 2 snapshots (1 pinned + 1 latest auto), got %d: %+v", len(snaps), snaps)
	}
	if snaps[0].Note != backup.AutoExitSnapshotNote {
		t.Errorf("newest snapshot note = %q, want %q", snaps[0].Note, backup.AutoExitSnapshotNote)
	}
	if snaps[1].ID != pinnedSnap.ID || !snaps[1].Pinned {
		t.Errorf("expected pinned snapshot %q to remain, got %+v", pinnedSnap.ID, snaps[1])
	}
	for _, s := range snaps {
		if s.ID == oldUnpinned.ID {
			t.Errorf("expected old unpinned snapshot %q to be pruned", oldUnpinned.ID)
		}
	}

	// Ensure default settings keep AutoBackupOnCS2Exit true.
	if !settings.DefaultSettings().AutoBackupOnCS2Exit {
		t.Errorf("expected DefaultSettings().AutoBackupOnCS2Exit to be true")
	}
}

func TestAutoExitWatcher_StopCancelsImmediatelyDuringSettle(t *testing.T) {
	const accountID = "12121212"
	svc, _, _, _ := setupWatcherTestEnv(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"",
	)

	var callCount atomic.Int32
	enteredSettle := make(chan struct{})
	var closeOnce sync.Once

	svc.ConfigureAutoExitWatcher(AutoExitWatcherOptions{
		IsCS2Running: func() (bool, error) {
			n := callCount.Add(1)
			if n == 1 {
				return true, nil
			}
			closeOnce.Do(func() { close(enteredSettle) })
			return false, nil
		},
		ActiveAccountID: func() string { return accountID },
		PollInterval:    8 * time.Millisecond,
		SettleDelay:     10 * time.Second, // long settle window to verify prompt cancellation
	})

	svc.StartAutoExitWatcher(context.Background())

	select {
	case <-enteredSettle:
	case <-time.After(time.Second):
		t.Fatalf("watcher did not observe CS2 exit transition in time")
	}
	// Give the goroutine a brief moment to enter the settle timer select.
	time.Sleep(15 * time.Millisecond)

	start := time.Now()
	svc.StopAutoExitWatcher()
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("StopAutoExitWatcher took too long during settle: %v", elapsed)
	}

	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 0 {
		t.Fatalf("expected 0 snapshots when cancelled during settle, got %d", len(snaps))
	}
}
