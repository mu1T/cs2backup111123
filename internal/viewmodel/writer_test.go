package viewmodel

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestRenderManagedBlock_NormalizesAndPlacesPresetPosZeroFirst(t *testing.T) {
	vm := Viewmodel{
		FOV:        99,   // 应钳位为 68
		OffsetX:    -5.0, // 应钳位为 -2
		OffsetY:    1.256,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosClassic, // 即使传入 3，受管区块也必须强制输出 viewmodel_presetpos 0
		LeftHanded: true,
	}

	got := RenderManagedBlock(vm)
	want := strings.Join([]string{
		"// ===== 持枪视角设置（由 CS2 配置备份工具生成）=====",
		"viewmodel_presetpos 0",
		"viewmodel_fov 68",
		"viewmodel_offset_x -2",
		"viewmodel_offset_y 1.26",
		"viewmodel_offset_z -1.5",
		"cl_prefer_lefthanded 1",
		"// ===== 持枪视角设置结束 =====",
	}, "\n")

	if got != want {
		t.Fatalf("RenderManagedBlock() mismatch:\ngot:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestRenderStandaloneCFG_OrderAndTrailingNewline(t *testing.T) {
	vm := Viewmodel{
		FOV:        60,
		OffsetX:    1,
		OffsetY:    1,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosDesktop,
		LeftHanded: false,
	}

	got := RenderStandaloneCFG(vm)
	if !strings.HasSuffix(got, "\n") {
		t.Fatalf("RenderStandaloneCFG() should end with newline, got %q", got)
	}

	idxPreset := strings.Index(got, "viewmodel_presetpos 0")
	idxFOV := strings.Index(got, "viewmodel_fov 60")
	idxX := strings.Index(got, "viewmodel_offset_x 1")
	idxY := strings.Index(got, "viewmodel_offset_y 1")
	idxZ := strings.Index(got, "viewmodel_offset_z -1.5")
	idxLeft := strings.Index(got, "cl_prefer_lefthanded 0")

	if idxPreset < 0 || idxFOV < 0 || idxX < 0 || idxY < 0 || idxZ < 0 || idxLeft < 0 {
		t.Fatalf("RenderStandaloneCFG() missing expected commands:\n%s", got)
	}
	if !(idxPreset < idxFOV && idxFOV < idxX && idxX < idxY && idxY < idxZ && idxZ < idxLeft) {
		t.Fatalf("RenderStandaloneCFG() command order wrong:\n%s", got)
	}
}

func TestWriteToAutoexecText_FirstWriteAndIdempotentUpdate(t *testing.T) {
	vm := Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    0,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosClassic,
		LeftHanded: false,
	}

	existing := "bind \"f\" \"+lookatweapon\"\ncl_showfps 1\n"
	firstText, firstReport := WriteToAutoexecText(existing, vm)

	if firstReport.ReplacedKeys == nil || firstReport.AppendedKeys == nil || firstReport.CommentedKeys == nil {
		t.Fatalf("WriteReport slices must be non-nil: %#v", firstReport)
	}
	wantAppended := []string{
		KeyPresetPos, KeyFOV, KeyOffsetX, KeyOffsetY, KeyOffsetZ, KeyLeftHanded,
	}
	if !reflect.DeepEqual(firstReport.AppendedKeys, wantAppended) {
		t.Fatalf("firstReport.AppendedKeys = %v, want %v", firstReport.AppendedKeys, wantAppended)
	}
	if len(firstReport.ReplacedKeys) != 0 || len(firstReport.CommentedKeys) != 0 {
		t.Fatalf("expected empty ReplacedKeys and CommentedKeys on first write, got %#v", firstReport)
	}
	if !strings.HasPrefix(firstText, "bind \"f\" \"+lookatweapon\"\ncl_showfps 1\n\n// ===== 持枪视角设置") {
		t.Fatalf("expected managed block appended after blank line:\n%s", firstText)
	}

	// 再次以相同参数写入必须字节级幂等且无新增/替换/注释
	secondText, secondReport := WriteToAutoexecText(firstText, vm)
	if secondText != firstText {
		t.Fatalf("repeated write not idempotent:\nfirst:\n%s\nsecond:\n%s", firstText, secondText)
	}
	if secondReport.ReplacedKeys == nil || secondReport.AppendedKeys == nil || secondReport.CommentedKeys == nil {
		t.Fatalf("secondReport slices must be non-nil: %#v", secondReport)
	}
	if len(secondReport.ReplacedKeys) != 0 || len(secondReport.AppendedKeys) != 0 || len(secondReport.CommentedKeys) != 0 {
		t.Fatalf("expected empty report on idempotent write, got %#v", secondReport)
	}
}

func TestWriteToAutoexecText_ReplacesManagedBlockInPlaceAndPreservesCRLFAndBOM(t *testing.T) {
	initialVM := Viewmodel{
		FOV:        60,
		OffsetX:    1,
		OffsetY:    1,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosCustom,
		LeftHanded: false,
	}
	block := strings.ReplaceAll(RenderManagedBlock(initialVM), "\n", "\r\n")
	existing := "\ufeff// top header\r\n\r\n" + block + "\r\n\r\n// bottom footer\r\nbind \"v\" \"noclip\"\r\n"

	updatedVM := Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    1,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosCustom,
		LeftHanded: true,
	}

	got, report := WriteToAutoexecText(existing, updatedVM)

	if !strings.HasPrefix(got, "\ufeff// top header\r\n") {
		t.Fatalf("expected UTF-8 BOM and CRLF preserved, got %q", got)
	}
	if !strings.HasSuffix(got, "\r\n// bottom footer\r\nbind \"v\" \"noclip\"\r\n") {
		t.Fatalf("expected managed block replaced in-place before bottom footer, got:\n%s", got)
	}
	if strings.Count(got, "// ===== 持枪视角设置（由 CS2 配置备份工具生成）=====") != 1 {
		t.Fatalf("expected exactly one managed block, got:\n%s", got)
	}
	wantReplaced := []string{KeyFOV, KeyOffsetX, KeyLeftHanded}
	if !reflect.DeepEqual(report.ReplacedKeys, wantReplaced) {
		t.Fatalf("report.ReplacedKeys = %v, want %v", report.ReplacedKeys, wantReplaced)
	}
	if len(report.AppendedKeys) != 0 || len(report.CommentedKeys) != 0 {
		t.Fatalf("expected empty AppendedKeys/CommentedKeys, got %#v", report)
	}
}

