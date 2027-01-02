package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/steam"
)

const (
	sceneAutoexecFilename = "autoexec.cfg"
	sceneVideoFilename    = "cs2_video.txt"
	scene730DirName       = "730"
	maxSceneNameRunes     = 64
)

func (s *Service) sceneRootDir() (string, error) {
	bp, err := s.backupPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(bp, sceneProfilesDirName), nil
}

func resolveSceneProfileDir(sceneRoot, profileID string) (string, string, error) {
	trimmed := strings.TrimSpace(profileID)
	if trimmed == "" || !isValidSingleSegment(trimmed) {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidProfileID, profileID)
	}
	absTarget, rel, err := atomicfile.ResolveSingleChild(sceneRoot, trimmed)
	if err != nil || rel != trimmed {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidProfileID, profileID)
	}
	return absTarget, rel, nil
}

func buildSceneIncludedComponents(p *SceneProfile) []string {
	comps := make([]string, 0, 4)
	if p.HasAutoexec {
		comps = append(comps, "autoexec")
	}
	if p.HasVideo {
		comps = append(comps, "video")
	}
	if p.HasLaunchOptions {
		comps = append(comps, "launch_options")
	}
	if p.HasUserdata730 {
		comps = append(comps, "userdata_730")
	}
	return comps
}

func normalizeSceneProfile(p *SceneProfile, dirID string) {
	if p.ID == "" {
		p.ID = dirID
	}
	if p.Userdata730Files == nil {
		p.Userdata730Files = []string{}
	}
	p.IncludedComponents = buildSceneIncludedComponents(p)
}

func listRelativeFiles(root string) ([]string, error) {
	files := make([]string, 0)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || rel == "." {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// ListSceneProfiles enumerates all valid scene profiles stored under <backupPath>/scene_profiles/,
// sorted newest-updated first.
func (s *Service) ListSceneProfiles() ([]SceneProfile, error) {
	bp, err := s.backupPath()
	if err != nil {
		return nil, err
	}
	unlock := lockBackupPath(bp)
	defer unlock()

	sceneRoot := filepath.Join(bp, sceneProfilesDirName)

	entries, err := os.ReadDir(sceneRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []SceneProfile{}, nil
		}
		return nil, fmt.Errorf("读取场景方案目录失败: %w", err)
	}

	result := make([]SceneProfile, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if !isValidSingleSegment(name) {
			continue
		}
		profileDir := filepath.Join(sceneRoot, name)
		metaPath := filepath.Join(profileDir, sceneProfileMetaFile)
		if _, err := atomicfile.LstatNoSymlink(metaPath); err != nil {
			continue
		}
		data, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		var profile SceneProfile
		if err := json.Unmarshal(data, &profile); err != nil {
			continue
		}
		profile.ID = name
		normalizeSceneProfile(&profile, name)
		result = append(result, profile)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].UpdatedAt != result[j].UpdatedAt {
			return result[i].UpdatedAt > result[j].UpdatedAt
		}
		return result[i].ID > result[j].ID
	})

	return result, nil
}

