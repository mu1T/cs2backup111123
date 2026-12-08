package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"cs2backup/internal/testutil"
)

func TestService_LockAccount_SerializesSameAccountAndAllowsDifferentAccounts(t *testing.T) {
	svc, err := NewService(testutil.TempDir(t), nil)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	// Hold lock for account A
	unlockA := svc.lockAccount("acc_A")

	// Account B must not be blocked while account A is locked
	bDone := make(chan struct{})
	go func() {
		unlockB := svc.lockAccount("acc_B")
		unlockB()
		close(bDone)
	}()

	select {
	case <-bDone:
	case <-time.After(500 * time.Millisecond):
		unlockA()
		t.Fatal("different account B was blocked by account A lock")
	}

	// Same account A must block until unlockA is called
	a2Acquired := make(chan struct{})
	go func() {
		unlockA2 := svc.lockAccount("acc_A")
		close(a2Acquired)
		unlockA2()
	}()

	select {
	case <-a2Acquired:
		unlockA()
		t.Fatal("same account A acquired lock concurrently while already held")
	case <-time.After(80 * time.Millisecond):
		// Expected: still blocked
	}

	unlockA()

	select {
	case <-a2Acquired:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("same account A did not acquire lock after release")
	}
}

func TestService_ConcurrentSameAccountOperations_NoManifestCorruption(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)

	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}
	if err := svc.SetRetentionLimit(0); err != nil {
		t.Fatalf("SetRetentionLimit failed: %v", err)
	}

	const accountID = "10001"
	cfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "cs2_video.txt"), []byte("video_v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				if _, err := svc.CreateSnapshot(accountID, fmt.Sprintf("note-%d", idx)); err != nil {
					errCh <- fmt.Errorf("CreateSnapshot %d: %w", idx, err)
				}
			} else {
				if _, err := svc.BackupUserWithReport(accountID); err != nil {
					errCh <- fmt.Errorf("BackupUserWithReport %d: %w", idx, err)
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("concurrent op failed: %v", err)
	}

	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatalf("GetSnapshots failed after concurrent writes: %v", err)
	}
	if len(snaps) != workers {
		t.Errorf("expected %d snapshots in manifest, got %d", workers, len(snaps))
	}

	// Verify unique IDs and on-disk presence
	seen := make(map[string]bool, len(snaps))
	for _, snap := range snaps {
		if seen[snap.ID] {
			t.Errorf("duplicate snapshot ID in manifest: %s", snap.ID)
		}
		seen[snap.ID] = true
		snapDir := filepath.Join(backupDir, "snapshots", accountID, snap.ID)
		if fi, err := os.Stat(snapDir); err != nil || !fi.IsDir() {
			t.Errorf("snapshot dir missing for %s: %v", snap.ID, err)
		}
	}
}