func TestWriteToAutoexecText_CommentsScatteredLinesAndPreservesCrosshairBlock(t *testing.T) {
	crosshairBlock := strings.Join([]string{
		"// ===== 准星设置（由 CS2 配置备份工具生成）=====",
		"cl_crosshairstyle 4",
		"cl_crosshair_length 3",
		"cl_crosshair_screen_height 1080",
		"// ===== 准星设置结束 =====",
	}, "\n")

	existing := strings.Join([]string{
		"// user binds",
		`bind "mwheeldown" "+jump"`,
		`alias "+jumpthrow" "+jump"`,
		"crosshair 1",
		"",
		"viewmodel_fov 60 // old fov",
		`viewmodel_offset_x "1"`,
		"viewmodel_presetpos 3",
		`bind "q" "lastinv"; cl_prefer_lefthanded 1`,
		"",
		crosshairBlock,
		"",
	}, "\n")

	vm := Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    0,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosClassic,
		LeftHanded: false,
	}

	got, report := WriteToAutoexecText(existing, vm)

	// 1. 准星区块与用户脚本必须完好无损
	if !strings.Contains(got, crosshairBlock) {
		t.Fatalf("crosshair managed block was modified or lost:\n%s", got)
	}
	for _, preserved := range []string{
		`bind "mwheeldown" "+jump"`,
		`alias "+jumpthrow" "+jump"`,
		"crosshair 1",
		`bind "q" "lastinv"`,
	} {
		if !strings.Contains(got, preserved) {
			t.Fatalf("expected user command %q preserved, got:\n%s", preserved, got)
		}
	}

	// 2. 散落的持枪指令必须被注释归档（// [持枪视角] ...）
	for _, archived := range []string{
		"// [持枪视角] viewmodel_fov 60 // old fov",
		`// [持枪视角] viewmodel_offset_x "1"`,
		"// [持枪视角] viewmodel_presetpos 3",
		"// [持枪视角] cl_prefer_lefthanded 1",
	} {
		if !strings.Contains(got, archived) {
			t.Fatalf("expected scattered line archived as %q, got:\n%s", archived, got)
		}
	}

	// 3. 报告字段准确
	wantCommented := []string{KeyFOV, KeyOffsetX, KeyPresetPos, KeyLeftHanded}
	if !reflect.DeepEqual(report.CommentedKeys, wantCommented) {
		t.Fatalf("report.CommentedKeys = %v, want %v", report.CommentedKeys, wantCommented)
	}
	wantReplaced := []string{KeyPresetPos, KeyFOV, KeyOffsetX, KeyLeftHanded}
	if !reflect.DeepEqual(report.ReplacedKeys, wantReplaced) {
		t.Fatalf("report.ReplacedKeys = %v, want %v", report.ReplacedKeys, wantReplaced)
	}
	wantAppended := []string{KeyOffsetY, KeyOffsetZ}
	if !reflect.DeepEqual(report.AppendedKeys, wantAppended) {
		t.Fatalf("report.AppendedKeys = %v, want %v", report.AppendedKeys, wantAppended)
	}

	// 4. 再次写入必须幂等，不再重复注释已归档行
	got2, report2 := WriteToAutoexecText(got, vm)
	if got2 != got {
		t.Fatalf("second write after archiving scattered lines not idempotent:\nfirst:\n%s\nsecond:\n%s", got, got2)
	}
	if len(report2.CommentedKeys) != 0 || len(report2.ReplacedKeys) != 0 || len(report2.AppendedKeys) != 0 {
		t.Fatalf("expected empty report on second write, got %#v", report2)
	}

	// 5. 端到端读回验证：CS2 执行写出的 autoexec.cfg 后得到的参数与目标完全一致
	parsed, _ := applyAutoexec(Default(), got)
	parsed.Normalize()
	wantVM := Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    0,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosCustom,
		LeftHanded: false,
	}
	if parsed != wantVM {
		t.Fatalf("round-trip applyAutoexec() = %+v, want %+v", parsed, wantVM)
	}
}