// SaveSceneProfile captures the requested live configuration artifacts (autoexec.cfg,
// cs2_video.txt, optional launch_options, and optional 730/ config tree) into
// <backupPath>/scene_profiles/<profileID>/ with profile.json written via atomicfile.Write.
func (s *Service) SaveSceneProfile(req SaveSceneRequest) (*SceneProfile, error) {
	bp, err := s.backupPath()
	if err != nil {
		return nil, err
	}
	unlock := lockBackupPath(bp)
	defer unlock()

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("场景方案名称不能为空")
	}
	if utf8.RuneCountInString(name) > maxSceneNameRunes {
		return nil, fmt.Errorf("场景方案名称不能超过 %d 个字符", maxSceneNameRunes)
	}

	if !req.IncludeAutoexec && !req.IncludeVideo && !req.IncludeLaunchOptions && !req.IncludeUserdata730 {
		return nil, errors.New("请至少选择一项要保存到场景方案的配置内容")
	}

	needsAccount := req.IncludeVideo || req.IncludeLaunchOptions || req.IncludeUserdata730
	var accountID string
	if strings.TrimSpace(req.AccountID) != "" {
		accountID, err = validateAccountID(req.AccountID)
		if err != nil {
			return nil, err
		}
	} else if needsAccount {
		return nil, errors.New("保存画面、启动项或 730 账号配置时必须指定目标账号")
	}

	// Read and validate all source artifacts BEFORE mutating anything on disk.
	var (
		autoexecBytes []byte
		videoBytes    []byte
		videoReadOnly bool
		launchOpts    string
		src730Dir     string
	)

	if req.IncludeAutoexec {
		cfgDir, cfgErr := s.cfgDir()
		if cfgErr != nil {
			return nil, fmt.Errorf("无法定位游戏 CFG 目录以捕获 autoexec.cfg: %w", cfgErr)
		}
		autoexecPath := filepath.Join(cfgDir, sceneAutoexecFilename)
		fi, statErr := atomicfile.LstatNoSymlink(autoexecPath)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				return nil, fmt.Errorf("未找到 %s，无法捕获到场景方案", autoexecPath)
			}
			return nil, fmt.Errorf("检查 autoexec.cfg 失败: %w", statErr)
		}
		if fi.IsDir() {
			return nil, fmt.Errorf("autoexec.cfg 不是常规文件")
		}
		autoexecBytes, err = os.ReadFile(autoexecPath)
		if err != nil {
			return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
		}
	}

	var sp string
	if needsAccount {
		sp, err = s.steamPath()
		if err != nil {
			return nil, err
		}
	}

	if req.IncludeVideo {
		videoPath := filepath.Join(sp, "userdata", accountID, "730", "local", "cfg", sceneVideoFilename)
		fi, statErr := atomicfile.LstatNoSymlink(videoPath)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				return nil, fmt.Errorf("账号 [%s] 尚未生成 cs2_video.txt，无法捕获画面配置", accountID)
			}
			return nil, fmt.Errorf("检查 cs2_video.txt 失败: %w", statErr)
		}
		if fi.IsDir() {
			return nil, errors.New("cs2_video.txt 不是常规文件")
		}
		videoReadOnly, _ = atomicfile.IsReadOnly(videoPath)
		videoBytes, err = os.ReadFile(videoPath)
		if err != nil {
			return nil, fmt.Errorf("读取 cs2_video.txt 失败: %w", err)
		}
	}

	if req.IncludeLaunchOptions {
		mgr := steam.NewLaunchOptionsManager(sp)
		rawLO, loErr := mgr.GetLaunchOptions(accountID)
		if loErr != nil {
			return nil, fmt.Errorf("读取账号 [%s] 启动项失败: %w", accountID, loErr)
		}
		launchOpts = steam.SanitizeLaunchOptions(rawLO)
	}

	if req.IncludeUserdata730 {
		src730Dir = filepath.Join(sp, "userdata", accountID, "730")
		fi, statErr := atomicfile.LstatNoSymlink(src730Dir)
		if statErr != nil || !fi.IsDir() {
			return nil, fmt.Errorf("账号 [%s] 的 730 配置目录不存在", accountID)
		}
	}

	sceneRoot := filepath.Join(bp, sceneProfilesDirName)
	if err := os.MkdirAll(sceneRoot, 0o755); err != nil {
		return nil, fmt.Errorf("创建场景方案根目录失败: %w", err)
	}

	nowStr := s.now().Format(time.RFC3339)
	var (
		profileID   string
		profileDir  string
		createdAt   = nowStr
		isNewDir    bool
	)

	if strings.TrimSpace(req.ID) != "" {
		absDir, relID, idErr := resolveSceneProfileDir(sceneRoot, req.ID)
		if idErr != nil {
			return nil, idErr
		}
		if existingFI, lstatErr := atomicfile.LstatNoSymlink(absDir); lstatErr == nil {
			if !existingFI.IsDir() {
				return nil, fmt.Errorf("%w: 目标路径不是目录", ErrInvalidProfileID)
			}
			if oldData, readErr := os.ReadFile(filepath.Join(absDir, sceneProfileMetaFile)); readErr == nil {
				var oldMeta SceneProfile
				if json.Unmarshal(oldData, &oldMeta) == nil && oldMeta.CreatedAt != "" {
					createdAt = oldMeta.CreatedAt
				}
			}
		} else if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
			return nil, fmt.Errorf("拒绝写入符号链接场景目录: %s", relID)
		} else if os.IsNotExist(lstatErr) {
			if err := os.MkdirAll(absDir, 0o755); err != nil {
				return nil, fmt.Errorf("创建场景目录失败: %w", err)
			}
			isNewDir = true
		} else {
			return nil, lstatErr
		}
		profileID = relID
		profileDir = absDir
	} else {
		baseID := "scene_" + s.now().Format("20060102_150405")
		candidate := baseID
		for i := 2; ; i++ {
			candDir := filepath.Join(sceneRoot, candidate)
			mkErr := os.Mkdir(candDir, 0o755)
			if mkErr == nil {
				profileID = candidate
				profileDir = candDir
				isNewDir = true
				break
			}
			if !os.IsExist(mkErr) {
				return nil, fmt.Errorf("创建场景目录失败: %w", mkErr)
			}
			candidate = fmt.Sprintf("%s_%d", baseID, i)
		}
	}

	cleanupOnErr := isNewDir
	defer func() {
		if cleanupOnErr && profileDir != "" {
			atomicfile.ClearReadOnlyTree(profileDir)
			_ = os.RemoveAll(profileDir)
		}
	}()

	// Write or prune autoexec.cfg artifact.
	dstAutoexec := filepath.Join(profileDir, sceneAutoexecFilename)
	if req.IncludeAutoexec {
		if _, err := atomicfile.Write(dstAutoexec, autoexecBytes, atomicfile.Options{}); err != nil {
			return nil, fmt.Errorf("保存场景 autoexec.cfg 失败: %w", err)
		}
	} else {
		_ = removeChildArtifact(profileDir, sceneAutoexecFilename)
	}

	// Write or prune cs2_video.txt artifact (always stored writable in archive).
	dstVideo := filepath.Join(profileDir, sceneVideoFilename)
	if req.IncludeVideo {
		if _, err := atomicfile.Write(dstVideo, videoBytes, atomicfile.Options{}); err != nil {
			return nil, fmt.Errorf("保存场景 cs2_video.txt 失败: %w", err)
		}
	} else {
		_ = removeChildArtifact(profileDir, sceneVideoFilename)
	}

	// Copy or prune 730/ snapshot tree (excluding Steam Cloud metadata & symlinks).
	dst730 := filepath.Join(profileDir, scene730DirName)
	userdataFiles := []string{}
	if req.IncludeUserdata730 {
		if err := removeChildArtifact(profileDir, scene730DirName); err != nil {
			return nil, fmt.Errorf("清理旧场景 730 目录失败: %w", err)
		}
		if err := backup.CopyDirExcludingCloud(src730Dir, dst730); err != nil {
			return nil, fmt.Errorf("保存场景 730 目录失败: %w", err)
		}
		userdataFiles, err = listRelativeFiles(dst730)
		if err != nil {
			return nil, fmt.Errorf("枚举场景 730 文件列表失败: %w", err)
		}
	} else {
		_ = removeChildArtifact(profileDir, scene730DirName)
	}

	profile := SceneProfile{
		ID:               profileID,
		Name:             name,
		Description:      strings.TrimSpace(req.Description),
		Icon:             strings.TrimSpace(req.Icon),
		SourceAccountID:  accountID,
		CreatedAt:        createdAt,
		UpdatedAt:        nowStr,
		HasAutoexec:      req.IncludeAutoexec,
		HasVideo:         req.IncludeVideo,
		VideoReadOnly:    videoReadOnly,
		HasLaunchOptions: req.IncludeLaunchOptions,
		LaunchOptions:    launchOpts,
		HasUserdata730:   req.IncludeUserdata730,
		Userdata730Files: userdataFiles,
	}
	if req.IncludeAutoexec {
		profile.AutoexecBytes = int64(len(autoexecBytes))
	}
	if req.IncludeVideo {
		profile.VideoBytes = int64(len(videoBytes))
	}
	normalizeSceneProfile(&profile, profileID)

	metaBytes, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化场景元数据失败: %w", err)
	}
	if _, err := atomicfile.Write(filepath.Join(profileDir, sceneProfileMetaFile), metaBytes, atomicfile.Options{}); err != nil {
		return nil, fmt.Errorf("写入场景 profile.json 失败: %w", err)
	}

	cleanupOnErr = false
	return &profile, nil
}

