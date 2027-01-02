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

