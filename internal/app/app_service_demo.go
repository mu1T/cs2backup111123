package app

import (
	"errors"
	"fmt"
	"os"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/logger"
)

// ScanDemoFiles inspects CS2 .dem recordings in game/csgo/replays and game/csgo.
func (s *AppService) ScanDemoFiles() (*backup.DemoScanReport, error) {
	s.mu.RLock()
	bkSvc := s.backupService
	s.mu.RUnlock()
	if bkSvc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}
	report, err := bkSvc.ScanDemoFiles()
	if err != nil {
		s.LogWarning(fmt.Sprintf("扫描 CS2 Demo 录像失败: %v", err))
		return nil, err
	}
	return report, nil
}

// DeleteDemoFiles safely deletes the selected .dem files (and matching .dem.info sidecars)
// after re-validating every relative path against the allowed CS2 demo roots.
func (s *AppService) DeleteDemoFiles(relPaths []string) (*backup.DemoDeleteResult, error) {
	s.mu.RLock()
	bkSvc := s.backupService
	s.mu.RUnlock()
	if bkSvc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	res, err := bkSvc.DeleteDemoFiles(relPaths)
	if err != nil {
		s.LogError(fmt.Sprintf("清理 CS2 Demo 录像失败: %v", err))
		return nil, err
	}

	changes := make([]logger.LogChange, 0, len(res.DeletedRelPaths)+len(res.FailedRelPaths))
	for _, rel := range res.DeletedRelPaths {
		changes = append(changes, logger.LogChange{
			Kind:     "file",
			Action:   "remove",
			Key:      rel,
			OldValue: rel,
		})
	}
	for _, failed := range res.FailedRelPaths {
		changes = append(changes, logger.LogChange{
			Kind:   "file",
			Action: "error",
			Key:    "demo",
			Note:   failed,
		})
	}

	summary := fmt.Sprintf(
		"Demo 录像清理完成：删除 %d 个录像（附带 .info %d 个），释放 %.2f MB，跳过 %d 个，失败 %d 个",
		res.DeletedCount,
		res.SidecarsDeleted,
		float64(res.FreedBytes)/(1024*1024),
		len(res.SkippedRelPaths),
		len(res.FailedRelPaths),
	)
	if len(res.FailedRelPaths) > 0 {
		s.EmitStructuredLog(logger.LevelWarning, "demo_cleanup", "replays", summary, changes)
	} else {
		s.LogSuccessDetail("demo_cleanup", "replays", summary, changes)
	}
	return res, nil
}

// OpenDemoFolder opens the CS2 replays directory in the OS file manager, falling back
// to game/csgo if replays/ has not been created by CS2 yet.
func (s *AppService) OpenDemoFolder() error {
	s.mu.RLock()
	bkSvc := s.backupService
	s.mu.RUnlock()
	if bkSvc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	replaysDir, csgoDir, err := bkSvc.GetDemoDirs()
	if err != nil {
		s.LogWarning(fmt.Sprintf("无法定位 CS2 Demo 目录: %v", err))
		return err
	}

	if fi, lstatErr := atomicfile.LstatNoSymlink(replaysDir); lstatErr == nil && fi.IsDir() {
		return s.OpenPathInExplorer(replaysDir)
	} else if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
		msg := fmt.Sprintf("拒绝打开符号链接 Demo 目录: %s", replaysDir)
		s.LogWarning(msg)
		return errors.New(msg)
	} else if !os.IsNotExist(lstatErr) {
		return lstatErr
	}

	// replays/ does not exist yet; fall back to game/csgo so the user can still inspect manual .dem files.
	if fi, lstatErr := atomicfile.LstatNoSymlink(csgoDir); lstatErr == nil && fi.IsDir() {
		return s.OpenPathInExplorer(csgoDir)
	} else if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
		msg := fmt.Sprintf("拒绝打开符号链接 CS2 目录: %s", csgoDir)
		s.LogWarning(msg)
		return errors.New(msg)
	}

	return fmt.Errorf("Demo 目录不存在: %s", replaysDir)
}