func removeChildArtifact(parentDir, childName string) error {
	absTarget, rel, err := atomicfile.ResolveSingleChild(parentDir, childName)
	if err != nil || rel != childName {
		return fmt.Errorf("invalid child artifact path: %s", childName)
	}
	fi, err := atomicfile.LstatNoSymlink(absTarget)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.IsDir() {
		atomicfile.ClearReadOnlyTree(absTarget)
		return os.RemoveAll(absTarget)
	}
	_ = atomicfile.SetReadOnly(absTarget, false)
	return os.Remove(absTarget)
}

// ApplySceneProfile creates a pre-switch rollback snapshot before mutating any file,
// then applies the selected components of a scene profile cleanly.
func (s *Service) ApplySceneProfile(req ApplySceneRequest) (*ApplySceneResult, error) {
	bp, err := s.backupPath()
	if err != nil {
		return nil, err
	}
	unlock := lockBackupPath(bp)
	defer unlock()

	sceneRoot := filepath.Join(bp, sceneProfilesDirName)
	profileDir, profileID, err := resolveSceneProfileDir(sceneRoot, req.ProfileID)
	if err != nil {
		return nil, err
	}

	fi, err := atomicfile.LstatNoSymlink(profileDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", ErrSceneProfileNotFound, profileID)
		}
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			return nil, fmt.Errorf("拒绝应用符号链接场景目录: %s", profileID)
		}
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%w: %s", ErrSceneProfileNotFound, profileID)
	}

	metaPath := filepath.Join(profileDir, sceneProfileMetaFile)
	if _, err := atomicfile.LstatNoSymlink(metaPath); err != nil {
		return nil, fmt.Errorf("%w: 缺少 profile.json", ErrSceneProfileNotFound)
	}
	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, fmt.Errorf("读取场景元数据失败: %w", err)
	}
	var profile SceneProfile
	if err := json.Unmarshal(metaBytes, &profile); err != nil {
		return nil, fmt.Errorf("解析场景元数据失败: %w", err)
	}
	profile.ID = profileID
	normalizeSceneProfile(&profile, profileID)

	// Determine effective components to apply.
	explicitAny := req.ApplyAutoexec || req.ApplyVideo || req.ApplyLaunchOptions || req.ApplyUserdata730
	applyAutoexec := profile.HasAutoexec && (!explicitAny || req.ApplyAutoexec)
	applyVideo := profile.HasVideo && (!explicitAny || req.ApplyVideo)
	applyUserdata730 := profile.HasUserdata730 && (!explicitAny || req.ApplyUserdata730)
	// Launch options are opt-in by default unless explicitly requested to prevent accidental
	// localconfig.vdf mutations while Steam is running.
	applyLaunchOptions := profile.HasLaunchOptions && req.ApplyLaunchOptions

	if !applyAutoexec && !applyVideo && !applyUserdata730 && !applyLaunchOptions {
		return nil, errors.New("当前选择下没有可应用的场景配置项")
	}

	needsAccount := applyVideo || applyUserdata730 || applyLaunchOptions
	targetAccountID := strings.TrimSpace(req.AccountID)
	if targetAccountID == "" {
		targetAccountID = strings.TrimSpace(profile.SourceAccountID)
	}
	if targetAccountID != "" {
		targetAccountID, err = validateAccountID(targetAccountID)
		if err != nil {
			return nil, err
		}
	} else if needsAccount {
		return nil, errors.New("应用画面、启动项或 730 配置时必须指定目标账号")
	}

	// Pre-flight checks BEFORE mutating anything on disk.
	var (
		sp             string
		cfgDir         string
		autoexecBytes  []byte
		videoBytes     []byte
		scene730Dir    string
		target730Dir   string
		targetVideo    string
		origVideoRO    bool
	)

	if applyLaunchOptions {
		if err := s.requireSteamClosed("应用场景启动项"); err != nil {
			return nil, err
		}
	}

	if applyAutoexec {
		cfgDir, err = s.cfgDir()
		if err != nil {
			return nil, fmt.Errorf("无法定位游戏 CFG 目录: %w", err)
		}
		srcAutoexec := filepath.Join(profileDir, sceneAutoexecFilename)
		if _, err := atomicfile.LstatNoSymlink(srcAutoexec); err != nil {
			return nil, fmt.Errorf("场景中的 autoexec.cfg 缺失或无效: %w", err)
		}
		autoexecBytes, err = os.ReadFile(srcAutoexec)
		if err != nil {
			return nil, fmt.Errorf("读取场景 autoexec.cfg 失败: %w", err)
		}
	}

	if needsAccount {
		sp, err = s.steamPath()
		if err != nil {
			return nil, err
		}
		target730Dir = filepath.Join(sp, "userdata", targetAccountID, "730")
		targetVideo = filepath.Join(target730Dir, "local", "cfg", sceneVideoFilename)
		if _, statErr := os.Stat(targetVideo); statErr == nil {
			origVideoRO, _ = atomicfile.IsReadOnly(targetVideo)
		}
	}

	if applyVideo {
		srcVideo := filepath.Join(profileDir, sceneVideoFilename)
		if _, err := atomicfile.LstatNoSymlink(srcVideo); err != nil {
			return nil, fmt.Errorf("场景中的 cs2_video.txt 缺失或无效: %w", err)
		}
		videoBytes, err = os.ReadFile(srcVideo)
		if err != nil {
			return nil, fmt.Errorf("读取场景 cs2_video.txt 失败: %w", err)
		}
	}

	if applyUserdata730 {
		scene730Dir = filepath.Join(profileDir, scene730DirName)
		fi730, statErr := atomicfile.LstatNoSymlink(scene730Dir)
		if statErr != nil || !fi730.IsDir() {
			return nil, errors.New("场景中的 730 配置目录缺失或无效")
		}
	}

	res := &ApplySceneResult{
		ProfileID:         profile.ID,
		ProfileName:       profile.Name,
		AccountID:         targetAccountID,
		Userdata730Files:  []string{},
		AppliedComponents: []string{},
	}

	// Mandatory pre-switch rollback snapshot BEFORE any live config mutation.
	if targetAccountID != "" {
		if sp == "" {
			sp, _ = s.steamPath()
		}
		if sp != "" {
			live730 := filepath.Join(sp, "userdata", targetAccountID, "730")
			fiLive, statErr := atomicfile.LstatNoSymlink(live730)
			if statErr != nil && !os.IsNotExist(statErr) {
				return nil, fmt.Errorf("校验目标 730 目录失败: %w", statErr)
			}
			if statErr == nil && fiLive.IsDir() {
				snapNote := fmt.Sprintf("场景切换前自动留底 (%s)", profile.Name)
				snap, snapErr := s.backupSvc.CreateSnapshot(targetAccountID, snapNote)
				if snapErr != nil {
					return nil, fmt.Errorf("场景切换前自动创建回滚快照失败，已中止: %w", snapErr)
				}
				if snap != nil {
					res.RollbackSnapshotID = snap.ID
				}
			}
		}
	}

	// 1. Apply 730/ snapshot tree via standard backup snapshot copy path (preserving Steam Cloud files).
	if applyUserdata730 {
		if fi, lstatErr := atomicfile.LstatNoSymlink(target730Dir); lstatErr != nil {
			if !os.IsNotExist(lstatErr) {
				return nil, fmt.Errorf("校验目标 730 目录失败: %w", lstatErr)
			}
			if err := os.MkdirAll(target730Dir, 0o755); err != nil {
				return nil, fmt.Errorf("创建目标 730 目录失败: %w", err)
			}
		} else if !fi.IsDir() {
			return nil, fmt.Errorf("目标 730 路径不是目录: %s", target730Dir)
		}
		if _, lstatErr := atomicfile.LstatNoSymlink(target730Dir); lstatErr != nil {
			return nil, fmt.Errorf("校验目标 730 目录失败: %w", lstatErr)
		}
		if err := clearDirPreservingCloud(target730Dir); err != nil {
			return nil, fmt.Errorf("清理目标 730 目录失败: %w", err)
		}
		if err := backup.CopyDirExcludingCloud(scene730Dir, target730Dir); err != nil {
			return nil, fmt.Errorf("恢复场景 730 目录失败: %w", err)
		}
		copiedFiles, listErr := listRelativeFiles(scene730Dir)
		if listErr == nil {
			res.Userdata730Files = copiedFiles
		}
		res.Userdata730Applied = true
		res.AppliedComponents = append(res.AppliedComponents, "userdata_730")

		// Preserve original cs2_video.txt read-only lock when video is not separately overwritten below.
		if !applyVideo && origVideoRO {
			if _, statErr := os.Stat(targetVideo); statErr == nil {
				if roErr := atomicfile.SetReadOnly(targetVideo, true); roErr == nil {
					res.VideoReadOnlyKept = true
				}
			}
		}
	}

	// 2. Apply cs2_video.txt (clearing read-only cleanly and preserving original read-only lock).
	if applyVideo {
		if _, statErr := os.Stat(targetVideo); statErr == nil {
			_ = atomicfile.SetReadOnly(targetVideo, false)
		}
		if _, err := atomicfile.WriteInPlace(targetVideo, videoBytes, atomicfile.Options{Mode: 0o666}); err != nil {
			return nil, fmt.Errorf("写入 cs2_video.txt 失败: %w", err)
		}
		if origVideoRO {
			if err := atomicfile.SetReadOnly(targetVideo, true); err != nil {
				return nil, fmt.Errorf("恢复 cs2_video.txt 只读属性失败: %w", err)
			}
			res.VideoReadOnlyKept = true
		}
		res.VideoApplied = true
		res.AppliedComponents = append(res.AppliedComponents, "video")
	}

	// 3. Apply autoexec.cfg with automatic .bak rollback backup.
	if applyAutoexec {
		dstAutoexec := filepath.Join(cfgDir, sceneAutoexecFilename)
		writeRes, err := atomicfile.Write(dstAutoexec, autoexecBytes, atomicfile.Options{Backup: true})
		if err != nil {
			return nil, fmt.Errorf("写入 autoexec.cfg 失败: %w", err)
		}
		res.AutoexecBackupPath = writeRes.BackupPath
		res.AutoexecApplied = true
		res.AppliedComponents = append(res.AppliedComponents, "autoexec")
	}

	// 4. Apply Launch Options (Steam-closed verified upfront).
	if applyLaunchOptions {
		mgr := steam.NewLaunchOptionsManager(sp)
		if err := mgr.SetLaunchOptions(targetAccountID, profile.LaunchOptions); err != nil {
			return nil, fmt.Errorf("应用场景启动项失败: %w", err)
		}
		res.LaunchOptionsApplied = true
		res.LaunchOptionsValue = profile.LaunchOptions
		res.AppliedComponents = append(res.AppliedComponents, "launch_options")
	}

	return res, nil
}

// DeleteSceneProfile removes a scene profile directory under <backupPath>/scene_profiles/<profileID>
// after verifying single-child confinement, rejecting symlinks via LstatNoSymlink, and clearing
// any read-only attributes.
func (s *Service) DeleteSceneProfile(profileID string) error {
	bp, err := s.backupPath()
	if err != nil {
		return err
	}
	unlock := lockBackupPath(bp)
	defer unlock()

	sceneRoot := filepath.Join(bp, sceneProfilesDirName)
	absTarget, rel, err := resolveSceneProfileDir(sceneRoot, profileID)
	if err != nil {
		return err
	}

	fi, err := atomicfile.LstatNoSymlink(absTarget)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrSceneProfileNotFound, rel)
		}
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			return fmt.Errorf("拒绝删除符号链接场景方案: %s", rel)
		}
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("场景方案路径不是目录: %s", rel)
	}

	atomicfile.ClearReadOnlyTree(absTarget)
	if err := retryTransientRemoveAll(absTarget, func(p string) error {
		return os.RemoveAll(p)
	}); err != nil {
		return fmt.Errorf("删除场景方案 [%s] 失败: %w", rel, err)
	}
	return nil
}