func TestWriteAutoexecFile_CreatesParentDirsAndUpdatesAtomically(t *testing.T) {
	tmp := testutil.TempDir(t)
	autoexecPath := filepath.Join(tmp, "game", "csgo", "cfg", "autoexec.cfg")

	vm := Viewmodel{
		FOV:        65,
		OffsetX:    2,
		OffsetY:    1.5,
		OffsetZ:    -1,
		PresetPos:  PresetPosClassic,
		LeftHanded: true,
	}

	report, err := WriteAutoexecFile(autoexecPath, vm)
	if err != nil {
		t.Fatalf("WriteAutoexecFile() unexpected error: %v", err)
	}
	if report == nil {
		t.Fatalf("WriteAutoexecFile() returned nil report")
	}
	if len(report.AppendedKeys) != 6 {
		t.Fatalf("expected 6 appended keys on new file, got %v", report.AppendedKeys)
	}

	// 验证 LoadEffective 可以直接读回完全一致的结果
	loaded, err := LoadEffective("", tmp, "")
	if err != nil {
		t.Fatalf("LoadEffective() unexpected error: %v", err)
	}
	wantVM := Viewmodel{
		FOV:        65,
		OffsetX:    2,
		OffsetY:    1.5,
		OffsetZ:    -1,
		PresetPos:  PresetPosCustom,
		LeftHanded: true,
	}
	if loaded.Viewmodel != wantVM {
		t.Fatalf("LoadEffective() = %+v, want %+v", loaded.Viewmodel, wantVM)
	}
	if !loaded.FromAutoexec {
		t.Fatalf("expected FromAutoexec=true after WriteAutoexecFile")
	}

	// 再次写入相同值应幂等
	beforeBytes, err := os.ReadFile(autoexecPath)
	if err != nil {
		t.Fatalf("ReadFile() failed: %v", err)
	}
	report2, err := WriteAutoexecFile(autoexecPath, vm)
	if err != nil {
		t.Fatalf("second WriteAutoexecFile() unexpected error: %v", err)
	}
	if len(report2.ReplacedKeys) != 0 || len(report2.AppendedKeys) != 0 || len(report2.CommentedKeys) != 0 {
		t.Fatalf("expected empty report on second WriteAutoexecFile, got %#v", report2)
	}
	afterBytes, err := os.ReadFile(autoexecPath)
	if err != nil {
		t.Fatalf("ReadFile() after second write failed: %v", err)
	}
	if string(afterBytes) != string(beforeBytes) {
		t.Fatalf("second WriteAutoexecFile() changed file contents")
	}

	// Updating an existing autoexec.cfg must leave a .bak.<timestamp> safety backup (matching crosshair writer).
	baks, globErr := filepath.Glob(autoexecPath + ".bak.*")
	if globErr != nil || len(baks) == 0 {
		t.Fatalf("expected backup file %s.bak.* after rewriting existing autoexec.cfg, got %v (err=%v)", autoexecPath, baks, globErr)
	}

	if _, err := WriteAutoexecFile("   ", vm); err == nil {
		t.Fatalf("expected error for empty autoexecPath")
	}
}

func TestExportStandaloneFile_CreatesParentDirsAndWritesCFG(t *testing.T) {
	tmp := testutil.TempDir(t)
	targetPath := filepath.Join(tmp, "exports", "nested", "viewmodel.cfg")

	vm := Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    0,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosClassic,
		LeftHanded: false,
	}

	if err := ExportStandaloneFile(targetPath, vm); err != nil {
		t.Fatalf("ExportStandaloneFile() unexpected error: %v", err)
	}

	data, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("ReadFile() exported file failed: %v", err)
	}
	if string(data) != RenderStandaloneCFG(vm) {
		t.Fatalf("exported content mismatch:\ngot:\n%s\nwant:\n%s", string(data), RenderStandaloneCFG(vm))
	}

	if err := ExportStandaloneFile("", vm); err == nil {
		t.Fatalf("expected error for empty targetPath")
	}
}
