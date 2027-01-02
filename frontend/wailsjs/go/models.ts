export namespace app {
	
	export class ActiveAccountChanges {
	    accountId: string;
	    username: string;
	    hasBackup: boolean;
	    hasChanges: boolean;
	    changedCount: number;
	    addedCount: number;
	    modifiedCount: number;
	    deletedCount: number;
	    changedFiles: string[];
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new ActiveAccountChanges(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accountId = source["accountId"];
	        this.username = source["username"];
	        this.hasBackup = source["hasBackup"];
	        this.hasChanges = source["hasChanges"];
	        this.changedCount = source["changedCount"];
	        this.addedCount = source["addedCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.deletedCount = source["deletedCount"];
	        this.changedFiles = source["changedFiles"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class AppInfo {
	    name: string;
	    version: string;
	    description: string;
	    os: string;
	    arch: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.description = source["description"];
	        this.os = source["os"];
	        this.arch = source["arch"];
	    }
	}

}

export namespace backup {
	
	export class BackupCleanupResult {
	    deleted_files: number;
	    freed_bytes: number;
	    skipped_files: number;
	    deleted_paths: string[];
	    failed_paths: string[];
	
	    static createFrom(source: any = {}) {
	        return new BackupCleanupResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deleted_files = source["deleted_files"];
	        this.freed_bytes = source["freed_bytes"];
	        this.skipped_files = source["skipped_files"];
	        this.deleted_paths = source["deleted_paths"];
	        this.failed_paths = source["failed_paths"];
	    }
	}
	export class BackupLaunchOptionsMeta {
	    account_id: string;
	    launch_options: string;
	    launch_options_captured: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BackupLaunchOptionsMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.launch_options = source["launch_options"];
	        this.launch_options_captured = source["launch_options_captured"];
	    }
	}
	export class BackupResidueGroup {
	    category: string;
	    label: string;
	    file_count: number;
	    total_bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new BackupResidueGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.category = source["category"];
	        this.label = source["label"];
	        this.file_count = source["file_count"];
	        this.total_bytes = source["total_bytes"];
	    }
	}
	export class BackupResidueItem {
	    path: string;
	    name: string;
	    category: string;
	    size: number;
	    modified_at: string;
	    age_days: number;
	
	    static createFrom(source: any = {}) {
	        return new BackupResidueItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.size = source["size"];
	        this.modified_at = source["modified_at"];
	        this.age_days = source["age_days"];
	    }
	}
	export class BackupResiduePreview {
	    total_files: number;
	    total_bytes: number;
	    oldest_at: string;
	    newest_at: string;
	    min_age_days: number;
	    skipped_count: number;
	    groups: BackupResidueGroup[];
	    items: BackupResidueItem[];
	
	    static createFrom(source: any = {}) {
	        return new BackupResiduePreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total_files = source["total_files"];
	        this.total_bytes = source["total_bytes"];
	        this.oldest_at = source["oldest_at"];
	        this.newest_at = source["newest_at"];
	        this.min_age_days = source["min_age_days"];
	        this.skipped_count = source["skipped_count"];
	        this.groups = this.convertValues(source["groups"], BackupResidueGroup);
	        this.items = this.convertValues(source["items"], BackupResidueItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DemoDeleteResult {
	    deleted_count: number;
	    sidecars_deleted: number;
	    freed_bytes: number;
	    skipped_symlinks: number;
	    deleted_rel_paths: string[];
	    skipped_rel_paths: string[];
	    failed_rel_paths: string[];
	
	    static createFrom(source: any = {}) {
	        return new DemoDeleteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deleted_count = source["deleted_count"];
	        this.sidecars_deleted = source["sidecars_deleted"];
	        this.freed_bytes = source["freed_bytes"];
	        this.skipped_symlinks = source["skipped_symlinks"];
	        this.deleted_rel_paths = source["deleted_rel_paths"];
	        this.skipped_rel_paths = source["skipped_rel_paths"];
	        this.failed_rel_paths = source["failed_rel_paths"];
	    }
	}
	export class DemoFileInfo {
	    name: string;
	    rel_path: string;
	    folder: string;
	    size_bytes: number;
	    has_info_sidecar: boolean;
	    info_size_bytes: number;
	    mod_time: string;
	    age_days: number;
	
	    static createFrom(source: any = {}) {
	        return new DemoFileInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.rel_path = source["rel_path"];
	        this.folder = source["folder"];
	        this.size_bytes = source["size_bytes"];
	        this.has_info_sidecar = source["has_info_sidecar"];
	        this.info_size_bytes = source["info_size_bytes"];
	        this.mod_time = source["mod_time"];
	        this.age_days = source["age_days"];
	    }
	}
	export class DemoScanReport {
	    items: DemoFileInfo[];
	    total_count: number;
	    total_bytes: number;
	    replays_dir: string;
	    csgo_dir: string;
	    skipped_symlinks: number;
	
	    static createFrom(source: any = {}) {
	        return new DemoScanReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], DemoFileInfo);
	        this.total_count = source["total_count"];
	        this.total_bytes = source["total_bytes"];
	        this.replays_dir = source["replays_dir"];
	        this.csgo_dir = source["csgo_dir"];
	        this.skipped_symlinks = source["skipped_symlinks"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DiffLine {
	    type: string;
	    old_line_num: number;
	    new_line_num: number;
	    content: string;
	    old_content?: string;
	
	    static createFrom(source: any = {}) {
	        return new DiffLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.old_line_num = source["old_line_num"];
	        this.new_line_num = source["new_line_num"];
	        this.content = source["content"];
	        this.old_content = source["old_content"];
	    }
	}
	export class DiffResult {
	    lines: DiffLine[];
	    add_count: number;
	    del_count: number;
	    mod_count: number;
	
	    static createFrom(source: any = {}) {
	        return new DiffResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = this.convertValues(source["lines"], DiffLine);
	        this.add_count = source["add_count"];
	        this.del_count = source["del_count"];
	        this.mod_count = source["mod_count"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FileDiffItem {
	    rel_path: string;
	    status: string;
	    snapshot_hash?: string;
	    live_hash?: string;
	    diff?: DiffResult;
	
	    static createFrom(source: any = {}) {
	        return new FileDiffItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rel_path = source["rel_path"];
	        this.status = source["status"];
	        this.snapshot_hash = source["snapshot_hash"];
	        this.live_hash = source["live_hash"];
	        this.diff = this.convertValues(source["diff"], DiffResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GameCFGFile {
	    name: string;
	    size: number;
	    modified: string;
	    ext: string;
	    source: string;
	    read_only: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GameCFGFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.modified = source["modified"];
	        this.ext = source["ext"];
	        this.source = source["source"];
	        this.read_only = source["read_only"];
	    }
	}
	export class RestoreResult {
	    dropped_versions: string[];
	    selective: boolean;
	    categories: string[];
	    restored_files?: string[];
	    changes?: logger.LogChange[];
	    steam_cloud_status?: steam.SteamCloudStatus;
	    launch_options_restored: boolean;
	    launch_options_skipped: boolean;
	    launch_options_value?: string;
	
	    static createFrom(source: any = {}) {
	        return new RestoreResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dropped_versions = source["dropped_versions"];
	        this.selective = source["selective"];
	        this.categories = source["categories"];
	        this.restored_files = source["restored_files"];
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	        this.steam_cloud_status = this.convertValues(source["steam_cloud_status"], steam.SteamCloudStatus);
	        this.launch_options_restored = source["launch_options_restored"];
	        this.launch_options_skipped = source["launch_options_skipped"];
	        this.launch_options_value = source["launch_options_value"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SnapshotInfo {
	    id: string;
	    account_id: string;
	    created_at: string;
	    note: string;
	    pinned: boolean;
	    total_files: number;
	    total_bytes: number;
	    file_hashes: Record<string, string>;
	    launch_options: string;
	    launch_options_captured: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SnapshotInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.account_id = source["account_id"];
	        this.created_at = source["created_at"];
	        this.note = source["note"];
	        this.pinned = source["pinned"];
	        this.total_files = source["total_files"];
	        this.total_bytes = source["total_bytes"];
	        this.file_hashes = source["file_hashes"];
	        this.launch_options = source["launch_options"];
	        this.launch_options_captured = source["launch_options_captured"];
	    }
	}
	export class SnapshotIntegrityFile {
	    rel_path: string;
	    status: string;
	    expected_prefix?: string;
	    actual_prefix?: string;
	    size?: number;
	
	    static createFrom(source: any = {}) {
	        return new SnapshotIntegrityFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rel_path = source["rel_path"];
	        this.status = source["status"];
	        this.expected_prefix = source["expected_prefix"];
	        this.actual_prefix = source["actual_prefix"];
	        this.size = source["size"];
	    }
	}
	export class SnapshotIntegrityReport {
	    account_id: string;
	    snapshot_id: string;
	    healthy: boolean;
	    total_checked: number;
	    ok_count: number;
	    missing_count: number;
	    tampered_count: number;
	    extra_count: number;
	    skipped_count: number;
	    files: SnapshotIntegrityFile[];
	
	    static createFrom(source: any = {}) {
	        return new SnapshotIntegrityReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.snapshot_id = source["snapshot_id"];
	        this.healthy = source["healthy"];
	        this.total_checked = source["total_checked"];
	        this.ok_count = source["ok_count"];
	        this.missing_count = source["missing_count"];
	        this.tampered_count = source["tampered_count"];
	        this.extra_count = source["extra_count"];
	        this.skipped_count = source["skipped_count"];
	        this.files = this.convertValues(source["files"], SnapshotIntegrityFile);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class UserRollbackInfo {
	    has_rollback: boolean;
	    has_files_rollback: boolean;
	    has_launch_options: boolean;
	    previous_launch_options: string;
	
	    static createFrom(source: any = {}) {
	        return new UserRollbackInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.has_rollback = source["has_rollback"];
	        this.has_files_rollback = source["has_files_rollback"];
	        this.has_launch_options = source["has_launch_options"];
	        this.previous_launch_options = source["previous_launch_options"];
	    }
	}

}

export namespace cfgimport {
	
	export class ApplyRequest {
	    raw_text: string;
	    selected_ids: string[];
	    use_selection: boolean;
	    source_name?: string;
	
	    static createFrom(source: any = {}) {
	        return new ApplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.raw_text = source["raw_text"];
	        this.selected_ids = source["selected_ids"];
	        this.use_selection = source["use_selection"];
	        this.source_name = source["source_name"];
	    }
	}
	export class ImportItem {
	    id: string;
	    category: string;
	    category_label: string;
	    kind: string;
	    key: string;
	    label: string;
	    value: string;
	    command: string;
	    raw_line: string;
	    line: number;
	    selected: boolean;
	    share_code?: string;
	    script?: vcfg.ManagedScript;
	
	    static createFrom(source: any = {}) {
	        return new ImportItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.category = source["category"];
	        this.category_label = source["category_label"];
	        this.kind = source["kind"];
	        this.key = source["key"];
	        this.label = source["label"];
	        this.value = source["value"];
	        this.command = source["command"];
	        this.raw_line = source["raw_line"];
	        this.line = source["line"];
	        this.selected = source["selected"];
	        this.share_code = source["share_code"];
	        this.script = this.convertValues(source["script"], vcfg.ManagedScript);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ApplyResult {
	    autoexec_path: string;
	    backup_path?: string;
	    created: boolean;
	    applied_count: number;
	    skipped_count: number;
	    stripped_count: number;
	    applied_categories: string[];
	    applied_items: ImportItem[];
	    diff?: backup.DiffResult;
	    cs2_running: boolean;
	    changes: logger.LogChange[];
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new ApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoexec_path = source["autoexec_path"];
	        this.backup_path = source["backup_path"];
	        this.created = source["created"];
	        this.applied_count = source["applied_count"];
	        this.skipped_count = source["skipped_count"];
	        this.stripped_count = source["stripped_count"];
	        this.applied_categories = source["applied_categories"];
	        this.applied_items = this.convertValues(source["applied_items"], ImportItem);
	        this.diff = this.convertValues(source["diff"], backup.DiffResult);
	        this.cs2_running = source["cs2_running"];
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CategorySummary {
	    category: string;
	    label: string;
	    total_count: number;
	    selected_count: number;
	
	    static createFrom(source: any = {}) {
	        return new CategorySummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.category = source["category"];
	        this.label = source["label"];
	        this.total_count = source["total_count"];
	        this.selected_count = source["selected_count"];
	    }
	}
	export class FileLoadResult {
	    cancelled: boolean;
	    file_path: string;
	    file_name: string;
	    content: string;
	    size_bytes: number;
	    has_bom: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileLoadResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cancelled = source["cancelled"];
	        this.file_path = source["file_path"];
	        this.file_name = source["file_name"];
	        this.content = source["content"];
	        this.size_bytes = source["size_bytes"];
	        this.has_bom = source["has_bom"];
	    }
	}
	
	export class StrippedItem {
	    category: string;
	    category_label: string;
	    command: string;
	    raw_line: string;
	    line: number;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new StrippedItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.category = source["category"];
	        this.category_label = source["category_label"];
	        this.command = source["command"];
	        this.raw_line = source["raw_line"];
	        this.line = source["line"];
	        this.reason = source["reason"];
	    }
	}
	export class ImportPreview {
	    items: ImportItem[];
	    stripped_items: StrippedItem[];
	    categories: CategorySummary[];
	    detected_share_code?: string;
	    autoexec_path: string;
	    autoexec_exists: boolean;
	    before_text: string;
	    after_text: string;
	    diff?: backup.DiffResult;
	    selected_count: number;
	    total_safe_count: number;
	    stripped_count: number;
	    has_changes: boolean;
	    cs2_running: boolean;
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], ImportItem);
	        this.stripped_items = this.convertValues(source["stripped_items"], StrippedItem);
	        this.categories = this.convertValues(source["categories"], CategorySummary);
	        this.detected_share_code = source["detected_share_code"];
	        this.autoexec_path = source["autoexec_path"];
	        this.autoexec_exists = source["autoexec_exists"];
	        this.before_text = source["before_text"];
	        this.after_text = source["after_text"];
	        this.diff = this.convertValues(source["diff"], backup.DiffResult);
	        this.selected_count = source["selected_count"];
	        this.total_safe_count = source["total_safe_count"];
	        this.stripped_count = source["stripped_count"];
	        this.has_changes = source["has_changes"];
	        this.cs2_running = source["cs2_running"];
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace crosshair {
	
	export class Convar {
	    key: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new Convar(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.value = source["value"];
	    }
	}
	export class CommandPreview {
	    lines: Convar[];
	    console: string;
	    share: string;
	
	    static createFrom(source: any = {}) {
	        return new CommandPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = this.convertValues(source["lines"], Convar);
	        this.console = source["console"];
	        this.share = source["share"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RGBA {
	    r: number;
	    g: number;
	    b: number;
	    a: number;
	
	    static createFrom(source: any = {}) {
	        return new RGBA(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.r = source["r"];
	        this.g = source["g"];
	        this.b = source["b"];
	        this.a = source["a"];
	    }
	}
	export class Crosshair {
	    format: string;
	    style: number;
	    follow_recoil: boolean;
	    dot: boolean;
	    t_style: boolean;
	    outline_mode: number;
	    color: RGBA;
	    outline_color: RGBA;
	    gap: number;
	    length: number;
	    thickness: number;
	    spread_limit: number;
	    split_dist: number;
	    inner_alpha: number;
	    outer_alpha: number;
	    split_ratio: number;
	    screen_height: number;
	    scope_dot_scale: number;
	    scope_dot_use_color: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Crosshair(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format = source["format"];
	        this.style = source["style"];
	        this.follow_recoil = source["follow_recoil"];
	        this.dot = source["dot"];
	        this.t_style = source["t_style"];
	        this.outline_mode = source["outline_mode"];
	        this.color = this.convertValues(source["color"], RGBA);
	        this.outline_color = this.convertValues(source["outline_color"], RGBA);
	        this.gap = source["gap"];
	        this.length = source["length"];
	        this.thickness = source["thickness"];
	        this.spread_limit = source["spread_limit"];
	        this.split_dist = source["split_dist"];
	        this.inner_alpha = source["inner_alpha"];
	        this.outer_alpha = source["outer_alpha"];
	        this.split_ratio = source["split_ratio"];
	        this.screen_height = source["screen_height"];
	        this.scope_dot_scale = source["scope_dot_scale"];
	        this.scope_dot_use_color = source["scope_dot_use_color"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ParsedCFG {
	    crosshair: Crosshair;
	    found_keys: string[];
	    missing_keys: string[];
	    display_toggle: string;
	    display_toggle_present: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ParsedCFG(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.crosshair = this.convertValues(source["crosshair"], Crosshair);
	        this.found_keys = source["found_keys"];
	        this.missing_keys = source["missing_keys"];
	        this.display_toggle = source["display_toggle"];
	        this.display_toggle_present = source["display_toggle_present"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Preset {
	    id: string;
	    name: string;
	    description: string;
	    builtin: boolean;
	    crosshair: Crosshair;
	
	    static createFrom(source: any = {}) {
	        return new Preset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.builtin = source["builtin"];
	        this.crosshair = this.convertValues(source["crosshair"], Crosshair);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class WriteReport {
	    replaced_keys: string[];
	    appended_keys: string[];
	    commented_keys: string[];
	    display_toggle: string;
	    preserved_toggle: boolean;
	    changes: logger.LogChange[];
	
	    static createFrom(source: any = {}) {
	        return new WriteReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.replaced_keys = source["replaced_keys"];
	        this.appended_keys = source["appended_keys"];
	        this.commented_keys = source["commented_keys"];
	        this.display_toggle = source["display_toggle"];
	        this.preserved_toggle = source["preserved_toggle"];
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SaveResult {
	    path: string;
	    report: WriteReport;
	    backup_path: string;
	    share_code: string;
	    created: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.report = this.convertValues(source["report"], WriteReport);
	        this.backup_path = source["backup_path"];
	        this.share_code = source["share_code"];
	        this.created = source["created"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class State {
	    path: string;
	    exists: boolean;
	    parsed: ParsedCFG;
	    share_code: string;
	    source: string;
	    sources: Record<string, string>;
	    from_autoexec: boolean;
	    autoexec_found_keys: string[];
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.exists = source["exists"];
	        this.parsed = this.convertValues(source["parsed"], ParsedCFG);
	        this.share_code = source["share_code"];
	        this.source = source["source"];
	        this.sources = source["sources"];
	        this.from_autoexec = source["from_autoexec"];
	        this.autoexec_found_keys = source["autoexec_found_keys"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace lan {
	
	export class DiscoveredDevice {
	    ip: string;
	    port: number;
	    name: string;
	    version: string;
	    // Go type: time
	    last_seen: any;
	    is_manual: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiscoveredDevice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.last_seen = this.convertValues(source["last_seen"], null);
	        this.is_manual = source["is_manual"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DownloadedBackupResult {
	    account_id: string;
	    dest_dir: string;
	    total_files: number;
	    total_bytes: number;
	    source_name: string;
	    download_time: string;
	
	    static createFrom(source: any = {}) {
	        return new DownloadedBackupResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.dest_dir = source["dest_dir"];
	        this.total_files = source["total_files"];
	        this.total_bytes = source["total_bytes"];
	        this.source_name = source["source_name"];
	        this.download_time = source["download_time"];
	    }
	}
	export class LANServerStatus {
	    running: boolean;
	    url: string;
	    all_urls: string[];
	    port: number;
	    share_name: string;
	    pin: string;
	    pin_enabled: boolean;
	    shared_count: number;
	    connections: number;
	    shared_local_ids: string[];
	    shared_zip_paths: string[];
	    rate_limit: number;
	    bind_address: string;
	    available_addresses: string[];
	
	    static createFrom(source: any = {}) {
	        return new LANServerStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.url = source["url"];
	        this.all_urls = source["all_urls"];
	        this.port = source["port"];
	        this.share_name = source["share_name"];
	        this.pin = source["pin"];
	        this.pin_enabled = source["pin_enabled"];
	        this.shared_count = source["shared_count"];
	        this.connections = source["connections"];
	        this.shared_local_ids = source["shared_local_ids"];
	        this.shared_zip_paths = source["shared_zip_paths"];
	        this.rate_limit = source["rate_limit"];
	        this.bind_address = source["bind_address"];
	        this.available_addresses = source["available_addresses"];
	    }
	}
	export class PackageInfo {
	    filename: string;
	    path: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new PackageInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.filename = source["filename"];
	        this.path = source["path"];
	        this.size = source["size"];
	    }
	}
	export class RemoteBackupItem {
	    id: string;
	    filename: string;
	    size: number;
	    backup_name: string;
	    created_at: string;
	    contains_cfg: boolean;
	    contains_userdata: boolean;
	    is_local: boolean;
	    account_id?: string;
	
	    static createFrom(source: any = {}) {
	        return new RemoteBackupItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.filename = source["filename"];
	        this.size = source["size"];
	        this.backup_name = source["backup_name"];
	        this.created_at = source["created_at"];
	        this.contains_cfg = source["contains_cfg"];
	        this.contains_userdata = source["contains_userdata"];
	        this.is_local = source["is_local"];
	        this.account_id = source["account_id"];
	    }
	}

}

export namespace logger {
	
	export class LogChange {
	    kind: string;
	    action: string;
	    key: string;
	    old_value?: string;
	    new_value?: string;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new LogChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.action = source["action"];
	        this.key = source["key"];
	        this.old_value = source["old_value"];
	        this.new_value = source["new_value"];
	        this.note = source["note"];
	    }
	}
	export class LogEntry {
	    id: number;
	    timestamp: string;
	    level: string;
	    category?: string;
	    target?: string;
	    message: string;
	    changes?: LogChange[];
	    truncated_count?: number;
	
	    static createFrom(source: any = {}) {
	        return new LogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.timestamp = source["timestamp"];
	        this.level = source["level"];
	        this.category = source["category"];
	        this.target = source["target"];
	        this.message = source["message"];
	        this.changes = this.convertValues(source["changes"], LogChange);
	        this.truncated_count = source["truncated_count"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace profiles {
	
	export class ApplySceneRequest {
	    profile_id: string;
	    account_id?: string;
	    apply_autoexec: boolean;
	    apply_video: boolean;
	    apply_launch_options: boolean;
	    apply_userdata_730: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ApplySceneRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile_id = source["profile_id"];
	        this.account_id = source["account_id"];
	        this.apply_autoexec = source["apply_autoexec"];
	        this.apply_video = source["apply_video"];
	        this.apply_launch_options = source["apply_launch_options"];
	        this.apply_userdata_730 = source["apply_userdata_730"];
	    }
	}
	export class ApplySceneResult {
	    profile_id: string;
	    profile_name: string;
	    account_id?: string;
	    rollback_snapshot_id?: string;
	    autoexec_backup_path?: string;
	    autoexec_applied: boolean;
	    video_applied: boolean;
	    video_read_only_kept: boolean;
	    launch_options_applied: boolean;
	    launch_options_value?: string;
	    userdata_730_applied: boolean;
	    userdata_730_files: string[];
	    applied_components: string[];
	
	    static createFrom(source: any = {}) {
	        return new ApplySceneResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile_id = source["profile_id"];
	        this.profile_name = source["profile_name"];
	        this.account_id = source["account_id"];
	        this.rollback_snapshot_id = source["rollback_snapshot_id"];
	        this.autoexec_backup_path = source["autoexec_backup_path"];
	        this.autoexec_applied = source["autoexec_applied"];
	        this.video_applied = source["video_applied"];
	        this.video_read_only_kept = source["video_read_only_kept"];
	        this.launch_options_applied = source["launch_options_applied"];
	        this.launch_options_value = source["launch_options_value"];
	        this.userdata_730_applied = source["userdata_730_applied"];
	        this.userdata_730_files = source["userdata_730_files"];
	        this.applied_components = source["applied_components"];
	    }
	}
	export class EnterNetcafeRequest {
	    target_account_id: string;
	    source_type?: string;
	    zip_path?: string;
	    source_backup_id?: string;
	    apply_userdata_730: boolean;
	    apply_game_cfg: boolean;
	    apply_launch_options: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EnterNetcafeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target_account_id = source["target_account_id"];
	        this.source_type = source["source_type"];
	        this.zip_path = source["zip_path"];
	        this.source_backup_id = source["source_backup_id"];
	        this.apply_userdata_730 = source["apply_userdata_730"];
	        this.apply_game_cfg = source["apply_game_cfg"];
	        this.apply_launch_options = source["apply_launch_options"];
	    }
	}
	export class ExitNetcafeRequest {
	    delete_temp_import: boolean;
	    skip_launch_options?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExitNetcafeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.delete_temp_import = source["delete_temp_import"];
	        this.skip_launch_options = source["skip_launch_options"];
	    }
	}
	export class ExitNetcafeResult {
	    session_id: string;
	    target_account_id: string;
	    restored_userdata_730: boolean;
	    restored_cfg_files: string[];
	    deleted_cfg_files: string[];
	    restored_launch_options: boolean;
	    restored_launch_options_value?: string;
	    deleted_temp_import_id?: string;
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new ExitNetcafeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.session_id = source["session_id"];
	        this.target_account_id = source["target_account_id"];
	        this.restored_userdata_730 = source["restored_userdata_730"];
	        this.restored_cfg_files = source["restored_cfg_files"];
	        this.deleted_cfg_files = source["deleted_cfg_files"];
	        this.restored_launch_options = source["restored_launch_options"];
	        this.restored_launch_options_value = source["restored_launch_options_value"];
	        this.deleted_temp_import_id = source["deleted_temp_import_id"];
	        this.warnings = source["warnings"];
	    }
	}
	export class NetcafeSessionStatus {
	    active: boolean;
	    session_id?: string;
	    target_account_id?: string;
	    source_type?: string;
	    source_label?: string;
	    source_id?: string;
	    temp_imported_source_id?: string;
	    started_at?: string;
	    baseline_had_730: boolean;
	    baseline_had_cfg: boolean;
	    baseline_video_read_only: boolean;
	    baseline_cfg_inventory: string[];
	    added_cfg_files: string[];
	    applied_userdata_730: boolean;
	    applied_cfg_count: number;
	    launch_options_modified: boolean;
	    baseline_launch_options?: string;
	    applied_launch_options?: string;
	
	    static createFrom(source: any = {}) {
	        return new NetcafeSessionStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.session_id = source["session_id"];
	        this.target_account_id = source["target_account_id"];
	        this.source_type = source["source_type"];
	        this.source_label = source["source_label"];
	        this.source_id = source["source_id"];
	        this.temp_imported_source_id = source["temp_imported_source_id"];
	        this.started_at = source["started_at"];
	        this.baseline_had_730 = source["baseline_had_730"];
	        this.baseline_had_cfg = source["baseline_had_cfg"];
	        this.baseline_video_read_only = source["baseline_video_read_only"];
	        this.baseline_cfg_inventory = source["baseline_cfg_inventory"];
	        this.added_cfg_files = source["added_cfg_files"];
	        this.applied_userdata_730 = source["applied_userdata_730"];
	        this.applied_cfg_count = source["applied_cfg_count"];
	        this.launch_options_modified = source["launch_options_modified"];
	        this.baseline_launch_options = source["baseline_launch_options"];
	        this.applied_launch_options = source["applied_launch_options"];
	    }
	}
	export class SaveSceneRequest {
	    id?: string;
	    name: string;
	    description?: string;
	    icon?: string;
	    account_id?: string;
	    include_autoexec: boolean;
	    include_video: boolean;
	    include_launch_options: boolean;
	    include_userdata_730: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SaveSceneRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.icon = source["icon"];
	        this.account_id = source["account_id"];
	        this.include_autoexec = source["include_autoexec"];
	        this.include_video = source["include_video"];
	        this.include_launch_options = source["include_launch_options"];
	        this.include_userdata_730 = source["include_userdata_730"];
	    }
	}
	export class ScenePresetSuggestion {
	    key: string;
	    name: string;
	    description: string;
	    icon: string;
	
	    static createFrom(source: any = {}) {
	        return new ScenePresetSuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.icon = source["icon"];
	    }
	}
	export class SceneProfile {
	    id: string;
	    name: string;
	    description: string;
	    icon: string;
	    source_account_id?: string;
	    created_at: string;
	    updated_at: string;
	    has_autoexec: boolean;
	    has_video: boolean;
	    video_read_only: boolean;
	    has_launch_options: boolean;
	    launch_options?: string;
	    has_userdata_730: boolean;
	    userdata_730_files: string[];
	    autoexec_bytes?: number;
	    video_bytes?: number;
	    included_components: string[];
	
	    static createFrom(source: any = {}) {
	        return new SceneProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.icon = source["icon"];
	        this.source_account_id = source["source_account_id"];
	        this.created_at = source["created_at"];
	        this.updated_at = source["updated_at"];
	        this.has_autoexec = source["has_autoexec"];
	        this.has_video = source["has_video"];
	        this.video_read_only = source["video_read_only"];
	        this.has_launch_options = source["has_launch_options"];
	        this.launch_options = source["launch_options"];
	        this.has_userdata_730 = source["has_userdata_730"];
	        this.userdata_730_files = source["userdata_730_files"];
	        this.autoexec_bytes = source["autoexec_bytes"];
	        this.video_bytes = source["video_bytes"];
	        this.included_components = source["included_components"];
	    }
	}
	export class SmurfCloneRequest {
	    source_account_id: string;
	    target_account_ids: string[];
	    categories: string[];
	    preserve_target_video: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SmurfCloneRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source_account_id = source["source_account_id"];
	        this.target_account_ids = source["target_account_ids"];
	        this.categories = source["categories"];
	        this.preserve_target_video = source["preserve_target_video"];
	    }
	}
	export class SmurfCloneTargetResult {
	    target_account_id: string;
	    success: boolean;
	    rollback_snapshot_id?: string;
	    copied_count: number;
	    restored_files: string[];
	    launch_options_restored: boolean;
	    launch_options_skipped: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new SmurfCloneTargetResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target_account_id = source["target_account_id"];
	        this.success = source["success"];
	        this.rollback_snapshot_id = source["rollback_snapshot_id"];
	        this.copied_count = source["copied_count"];
	        this.restored_files = source["restored_files"];
	        this.launch_options_restored = source["launch_options_restored"];
	        this.launch_options_skipped = source["launch_options_skipped"];
	        this.error = source["error"];
	    }
	}
	export class SmurfCloneResult {
	    source_account_id: string;
	    source_snapshot_id?: string;
	    categories: string[];
	    preserve_target_video: boolean;
	    total_targets: number;
	    success_count: number;
	    failed_count: number;
	    results: SmurfCloneTargetResult[];
	
	    static createFrom(source: any = {}) {
	        return new SmurfCloneResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source_account_id = source["source_account_id"];
	        this.source_snapshot_id = source["source_snapshot_id"];
	        this.categories = source["categories"];
	        this.preserve_target_video = source["preserve_target_video"];
	        this.total_targets = source["total_targets"];
	        this.success_count = source["success_count"];
	        this.failed_count = source["failed_count"];
	        this.results = this.convertValues(source["results"], SmurfCloneTargetResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace settings {
	
	export class AppSettings {
	    auto_start: boolean;
	    minimize_to_tray: boolean;
	    sniff_changes: boolean;
	    auto_backup_on_cs2_exit: boolean;
	    launch_cs2_after_switch: boolean;
	    cs2_launch_server: string;
	
	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.auto_start = source["auto_start"];
	        this.minimize_to_tray = source["minimize_to_tray"];
	        this.sniff_changes = source["sniff_changes"];
	        this.auto_backup_on_cs2_exit = source["auto_backup_on_cs2_exit"];
	        this.launch_cs2_after_switch = source["launch_cs2_after_switch"];
	        this.cs2_launch_server = source["cs2_launch_server"];
	    }
	}

}

export namespace steam {
	
	export class LaunchOptionsSyncAccountResult {
	    account_id: string;
	    success: boolean;
	    unchanged: boolean;
	    old_options: string;
	    new_options: string;
	    error?: string;
	    changes?: logger.LogChange[];
	
	    static createFrom(source: any = {}) {
	        return new LaunchOptionsSyncAccountResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.success = source["success"];
	        this.unchanged = source["unchanged"];
	        this.old_options = source["old_options"];
	        this.new_options = source["new_options"];
	        this.error = source["error"];
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LaunchOptionsSyncResult {
	    options: string;
	    total_count: number;
	    success_count: number;
	    skipped_count: number;
	    failed_count: number;
	    results: LaunchOptionsSyncAccountResult[];
	
	    static createFrom(source: any = {}) {
	        return new LaunchOptionsSyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.options = source["options"];
	        this.total_count = source["total_count"];
	        this.success_count = source["success_count"];
	        this.skipped_count = source["skipped_count"];
	        this.failed_count = source["failed_count"];
	        this.results = this.convertValues(source["results"], LaunchOptionsSyncAccountResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SteamCloudStatus {
	    state: string;
	    cloud_tracked: boolean;
	    cloud_enabled: boolean;
	    cloud_flag_present: boolean;
	    remote_cache_exists: boolean;
	    tracked_file_count: number;
	    tracked_files: string[];
	    has_sync_record: boolean;
	    summary: string;
	    guidance: string;
	
	    static createFrom(source: any = {}) {
	        return new SteamCloudStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.cloud_tracked = source["cloud_tracked"];
	        this.cloud_enabled = source["cloud_enabled"];
	        this.cloud_flag_present = source["cloud_flag_present"];
	        this.remote_cache_exists = source["remote_cache_exists"];
	        this.tracked_file_count = source["tracked_file_count"];
	        this.tracked_files = source["tracked_files"];
	        this.has_sync_record = source["has_sync_record"];
	        this.summary = source["summary"];
	        this.guidance = source["guidance"];
	    }
	}
	export class SwitchLaunchConflict {
	    account_id: string;
	    requested_mode: string;
	    existing_flag: string;
	    existing_mode: string;
	    has_conflict: boolean;
	    launch_options: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new SwitchLaunchConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.requested_mode = source["requested_mode"];
	        this.existing_flag = source["existing_flag"];
	        this.existing_mode = source["existing_mode"];
	        this.has_conflict = source["has_conflict"];
	        this.launch_options = source["launch_options"];
	        this.message = source["message"];
	    }
	}
	export class UserCardInfo {
	    account_id: string;
	    steam64: string;
	    username: string;
	    account_name: string;
	    remember_password: boolean;
	    is_recent: boolean;
	    avatar_url: string;
	    notes: string;
	    tags: string[];
	    last_backup_at: string;
	    snapshot_count: number;
	
	    static createFrom(source: any = {}) {
	        return new UserCardInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.steam64 = source["steam64"];
	        this.username = source["username"];
	        this.account_name = source["account_name"];
	        this.remember_password = source["remember_password"];
	        this.is_recent = source["is_recent"];
	        this.avatar_url = source["avatar_url"];
	        this.notes = source["notes"];
	        this.tags = source["tags"];
	        this.last_backup_at = source["last_backup_at"];
	        this.snapshot_count = source["snapshot_count"];
	    }
	}

}

export namespace vcfg {
	
	export class AliasEntry {
	    name: string;
	    body: string;
	    source: string;
	    source_file?: string;
	    line: number;
	    overridden_body?: string;
	    overridden_source?: string;
	
	    static createFrom(source: any = {}) {
	        return new AliasEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.body = source["body"];
	        this.source = source["source"];
	        this.source_file = source["source_file"];
	        this.line = source["line"];
	        this.overridden_body = source["overridden_body"];
	        this.overridden_source = source["overridden_source"];
	    }
	}
	export class AnalogBindingEntry {
	    key: string;
	    raw_key: string;
	    action: string;
	    source: string;
	    source_file?: string;
	
	    static createFrom(source: any = {}) {
	        return new AnalogBindingEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.raw_key = source["raw_key"];
	        this.action = source["action"];
	        this.source = source["source"];
	        this.source_file = source["source_file"];
	    }
	}
	export class LogicStep {
	    label: string;
	    alias_name?: string;
	    commands: string[];
	    next_target?: string;
	    raw_body?: string;
	
	    static createFrom(source: any = {}) {
	        return new LogicStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.alias_name = source["alias_name"];
	        this.commands = source["commands"];
	        this.next_target = source["next_target"];
	        this.raw_body = source["raw_body"];
	    }
	}
	export class BindingLogic {
	    kind: string;
	    summary: string;
	    convar?: string;
	    values?: string[];
	    min?: string;
	    max?: string;
	    delta?: string;
	    factor?: string;
	    hold_alias?: string;
	    release_alias?: string;
	    hold_body?: string;
	    release_body?: string;
	    dispatcher_name?: string;
	    is_cyclic: boolean;
	    steps: LogicStep[];
	    source_files?: string[];
	    involved_aliases?: string[];
	
	    static createFrom(source: any = {}) {
	        return new BindingLogic(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.summary = source["summary"];
	        this.convar = source["convar"];
	        this.values = source["values"];
	        this.min = source["min"];
	        this.max = source["max"];
	        this.delta = source["delta"];
	        this.factor = source["factor"];
	        this.hold_alias = source["hold_alias"];
	        this.release_alias = source["release_alias"];
	        this.hold_body = source["hold_body"];
	        this.release_body = source["release_body"];
	        this.dispatcher_name = source["dispatcher_name"];
	        this.is_cyclic = source["is_cyclic"];
	        this.steps = this.convertValues(source["steps"], LogicStep);
	        this.source_files = source["source_files"];
	        this.involved_aliases = source["involved_aliases"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BindingEntry {
	    key: string;
	    raw_key: string;
	    action: string;
	    is_unbound: boolean;
	    source: string;
	    source_file?: string;
	    overridden_action?: string;
	    overridden_source?: string;
	    overridden_by_cfg: boolean;
	    vcfg_action?: string;
	    vcfg_source?: string;
	    logic?: BindingLogic;
	
	    static createFrom(source: any = {}) {
	        return new BindingEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.raw_key = source["raw_key"];
	        this.action = source["action"];
	        this.is_unbound = source["is_unbound"];
	        this.source = source["source"];
	        this.source_file = source["source_file"];
	        this.overridden_action = source["overridden_action"];
	        this.overridden_source = source["overridden_source"];
	        this.overridden_by_cfg = source["overridden_by_cfg"];
	        this.vcfg_action = source["vcfg_action"];
	        this.vcfg_source = source["vcfg_source"];
	        this.logic = this.convertValues(source["logic"], BindingLogic);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class CFGStatement {
	    kind: string;
	    command: string;
	    args: string[];
	    raw: string;
	    line: number;
	    source_file?: string;
	
	    static createFrom(source: any = {}) {
	        return new CFGStatement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.raw = source["raw"];
	        this.line = source["line"];
	        this.source_file = source["source_file"];
	    }
	}
	export class ExecIssue {
	    kind: string;
	    target: string;
	    source_file: string;
	    line?: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ExecIssue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.source_file = source["source_file"];
	        this.line = source["line"];
	        this.message = source["message"];
	    }
	}
	export class ScannedCFGFile {
	    path: string;
	    has_bom: boolean;
	    depth: number;
	    via: string;
	    line_count: number;
	
	    static createFrom(source: any = {}) {
	        return new ScannedCFGFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.has_bom = source["has_bom"];
	        this.depth = source["depth"];
	        this.via = source["via"];
	        this.line_count = source["line_count"];
	    }
	}
	export class LaunchConvar {
	    name: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new LaunchConvar(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	    }
	}
	export class LaunchExec {
	    target: string;
	    optional?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LaunchExec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.optional = source["optional"];
	    }
	}
	export class LaunchFlag {
	    name: string;
	    raw: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new LaunchFlag(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.raw = source["raw"];
	        this.value = source["value"];
	    }
	}
	export class ParsedLaunchOptions {
	    raw: string;
	    flags: LaunchFlag[];
	    execs: LaunchExec[];
	    convars: LaunchConvar[];
	    has_autoexec: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ParsedLaunchOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.raw = source["raw"];
	        this.flags = this.convertValues(source["flags"], LaunchFlag);
	        this.execs = this.convertValues(source["execs"], LaunchExec);
	        this.convars = this.convertValues(source["convars"], LaunchConvar);
	        this.has_autoexec = source["has_autoexec"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConvarEntry {
	    name: string;
	    value: string;
	    raw_key?: string;
	    version: number;
	    source: string;
	    source_file?: string;
	    overridden_value?: string;
	    overridden_source?: string;
	    overridden_by_cfg: boolean;
	    vcfg_value?: string;
	    vcfg_source?: string;
	
	    static createFrom(source: any = {}) {
	        return new ConvarEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	        this.raw_key = source["raw_key"];
	        this.version = source["version"];
	        this.source = source["source"];
	        this.source_file = source["source_file"];
	        this.overridden_value = source["overridden_value"];
	        this.overridden_source = source["overridden_source"];
	        this.overridden_by_cfg = source["overridden_by_cfg"];
	        this.vcfg_value = source["vcfg_value"];
	        this.vcfg_source = source["vcfg_source"];
	    }
	}
	export class ConfigProfile {
	    convars: Record<string, ConvarEntry>;
	    bindings: Record<string, BindingEntry>;
	    analog_bindings: Record<string, AnalogBindingEntry>;
	    aliases: Record<string, AliasEntry>;
	    launch_options: ParsedLaunchOptions;
	    files_loaded: string[];
	    scanned_cfg_files: ScannedCFGFile[];
	    exec_issues: ExecIssue[];
	    autoexec_exists: boolean;
	    autoexec_in_launch_options: boolean;
	    autoexec_missing_launch: boolean;
	    autoexec_has_bom: boolean;
	    extra_slot_files: string[];
	    ignored_files: string[];
	    unbind_all_seen: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConfigProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.convars = this.convertValues(source["convars"], ConvarEntry, true);
	        this.bindings = this.convertValues(source["bindings"], BindingEntry, true);
	        this.analog_bindings = this.convertValues(source["analog_bindings"], AnalogBindingEntry, true);
	        this.aliases = this.convertValues(source["aliases"], AliasEntry, true);
	        this.launch_options = this.convertValues(source["launch_options"], ParsedLaunchOptions);
	        this.files_loaded = source["files_loaded"];
	        this.scanned_cfg_files = this.convertValues(source["scanned_cfg_files"], ScannedCFGFile);
	        this.exec_issues = this.convertValues(source["exec_issues"], ExecIssue);
	        this.autoexec_exists = source["autoexec_exists"];
	        this.autoexec_in_launch_options = source["autoexec_in_launch_options"];
	        this.autoexec_missing_launch = source["autoexec_missing_launch"];
	        this.autoexec_has_bom = source["autoexec_has_bom"];
	        this.extra_slot_files = source["extra_slot_files"];
	        this.ignored_files = source["ignored_files"];
	        this.unbind_all_seen = source["unbind_all_seen"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class DoctorCheckItem {
	    id: string;
	    category: string;
	    name: string;
	    status: string;
	    summary: string;
	    evidence: string[];
	    action_kind: string;
	    action_target: string;
	
	    static createFrom(source: any = {}) {
	        return new DoctorCheckItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.category = source["category"];
	        this.name = source["name"];
	        this.status = source["status"];
	        this.summary = source["summary"];
	        this.evidence = source["evidence"];
	        this.action_kind = source["action_kind"];
	        this.action_target = source["action_target"];
	    }
	}
	export class DoctorFinding {
	    id: string;
	    severity: string;
	    category?: string;
	    title: string;
	    detail: string;
	    evidence?: string[];
	    action_kind: string;
	    action_target: string;
	
	    static createFrom(source: any = {}) {
	        return new DoctorFinding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.severity = source["severity"];
	        this.category = source["category"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.evidence = source["evidence"];
	        this.action_kind = source["action_kind"];
	        this.action_target = source["action_target"];
	    }
	}
	export class DoctorFixReport {
	    fix_kind: string;
	    summary: string;
	    fixed_items: string[];
	    backup_paths: string[];
	    changes: logger.LogChange[];
	
	    static createFrom(source: any = {}) {
	        return new DoctorFixReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fix_kind = source["fix_kind"];
	        this.summary = source["summary"];
	        this.fixed_items = source["fixed_items"];
	        this.backup_paths = source["backup_paths"];
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DoctorReport {
	    warning_count: number;
	    suggestion_count: number;
	    passed_count: number;
	    healthy: boolean;
	    findings: DoctorFinding[];
	    checks: DoctorCheckItem[];
	    steam_cloud_status?: steam.SteamCloudStatus;
	
	    static createFrom(source: any = {}) {
	        return new DoctorReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.warning_count = source["warning_count"];
	        this.suggestion_count = source["suggestion_count"];
	        this.passed_count = source["passed_count"];
	        this.healthy = source["healthy"];
	        this.findings = this.convertValues(source["findings"], DoctorFinding);
	        this.checks = this.convertValues(source["checks"], DoctorCheckItem);
	        this.steam_cloud_status = this.convertValues(source["steam_cloud_status"], steam.SteamCloudStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class HandwrittenAliasConflict {
	    alias_name: string;
	    body: string;
	    source_file: string;
	    line: number;
	    raw: string;
	    position: string;
	    overrides: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HandwrittenAliasConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias_name = source["alias_name"];
	        this.body = source["body"];
	        this.source_file = source["source_file"];
	        this.line = source["line"];
	        this.raw = source["raw"];
	        this.position = source["position"];
	        this.overrides = source["overrides"];
	    }
	}
	export class HandwrittenBindConflict {
	    key: string;
	    raw_key: string;
	    kind: string;
	    action: string;
	    source_file: string;
	    line: number;
	    raw: string;
	    position: string;
	    overrides: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HandwrittenBindConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.raw_key = source["raw_key"];
	        this.kind = source["kind"];
	        this.action = source["action"];
	        this.source_file = source["source_file"];
	        this.line = source["line"];
	        this.raw = source["raw"];
	        this.position = source["position"];
	        this.overrides = source["overrides"];
	    }
	}
	
	
	
	
	export class ManagedConvarEntry {
	    name: string;
	    value: string;
	    line: number;
	
	    static createFrom(source: any = {}) {
	        return new ManagedConvarEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	        this.line = source["line"];
	    }
	}
	export class ManagedConvarsMutation {
	    updates: Record<string, string>;
	    remove_keys: string[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedConvarsMutation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.updates = source["updates"];
	        this.remove_keys = source["remove_keys"];
	    }
	}
	export class ManagedConvarsState {
	    autoexec_path: string;
	    autoexec_exists: boolean;
	    has_managed_block: boolean;
	    malformed_block: boolean;
	    autoexec_in_launch_options: boolean;
	    entries: ManagedConvarEntry[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedConvarsState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoexec_path = source["autoexec_path"];
	        this.autoexec_exists = source["autoexec_exists"];
	        this.has_managed_block = source["has_managed_block"];
	        this.malformed_block = source["malformed_block"];
	        this.autoexec_in_launch_options = source["autoexec_in_launch_options"];
	        this.entries = this.convertValues(source["entries"], ManagedConvarEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ManagedConvarsWriteReport {
	    autoexec_path: string;
	    backup_path?: string;
	    created: boolean;
	    entry_count: number;
	    removed_block: boolean;
	    entries: ManagedConvarEntry[];
	    changes: logger.LogChange[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedConvarsWriteReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoexec_path = source["autoexec_path"];
	        this.backup_path = source["backup_path"];
	        this.created = source["created"];
	        this.entry_count = source["entry_count"];
	        this.removed_block = source["removed_block"];
	        this.entries = this.convertValues(source["entries"], ManagedConvarEntry);
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ManagedKeybindEntry {
	    key: string;
	    raw_key: string;
	    action: string;
	    is_unbound: boolean;
	    line: number;
	
	    static createFrom(source: any = {}) {
	        return new ManagedKeybindEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.raw_key = source["raw_key"];
	        this.action = source["action"];
	        this.is_unbound = source["is_unbound"];
	        this.line = source["line"];
	    }
	}
	export class ManagedKeybindMutation {
	    mode: string;
	    key: string;
	    action: string;
	    previous_key: string;
	    unbind_previous_key: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ManagedKeybindMutation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.key = source["key"];
	        this.action = source["action"];
	        this.previous_key = source["previous_key"];
	        this.unbind_previous_key = source["unbind_previous_key"];
	    }
	}
	export class ManagedKeybindWriteReport {
	    autoexec_path: string;
	    backup_path?: string;
	    created: boolean;
	    entry_count: number;
	    removed_block: boolean;
	    entries: ManagedKeybindEntry[];
	    conflicts: HandwrittenBindConflict[];
	    changes: logger.LogChange[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedKeybindWriteReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoexec_path = source["autoexec_path"];
	        this.backup_path = source["backup_path"];
	        this.created = source["created"];
	        this.entry_count = source["entry_count"];
	        this.removed_block = source["removed_block"];
	        this.entries = this.convertValues(source["entries"], ManagedKeybindEntry);
	        this.conflicts = this.convertValues(source["conflicts"], HandwrittenBindConflict);
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ManagedKeybindsState {
	    autoexec_path: string;
	    autoexec_exists: boolean;
	    has_managed_block: boolean;
	    malformed_block: boolean;
	    autoexec_in_launch_options: boolean;
	    entries: ManagedKeybindEntry[];
	    conflicts: HandwrittenBindConflict[];
	    handwritten_binds: HandwrittenBindConflict[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedKeybindsState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoexec_path = source["autoexec_path"];
	        this.autoexec_exists = source["autoexec_exists"];
	        this.has_managed_block = source["has_managed_block"];
	        this.malformed_block = source["malformed_block"];
	        this.autoexec_in_launch_options = source["autoexec_in_launch_options"];
	        this.entries = this.convertValues(source["entries"], ManagedKeybindEntry);
	        this.conflicts = this.convertValues(source["conflicts"], HandwrittenBindConflict);
	        this.handwritten_binds = this.convertValues(source["handwritten_binds"], HandwrittenBindConflict);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ManagedScriptStateStep {
	    label: string;
	    commands: string[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedScriptStateStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.commands = source["commands"];
	    }
	}
	export class ManagedScript {
	    id: string;
	    title: string;
	    kind: string;
	    commands?: string[];
	    press_commands?: string[];
	    release_commands?: string[];
	    convar?: string;
	    values?: string[];
	    min?: string;
	    max?: string;
	    step?: string;
	    states?: ManagedScriptStateStep[];
	    entry_action: string;
	    generated_aliases: string[];
	    line: number;
	    raw_lines?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedScript(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.kind = source["kind"];
	        this.commands = source["commands"];
	        this.press_commands = source["press_commands"];
	        this.release_commands = source["release_commands"];
	        this.convar = source["convar"];
	        this.values = source["values"];
	        this.min = source["min"];
	        this.max = source["max"];
	        this.step = source["step"];
	        this.states = this.convertValues(source["states"], ManagedScriptStateStep);
	        this.entry_action = source["entry_action"];
	        this.generated_aliases = source["generated_aliases"];
	        this.line = source["line"];
	        this.raw_lines = source["raw_lines"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ManagedScriptDeleteRequest {
	    id: string;
	    remove_bound_keybinds: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ManagedScriptDeleteRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.remove_bound_keybinds = source["remove_bound_keybinds"];
	    }
	}
	export class ManagedScriptMutation {
	    script: ManagedScript;
	    previous_id?: string;
	    bind_key?: string;
	    unbind_old_key?: string;
	    allow_offline_restricted?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ManagedScriptMutation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.script = this.convertValues(source["script"], ManagedScript);
	        this.previous_id = source["previous_id"];
	        this.bind_key = source["bind_key"];
	        this.unbind_old_key = source["unbind_old_key"];
	        this.allow_offline_restricted = source["allow_offline_restricted"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ScriptDiagnostic {
	    code: string;
	    severity: string;
	    message: string;
	    field?: string;
	    details?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ScriptDiagnostic(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.severity = source["severity"];
	        this.message = source["message"];
	        this.field = source["field"];
	        this.details = source["details"];
	    }
	}
	export class ManagedScriptWriteReport {
	    autoexec_path: string;
	    backup_path?: string;
	    created: boolean;
	    script_count: number;
	    removed_block: boolean;
	    scripts: ManagedScript[];
	    conflicts: HandwrittenAliasConflict[];
	    diagnostics: ScriptDiagnostic[];
	    bound_keys_affected: string[];
	    changes: logger.LogChange[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedScriptWriteReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoexec_path = source["autoexec_path"];
	        this.backup_path = source["backup_path"];
	        this.created = source["created"];
	        this.script_count = source["script_count"];
	        this.removed_block = source["removed_block"];
	        this.scripts = this.convertValues(source["scripts"], ManagedScript);
	        this.conflicts = this.convertValues(source["conflicts"], HandwrittenAliasConflict);
	        this.diagnostics = this.convertValues(source["diagnostics"], ScriptDiagnostic);
	        this.bound_keys_affected = source["bound_keys_affected"];
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ManagedScriptsState {
	    autoexec_path: string;
	    autoexec_exists: boolean;
	    has_managed_block: boolean;
	    malformed_block: boolean;
	    autoexec_in_launch_options: boolean;
	    scripts: ManagedScript[];
	    conflicts: HandwrittenAliasConflict[];
	    handwritten_aliases: HandwrittenAliasConflict[];
	
	    static createFrom(source: any = {}) {
	        return new ManagedScriptsState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoexec_path = source["autoexec_path"];
	        this.autoexec_exists = source["autoexec_exists"];
	        this.has_managed_block = source["has_managed_block"];
	        this.malformed_block = source["malformed_block"];
	        this.autoexec_in_launch_options = source["autoexec_in_launch_options"];
	        this.scripts = this.convertValues(source["scripts"], ManagedScript);
	        this.conflicts = this.convertValues(source["conflicts"], HandwrittenAliasConflict);
	        this.handwritten_aliases = this.convertValues(source["handwritten_aliases"], HandwrittenAliasConflict);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	export class SemanticBindingDiff {
	    key: string;
	    raw_key: string;
	    status: string;
	    left_action: string;
	    right_action: string;
	    left_is_unbound: boolean;
	    right_is_unbound: boolean;
	    left_source: string;
	    right_source: string;
	    left_source_file?: string;
	    right_source_file?: string;
	    left_vcfg_action?: string;
	    right_vcfg_action?: string;
	    left_vcfg_source?: string;
	    right_vcfg_source?: string;
	    left_logic?: BindingLogic;
	    right_logic?: BindingLogic;
	    shared_autoexec_override: boolean;
	    underlying_vcfg_differs: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SemanticBindingDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.raw_key = source["raw_key"];
	        this.status = source["status"];
	        this.left_action = source["left_action"];
	        this.right_action = source["right_action"];
	        this.left_is_unbound = source["left_is_unbound"];
	        this.right_is_unbound = source["right_is_unbound"];
	        this.left_source = source["left_source"];
	        this.right_source = source["right_source"];
	        this.left_source_file = source["left_source_file"];
	        this.right_source_file = source["right_source_file"];
	        this.left_vcfg_action = source["left_vcfg_action"];
	        this.right_vcfg_action = source["right_vcfg_action"];
	        this.left_vcfg_source = source["left_vcfg_source"];
	        this.right_vcfg_source = source["right_vcfg_source"];
	        this.left_logic = this.convertValues(source["left_logic"], BindingLogic);
	        this.right_logic = this.convertValues(source["right_logic"], BindingLogic);
	        this.shared_autoexec_override = source["shared_autoexec_override"];
	        this.underlying_vcfg_differs = source["underlying_vcfg_differs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SemanticConvarDiff {
	    name: string;
	    status: string;
	    left_value: string;
	    right_value: string;
	    left_source: string;
	    right_source: string;
	    left_source_file?: string;
	    right_source_file?: string;
	    left_vcfg_value?: string;
	    right_vcfg_value?: string;
	    left_vcfg_source?: string;
	    right_vcfg_source?: string;
	    shared_autoexec_override: boolean;
	    underlying_vcfg_differs: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SemanticConvarDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.status = source["status"];
	        this.left_value = source["left_value"];
	        this.right_value = source["right_value"];
	        this.left_source = source["left_source"];
	        this.right_source = source["right_source"];
	        this.left_source_file = source["left_source_file"];
	        this.right_source_file = source["right_source_file"];
	        this.left_vcfg_value = source["left_vcfg_value"];
	        this.right_vcfg_value = source["right_vcfg_value"];
	        this.left_vcfg_source = source["left_vcfg_source"];
	        this.right_vcfg_source = source["right_vcfg_source"];
	        this.shared_autoexec_override = source["shared_autoexec_override"];
	        this.underlying_vcfg_differs = source["underlying_vcfg_differs"];
	    }
	}
	export class SemanticDiffSummary {
	    convar_total: number;
	    convar_changed: number;
	    convar_added: number;
	    convar_removed: number;
	    convar_modified: number;
	    convar_same: number;
	    binding_total: number;
	    binding_changed: number;
	    binding_added: number;
	    binding_removed: number;
	    binding_modified: number;
	    binding_same: number;
	    launch_option_total: number;
	    launch_option_changed: number;
	    shared_autoexec_overrides: number;
	    underlying_vcfg_diff_count: number;
	
	    static createFrom(source: any = {}) {
	        return new SemanticDiffSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.convar_total = source["convar_total"];
	        this.convar_changed = source["convar_changed"];
	        this.convar_added = source["convar_added"];
	        this.convar_removed = source["convar_removed"];
	        this.convar_modified = source["convar_modified"];
	        this.convar_same = source["convar_same"];
	        this.binding_total = source["binding_total"];
	        this.binding_changed = source["binding_changed"];
	        this.binding_added = source["binding_added"];
	        this.binding_removed = source["binding_removed"];
	        this.binding_modified = source["binding_modified"];
	        this.binding_same = source["binding_same"];
	        this.launch_option_total = source["launch_option_total"];
	        this.launch_option_changed = source["launch_option_changed"];
	        this.shared_autoexec_overrides = source["shared_autoexec_overrides"];
	        this.underlying_vcfg_diff_count = source["underlying_vcfg_diff_count"];
	    }
	}
	export class SemanticLaunchOptionDiff {
	    key: string;
	    kind: string;
	    status: string;
	    left_value: string;
	    right_value: string;
	
	    static createFrom(source: any = {}) {
	        return new SemanticLaunchOptionDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.kind = source["kind"];
	        this.status = source["status"];
	        this.left_value = source["left_value"];
	        this.right_value = source["right_value"];
	    }
	}
	export class SemanticDiffReport {
	    mode: string;
	    left_label: string;
	    right_label: string;
	    live_autoexec_exists: boolean;
	    autoexec_notice?: string;
	    left_launch_options_raw?: string;
	    right_launch_options_raw?: string;
	    left_aliases: Record<string, AliasEntry>;
	    right_aliases: Record<string, AliasEntry>;
	    convars: SemanticConvarDiff[];
	    bindings: SemanticBindingDiff[];
	    launch_options: SemanticLaunchOptionDiff[];
	    summary: SemanticDiffSummary;
	
	    static createFrom(source: any = {}) {
	        return new SemanticDiffReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.left_label = source["left_label"];
	        this.right_label = source["right_label"];
	        this.live_autoexec_exists = source["live_autoexec_exists"];
	        this.autoexec_notice = source["autoexec_notice"];
	        this.left_launch_options_raw = source["left_launch_options_raw"];
	        this.right_launch_options_raw = source["right_launch_options_raw"];
	        this.left_aliases = this.convertValues(source["left_aliases"], AliasEntry, true);
	        this.right_aliases = this.convertValues(source["right_aliases"], AliasEntry, true);
	        this.convars = this.convertValues(source["convars"], SemanticConvarDiff);
	        this.bindings = this.convertValues(source["bindings"], SemanticBindingDiff);
	        this.launch_options = this.convertValues(source["launch_options"], SemanticLaunchOptionDiff);
	        this.summary = this.convertValues(source["summary"], SemanticDiffSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace version {
	
	export class UpdateCheckResult {
	    current_version: string;
	    latest_version: string;
	    has_update: boolean;
	    release_url: string;
	    release_name: string;
	    published_at: string;
	    notes_summary: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateCheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current_version = source["current_version"];
	        this.latest_version = source["latest_version"];
	        this.has_update = source["has_update"];
	        this.release_url = source["release_url"];
	        this.release_name = source["release_name"];
	        this.published_at = source["published_at"];
	        this.notes_summary = source["notes_summary"];
	    }
	}

}

export namespace video {
	
	export class DisplayMode {
	    width: number;
	    height: number;
	    refresh_rate: number;
	    bits_per_pel: number;
	
	    static createFrom(source: any = {}) {
	        return new DisplayMode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.width = source["width"];
	        this.height = source["height"];
	        this.refresh_rate = source["refresh_rate"];
	        this.bits_per_pel = source["bits_per_pel"];
	    }
	}
	export class VideoConfigData {
	    file_path: string;
	    read_only: boolean;
	    settings: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new VideoConfigData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file_path = source["file_path"];
	        this.read_only = source["read_only"];
	        this.settings = source["settings"];
	    }
	}
	export class VideoPreset {
	    id: string;
	    name: string;
	    created_at: string;
	    is_default: boolean;
	    file_path: string;
	    settings: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new VideoPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.created_at = source["created_at"];
	        this.is_default = source["is_default"];
	        this.file_path = source["file_path"];
	        this.settings = source["settings"];
	    }
	}

}

export namespace viewmodel {
	
	export class Viewmodel {
	    fov: number;
	    offset_x: number;
	    offset_y: number;
	    offset_z: number;
	    presetpos: number;
	    left_handed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Viewmodel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fov = source["fov"];
	        this.offset_x = source["offset_x"];
	        this.offset_y = source["offset_y"];
	        this.offset_z = source["offset_z"];
	        this.presetpos = source["presetpos"];
	        this.left_handed = source["left_handed"];
	    }
	}
	export class LoadResult {
	    viewmodel: Viewmodel;
	    sources: Record<string, string>;
	    from_autoexec: boolean;
	    autoexec_found_keys: string[];
	
	    static createFrom(source: any = {}) {
	        return new LoadResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.viewmodel = this.convertValues(source["viewmodel"], Viewmodel);
	        this.sources = source["sources"];
	        this.from_autoexec = source["from_autoexec"];
	        this.autoexec_found_keys = source["autoexec_found_keys"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Preset {
	    id: string;
	    name: string;
	    category: string;
	    builtin: boolean;
	    viewmodel: Viewmodel;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Preset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.builtin = source["builtin"];
	        this.viewmodel = this.convertValues(source["viewmodel"], Viewmodel);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class WriteReport {
	    replaced_keys: string[];
	    appended_keys: string[];
	    commented_keys: string[];
	    changes: logger.LogChange[];
	
	    static createFrom(source: any = {}) {
	        return new WriteReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.replaced_keys = source["replaced_keys"];
	        this.appended_keys = source["appended_keys"];
	        this.commented_keys = source["commented_keys"];
	        this.changes = this.convertValues(source["changes"], logger.LogChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace webdav {
	
	export class ConfigView {
	    enabled: boolean;
	    endpoint_url: string;
	    remote_path: string;
	    username: string;
	    has_password: boolean;
	    allow_insecure_http: boolean;
	    last_sync_at: string;
	    last_sync_summary: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.endpoint_url = source["endpoint_url"];
	        this.remote_path = source["remote_path"];
	        this.username = source["username"];
	        this.has_password = source["has_password"];
	        this.allow_insecure_http = source["allow_insecure_http"];
	        this.last_sync_at = source["last_sync_at"];
	        this.last_sync_summary = source["last_sync_summary"];
	    }
	}
	export class ConnectionTestResult {
	    success: boolean;
	    status_code: number;
	    remote_path_exists: boolean;
	    latency_ms: number;
	    server?: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionTestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.status_code = source["status_code"];
	        this.remote_path_exists = source["remote_path_exists"];
	        this.latency_ms = source["latency_ms"];
	        this.server = source["server"];
	        this.message = source["message"];
	    }
	}
	export class SaveConfigRequest {
	    enabled: boolean;
	    endpoint_url: string;
	    remote_path: string;
	    username: string;
	    password?: string;
	    clear_password?: boolean;
	    allow_insecure_http: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SaveConfigRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.endpoint_url = source["endpoint_url"];
	        this.remote_path = source["remote_path"];
	        this.username = source["username"];
	        this.password = source["password"];
	        this.clear_password = source["clear_password"];
	        this.allow_insecure_http = source["allow_insecure_http"];
	    }
	}
	export class SyncConflict {
	    account_id: string;
	    snapshot_id: string;
	    local_created_at?: string;
	    remote_created_at?: string;
	    local_manifest_sha256: string;
	    remote_manifest_sha256: string;
	    action: string;
	    preserved_id?: string;
	    remote_file?: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.snapshot_id = source["snapshot_id"];
	        this.local_created_at = source["local_created_at"];
	        this.remote_created_at = source["remote_created_at"];
	        this.local_manifest_sha256 = source["local_manifest_sha256"];
	        this.remote_manifest_sha256 = source["remote_manifest_sha256"];
	        this.action = source["action"];
	        this.preserved_id = source["preserved_id"];
	        this.remote_file = source["remote_file"];
	        this.reason = source["reason"];
	    }
	}
	export class SyncItem {
	    account_id: string;
	    snapshot_id: string;
	    created_at?: string;
	    note?: string;
	    manifest_sha256?: string;
	    zip_size?: number;
	    total_files?: number;
	    remote_file?: string;
	    device_name?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account_id = source["account_id"];
	        this.snapshot_id = source["snapshot_id"];
	        this.created_at = source["created_at"];
	        this.note = source["note"];
	        this.manifest_sha256 = source["manifest_sha256"];
	        this.zip_size = source["zip_size"];
	        this.total_files = source["total_files"];
	        this.remote_file = source["remote_file"];
	        this.device_name = source["device_name"];
	    }
	}
	export class SyncPreview {
	    local_total: number;
	    remote_total: number;
	    to_upload: SyncItem[];
	    to_download: SyncItem[];
	    skipped_count: number;
	    conflicts: SyncConflict[];
	    checked_at: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.local_total = source["local_total"];
	        this.remote_total = source["remote_total"];
	        this.to_upload = this.convertValues(source["to_upload"], SyncItem);
	        this.to_download = this.convertValues(source["to_download"], SyncItem);
	        this.skipped_count = source["skipped_count"];
	        this.conflicts = this.convertValues(source["conflicts"], SyncConflict);
	        this.checked_at = source["checked_at"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SyncResult {
	    direction: string;
	    started_at: string;
	    completed_at: string;
	    uploaded: SyncItem[];
	    downloaded: SyncItem[];
	    skipped_count: number;
	    conflicts: SyncConflict[];
	    uploaded_bytes: number;
	    downloaded_bytes: number;
	    summary: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.direction = source["direction"];
	        this.started_at = source["started_at"];
	        this.completed_at = source["completed_at"];
	        this.uploaded = this.convertValues(source["uploaded"], SyncItem);
	        this.downloaded = this.convertValues(source["downloaded"], SyncItem);
	        this.skipped_count = source["skipped_count"];
	        this.conflicts = this.convertValues(source["conflicts"], SyncConflict);
	        this.uploaded_bytes = source["uploaded_bytes"];
	        this.downloaded_bytes = source["downloaded_bytes"];
	        this.summary = source["summary"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

