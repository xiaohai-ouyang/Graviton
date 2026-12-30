export namespace appservice {
	
	export class AccountDisplay {
	    id: string;
	    email: string;
	    name: string;
	    isCurrent: boolean;
	    subscriptionTier: string;
	    remainingPercentage: number;
	    resetTime: string;
	    lastRefreshedAt: string;
	    lastSwitchedAt: string;
	    createdAt: string;
	    groups: storage.QuotaGroup[];
	    models: storage.ModelQuota[];
	    isForbidden: boolean;
	    errorMessage: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountDisplay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.email = source["email"];
	        this.name = source["name"];
	        this.isCurrent = source["isCurrent"];
	        this.subscriptionTier = source["subscriptionTier"];
	        this.remainingPercentage = source["remainingPercentage"];
	        this.resetTime = source["resetTime"];
	        this.lastRefreshedAt = source["lastRefreshedAt"];
	        this.lastSwitchedAt = source["lastSwitchedAt"];
	        this.createdAt = source["createdAt"];
	        this.groups = this.convertValues(source["groups"], storage.QuotaGroup);
	        this.models = this.convertValues(source["models"], storage.ModelQuota);
	        this.isForbidden = source["isForbidden"];
	        this.errorMessage = source["errorMessage"];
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
	export class ImportItemResult {
	    inputLabel: string;
	    success: boolean;
	    account?: AccountDisplay;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportItemResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputLabel = source["inputLabel"];
	        this.success = source["success"];
	        this.account = this.convertValues(source["account"], AccountDisplay);
	        this.error = source["error"];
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
	export class BatchImportResult {
	    total: number;
	    success: number;
	    failed: number;
	    results: ImportItemResult[];
	
	    static createFrom(source: any = {}) {
	        return new BatchImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.success = source["success"];
	        this.failed = source["failed"];
	        this.results = this.convertValues(source["results"], ImportItemResult);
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
	export class BatchRefreshResult {
	    accountId: string;
	    success: boolean;
	    errorMessage?: string;
	    account: AccountDisplay;
	
	    static createFrom(source: any = {}) {
	        return new BatchRefreshResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accountId = source["accountId"];
	        this.success = source["success"];
	        this.errorMessage = source["errorMessage"];
	        this.account = this.convertValues(source["account"], AccountDisplay);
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
	
	export class OAuthStartResult {
	    authUrl: string;
	    state: string;
	    redirectUri: string;
	
	    static createFrom(source: any = {}) {
	        return new OAuthStartResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authUrl = source["authUrl"];
	        this.state = source["state"];
	        this.redirectUri = source["redirectUri"];
	    }
	}

}

export namespace buildinfo {
	
	export class AppInfo {
	    version: string;
	    numericVersion: string;
	    channel: string;
	    commit: string;
	    buildTime: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.numericVersion = source["numericVersion"];
	        this.channel = source["channel"];
	        this.commit = source["commit"];
	        this.buildTime = source["buildTime"];
	    }
	}
	export class ChangelogChange {
	    type: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new ChangelogChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.text = source["text"];
	    }
	}
	export class ChangelogRelease {
	    version: string;
	    date: string;
	    channel: string;
	    title: string;
	    summary: string;
	    changes: ChangelogChange[];
	
	    static createFrom(source: any = {}) {
	        return new ChangelogRelease(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.date = source["date"];
	        this.channel = source["channel"];
	        this.title = source["title"];
	        this.summary = source["summary"];
	        this.changes = this.convertValues(source["changes"], ChangelogChange);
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

export namespace client {
	
	export class SwitchResult {
	    success: boolean;
	    hotSwitched: boolean;
	    clientRelaunched: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new SwitchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.hotSwitched = source["hotSwitched"];
	        this.clientRelaunched = source["clientRelaunched"];
	        this.message = source["message"];
	    }
	}

}

export namespace deepseek {
	
	export class AccountDisplay {
	    id: string;
	    name: string;
	    keyPreview: string;
	    createdAt: string;
	    balance: storage.DeepSeekBalanceSnapshot;
	
	    static createFrom(source: any = {}) {
	        return new AccountDisplay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.keyPreview = source["keyPreview"];
	        this.createdAt = source["createdAt"];
	        this.balance = this.convertValues(source["balance"], storage.DeepSeekBalanceSnapshot);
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
	export class BatchRefreshResult {
	    accountId: string;
	    label: string;
	    success: boolean;
	    account?: AccountDisplay;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new BatchRefreshResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accountId = source["accountId"];
	        this.label = source["label"];
	        this.success = source["success"];
	        this.account = this.convertValues(source["account"], AccountDisplay);
	        this.error = source["error"];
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

export namespace envmgr {
	
	export class AIConfig {
	    enabled: boolean;
	    baseUrl: string;
	    apiKey: string;
	    model: string;
	
	    static createFrom(source: any = {}) {
	        return new AIConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.baseUrl = source["baseUrl"];
	        this.apiKey = source["apiKey"];
	        this.model = source["model"];
	    }
	}
	export class LogEntry {
	    projectId: string;
	    commandId: string;
	    stream: string;
	    line: string;
	    timestamp: string;
	
	    static createFrom(source: any = {}) {
	        return new LogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.commandId = source["commandId"];
	        this.stream = source["stream"];
	        this.line = source["line"];
	        this.timestamp = source["timestamp"];
	    }
	}
	export class PortConflictItem {
	    port: number;
	    suggestedPort?: number;
	    occupant?: PortOccupant;
	
	    static createFrom(source: any = {}) {
	        return new PortConflictItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.suggestedPort = source["suggestedPort"];
	        this.occupant = this.convertValues(source["occupant"], PortOccupant);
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
	export class PortOccupant {
	    port: number;
	    address: string;
	    pid: number;
	    processName: string;
	    isManaged: boolean;
	    projectId?: string;
	    projectName?: string;
	    commandId?: string;
	    commandName?: string;
	
	    static createFrom(source: any = {}) {
	        return new PortOccupant(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.address = source["address"];
	        this.pid = source["pid"];
	        this.processName = source["processName"];
	        this.isManaged = source["isManaged"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.commandId = source["commandId"];
	        this.commandName = source["commandName"];
	    }
	}
	export class PortConflictCheck {
	    hasConflict: boolean;
	    port?: number;
	    suggestedPort?: number;
	    occupant?: PortOccupant;
	    conflicts?: PortConflictItem[];
	    isMultiPort?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PortConflictCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasConflict = source["hasConflict"];
	        this.port = source["port"];
	        this.suggestedPort = source["suggestedPort"];
	        this.occupant = this.convertValues(source["occupant"], PortOccupant);
	        this.conflicts = this.convertValues(source["conflicts"], PortConflictItem);
	        this.isMultiPort = source["isMultiPort"];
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
	
	
	export class ProjectPortEntry {
	    port: number;
	    state: string;
	    url?: string;
	    scheme?: string;
	    projectId: string;
	    projectName: string;
	    commandId: string;
	    commandName: string;
	    cwd?: string;
	    pid?: number;
	    processName?: string;
	    overridePort?: number;
	    expectedPort?: number;
	    staticClash: boolean;
	    externalClash?: PortOccupant;
	
	    static createFrom(source: any = {}) {
	        return new ProjectPortEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.state = source["state"];
	        this.url = source["url"];
	        this.scheme = source["scheme"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.commandId = source["commandId"];
	        this.commandName = source["commandName"];
	        this.cwd = source["cwd"];
	        this.pid = source["pid"];
	        this.processName = source["processName"];
	        this.overridePort = source["overridePort"];
	        this.expectedPort = source["expectedPort"];
	        this.staticClash = source["staticClash"];
	        this.externalClash = this.convertValues(source["externalClash"], PortOccupant);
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
	export class PortOverviewSnapshot {
	    entries: ProjectPortEntry[];
	    conflictCount: number;
	    runningCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PortOverviewSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = this.convertValues(source["entries"], ProjectPortEntry);
	        this.conflictCount = source["conflictCount"];
	        this.runningCount = source["runningCount"];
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
	
	export class ShellAvailability {
	    shell: string;
	    label: string;
	    available: boolean;
	    path: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new ShellAvailability(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shell = source["shell"];
	        this.label = source["label"];
	        this.available = source["available"];
	        this.path = source["path"];
	        this.detail = source["detail"];
	    }
	}
	export class ShellConfig {
	    defaultShell: string;
	    gitBashPath: string;
	
	    static createFrom(source: any = {}) {
	        return new ShellConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.defaultShell = source["defaultShell"];
	        this.gitBashPath = source["gitBashPath"];
	    }
	}
	export class ShellEnvironmentInfo {
	    config: ShellConfig;
	    shells: ShellAvailability[];
	
	    static createFrom(source: any = {}) {
	        return new ShellEnvironmentInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], ShellConfig);
	        this.shells = this.convertValues(source["shells"], ShellAvailability);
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

export namespace main {
	
	export class WidgetConnection {
	    port: number;
	    token: string;
	    x: number;
	    y: number;
	    hasPos: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WidgetConnection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.token = source["token"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.hasPos = source["hasPos"];
	    }
	}
	export class WindowColors {
	    background: string;
	    foreground: string;
	
	    static createFrom(source: any = {}) {
	        return new WindowColors(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.background = source["background"];
	        this.foreground = source["foreground"];
	    }
	}

}

export namespace minimax {
	
	export class AccountDisplay {
	    id: string;
	    name: string;
	    keyPreview: string;
	    region: string;
	    createdAt: string;
	    quota: storage.MiniMaxQuotaSnapshot;
	
	    static createFrom(source: any = {}) {
	        return new AccountDisplay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.keyPreview = source["keyPreview"];
	        this.region = source["region"];
	        this.createdAt = source["createdAt"];
	        this.quota = this.convertValues(source["quota"], storage.MiniMaxQuotaSnapshot);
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
	export class BatchRefreshResult {
	    accountId: string;
	    label: string;
	    success: boolean;
	    account?: AccountDisplay;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new BatchRefreshResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accountId = source["accountId"];
	        this.label = source["label"];
	        this.success = source["success"];
	        this.account = this.convertValues(source["account"], AccountDisplay);
	        this.error = source["error"];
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

export namespace qianwen {
	
	export class AccountDisplay {
	    id: string;
	    userId?: string;
	    aliyunId?: string;
	    email?: string;
	    name: string;
	    tokenExpiresAt?: string;
	    createdAt: string;
	    quota: storage.QianwenQuotaSnapshot;
	
	    static createFrom(source: any = {}) {
	        return new AccountDisplay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.userId = source["userId"];
	        this.aliyunId = source["aliyunId"];
	        this.email = source["email"];
	        this.name = source["name"];
	        this.tokenExpiresAt = source["tokenExpiresAt"];
	        this.createdAt = source["createdAt"];
	        this.quota = this.convertValues(source["quota"], storage.QianwenQuotaSnapshot);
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
	export class AuthStartResponse {
	    sessionId: string;
	    verificationUrl: string;
	    deviceCode: string;
	    expiresIn: number;
	    interval: number;
	
	    static createFrom(source: any = {}) {
	        return new AuthStartResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.verificationUrl = source["verificationUrl"];
	        this.deviceCode = source["deviceCode"];
	        this.expiresIn = source["expiresIn"];
	        this.interval = source["interval"];
	    }
	}
	export class BatchRefreshResult {
	    accountId: string;
	    label: string;
	    success: boolean;
	    account?: AccountDisplay;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new BatchRefreshResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accountId = source["accountId"];
	        this.label = source["label"];
	        this.success = source["success"];
	        this.account = this.convertValues(source["account"], AccountDisplay);
	        this.error = source["error"];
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

export namespace storage {
	
	export class DeepSeekBalanceInfo {
	    currency: string;
	    totalBalance: string;
	    grantedBalance: string;
	    toppedUpBalance: string;
	
	    static createFrom(source: any = {}) {
	        return new DeepSeekBalanceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.currency = source["currency"];
	        this.totalBalance = source["totalBalance"];
	        this.grantedBalance = source["grantedBalance"];
	        this.toppedUpBalance = source["toppedUpBalance"];
	    }
	}
	export class DeepSeekBalanceSnapshot {
	    isAvailable: boolean;
	    balanceInfos: DeepSeekBalanceInfo[];
	    authInvalid: boolean;
	    lastRefreshedAt: string;
	    errorMessage?: string;
	
	    static createFrom(source: any = {}) {
	        return new DeepSeekBalanceSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.isAvailable = source["isAvailable"];
	        this.balanceInfos = this.convertValues(source["balanceInfos"], DeepSeekBalanceInfo);
	        this.authInvalid = source["authInvalid"];
	        this.lastRefreshedAt = source["lastRefreshedAt"];
	        this.errorMessage = source["errorMessage"];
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
	export class MiniMaxQuotaWindow {
	    totalCount: number;
	    usedCount: number;
	    remainingCount: number;
	    remainingPercent: number;
	    hasCounts: boolean;
	    status?: number;
	    resetAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new MiniMaxQuotaWindow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalCount = source["totalCount"];
	        this.usedCount = source["usedCount"];
	        this.remainingCount = source["remainingCount"];
	        this.remainingPercent = source["remainingPercent"];
	        this.hasCounts = source["hasCounts"];
	        this.status = source["status"];
	        this.resetAt = source["resetAt"];
	    }
	}
	export class MiniMaxQuotaSnapshot {
	    modelName?: string;
	    interval: MiniMaxQuotaWindow;
	    weekly: MiniMaxQuotaWindow;
	    weeklyBoostPermille?: number;
	    notInPlan: boolean;
	    authInvalid: boolean;
	    notSubscribed: boolean;
	    lastRefreshedAt: string;
	    errorMessage?: string;
	
	    static createFrom(source: any = {}) {
	        return new MiniMaxQuotaSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.modelName = source["modelName"];
	        this.interval = this.convertValues(source["interval"], MiniMaxQuotaWindow);
	        this.weekly = this.convertValues(source["weekly"], MiniMaxQuotaWindow);
	        this.weeklyBoostPermille = source["weeklyBoostPermille"];
	        this.notInPlan = source["notInPlan"];
	        this.authInvalid = source["authInvalid"];
	        this.notSubscribed = source["notSubscribed"];
	        this.lastRefreshedAt = source["lastRefreshedAt"];
	        this.errorMessage = source["errorMessage"];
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
	
	export class ModelQuota {
	    name: string;
	    displayName?: string;
	    percentage: number;
	    resetTime?: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelQuota(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.percentage = source["percentage"];
	        this.resetTime = source["resetTime"];
	    }
	}
	export class ProjectCommand {
	    id: string;
	    name: string;
	    command: string;
	    cwd: string;
	    shell?: string;
	    category: string;
	    pinned: boolean;
	    source: string;
	    subProject?: string;
	    expectedPort?: number;
	    expectedPorts?: number[];
	
	    static createFrom(source: any = {}) {
	        return new ProjectCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.cwd = source["cwd"];
	        this.shell = source["shell"];
	        this.category = source["category"];
	        this.pinned = source["pinned"];
	        this.source = source["source"];
	        this.subProject = source["subProject"];
	        this.expectedPort = source["expectedPort"];
	        this.expectedPorts = source["expectedPorts"];
	    }
	}
	export class ProjectRecord {
	    id: string;
	    name: string;
	    path: string;
	    techStack: string[];
	    commands: ProjectCommand[];
	    pinned: boolean;
	    aiAnalyzed: boolean;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ProjectRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.techStack = source["techStack"];
	        this.commands = this.convertValues(source["commands"], ProjectCommand);
	        this.pinned = source["pinned"];
	        this.aiAnalyzed = source["aiAnalyzed"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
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
	export class QianwenUsageCycle {
	    cycle: string;
	    label: string;
	    usedPercentage: number;
	    remainingPercentage: number;
	    resetTime?: string;
	    totalQuota?: number;
	
	    static createFrom(source: any = {}) {
	        return new QianwenUsageCycle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cycle = source["cycle"];
	        this.label = source["label"];
	        this.usedPercentage = source["usedPercentage"];
	        this.remainingPercentage = source["remainingPercentage"];
	        this.resetTime = source["resetTime"];
	        this.totalQuota = source["totalQuota"];
	    }
	}
	export class QianwenPersonalPlan {
	    status: string;
	    specCode?: string;
	    planName?: string;
	    instanceCode?: string;
	    startTime?: string;
	    endTime?: string;
	    remainingDays: number;
	    autoRenew: boolean;
	    cycles: QianwenUsageCycle[];
	
	    static createFrom(source: any = {}) {
	        return new QianwenPersonalPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.specCode = source["specCode"];
	        this.planName = source["planName"];
	        this.instanceCode = source["instanceCode"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.remainingDays = source["remainingDays"];
	        this.autoRenew = source["autoRenew"];
	        this.cycles = this.convertValues(source["cycles"], QianwenUsageCycle);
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
	export class QianwenTeamSeatGroup {
	    specType: string;
	    seats: number;
	    assigned: number;
	    totalCredits: number;
	    remainingCredits: number;
	    usedPercentage: number;
	    remainingPercentage: number;
	    nextResetTime?: string;
	
	    static createFrom(source: any = {}) {
	        return new QianwenTeamSeatGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.specType = source["specType"];
	        this.seats = source["seats"];
	        this.assigned = source["assigned"];
	        this.totalCredits = source["totalCredits"];
	        this.remainingCredits = source["remainingCredits"];
	        this.usedPercentage = source["usedPercentage"];
	        this.remainingPercentage = source["remainingPercentage"];
	        this.nextResetTime = source["nextResetTime"];
	    }
	}
	export class QianwenTeamPlan {
	    status: string;
	    planName?: string;
	    instanceId?: string;
	    startTime?: string;
	    endTime?: string;
	    remainingDays: number;
	    autoRenew?: boolean;
	    totalCredits: number;
	    remainingCredits: number;
	    usedPercentage: number;
	    remainingPercentage: number;
	    resetTime?: string;
	    addonRemaining: number;
	    seatGroups: QianwenTeamSeatGroup[];
	
	    static createFrom(source: any = {}) {
	        return new QianwenTeamPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.planName = source["planName"];
	        this.instanceId = source["instanceId"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.remainingDays = source["remainingDays"];
	        this.autoRenew = source["autoRenew"];
	        this.totalCredits = source["totalCredits"];
	        this.remainingCredits = source["remainingCredits"];
	        this.usedPercentage = source["usedPercentage"];
	        this.remainingPercentage = source["remainingPercentage"];
	        this.resetTime = source["resetTime"];
	        this.addonRemaining = source["addonRemaining"];
	        this.seatGroups = this.convertValues(source["seatGroups"], QianwenTeamSeatGroup);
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
	export class QianwenQuotaSnapshot {
	    hasSubscription: boolean;
	    authExpired: boolean;
	    lastRefreshedAt: string;
	    errorMessage?: string;
	    personal?: QianwenPersonalPlan;
	    team?: QianwenTeamPlan;
	
	    static createFrom(source: any = {}) {
	        return new QianwenQuotaSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasSubscription = source["hasSubscription"];
	        this.authExpired = source["authExpired"];
	        this.lastRefreshedAt = source["lastRefreshedAt"];
	        this.errorMessage = source["errorMessage"];
	        this.personal = this.convertValues(source["personal"], QianwenPersonalPlan);
	        this.team = this.convertValues(source["team"], QianwenTeamPlan);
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
	
	
	
	export class QuotaBucket {
	    bucketId: string;
	    window: string;
	    remainingFraction: number;
	    resetTime: string;
	    displayName?: string;
	    description?: string;
	
	    static createFrom(source: any = {}) {
	        return new QuotaBucket(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bucketId = source["bucketId"];
	        this.window = source["window"];
	        this.remainingFraction = source["remainingFraction"];
	        this.resetTime = source["resetTime"];
	        this.displayName = source["displayName"];
	        this.description = source["description"];
	    }
	}
	export class QuotaGroup {
	    displayName: string;
	    description?: string;
	    buckets: QuotaBucket[];
	
	    static createFrom(source: any = {}) {
	        return new QuotaGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.displayName = source["displayName"];
	        this.description = source["description"];
	        this.buckets = this.convertValues(source["buckets"], QuotaBucket);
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
	export class QuotaRefreshSettings {
	    enabled: boolean;
	    currentMinutes: number;
	    otherMinutes: number;
	    qianwenMinutes: number;
	    deepSeekMinutes: number;
	    miniMaxMinutes: number;
	
	    static createFrom(source: any = {}) {
	        return new QuotaRefreshSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.currentMinutes = source["currentMinutes"];
	        this.otherMinutes = source["otherMinutes"];
	        this.qianwenMinutes = source["qianwenMinutes"];
	        this.deepSeekMinutes = source["deepSeekMinutes"];
	        this.miniMaxMinutes = source["miniMaxMinutes"];
	    }
	}
	export class TelecomAllowance {
	    kind: string;
	    name: string;
	    category: string;
	    total?: number;
	    used?: number;
	    remaining?: number;
	    unit: string;
	    validUntil?: string;
	
	    static createFrom(source: any = {}) {
	        return new TelecomAllowance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.total = source["total"];
	        this.used = source["used"];
	        this.remaining = source["remaining"];
	        this.unit = source["unit"];
	        this.validUntil = source["validUntil"];
	    }
	}
	export class TelecomBillSummary {
	    cashBalance?: number;
	    monthlySpend?: number;
	    monthlyPayment?: number;
	
	    static createFrom(source: any = {}) {
	        return new TelecomBillSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cashBalance = source["cashBalance"];
	        this.monthlySpend = source["monthlySpend"];
	        this.monthlyPayment = source["monthlyPayment"];
	    }
	}
	export class TelecomResourceSummary {
	    allowances: TelecomAllowance[];
	    rolloverRemainingGiB?: number;
	
	    static createFrom(source: any = {}) {
	        return new TelecomResourceSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.allowances = this.convertValues(source["allowances"], TelecomAllowance);
	        this.rolloverRemainingGiB = source["rolloverRemainingGiB"];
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
	export class TelecomUsageSnapshot {
	    packageName?: string;
	    dataRemainingGiB?: number;
	    dataTotalGiB?: number;
	    dataUsedGiB?: number;
	    voiceRemaining?: number;
	    voiceTotal?: number;
	    voiceUsed?: number;
	    balanceCNY?: number;
	    activatedOn?: string;
	    customerStars?: number;
	    bill?: TelecomBillSummary;
	    resources?: TelecomResourceSummary;
	    unavailable?: string[];
	    authInvalid: boolean;
	    lastRefreshedAt?: string;
	    errorMessage?: string;
	
	    static createFrom(source: any = {}) {
	        return new TelecomUsageSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageName = source["packageName"];
	        this.dataRemainingGiB = source["dataRemainingGiB"];
	        this.dataTotalGiB = source["dataTotalGiB"];
	        this.dataUsedGiB = source["dataUsedGiB"];
	        this.voiceRemaining = source["voiceRemaining"];
	        this.voiceTotal = source["voiceTotal"];
	        this.voiceUsed = source["voiceUsed"];
	        this.balanceCNY = source["balanceCNY"];
	        this.activatedOn = source["activatedOn"];
	        this.customerStars = source["customerStars"];
	        this.bill = this.convertValues(source["bill"], TelecomBillSummary);
	        this.resources = this.convertValues(source["resources"], TelecomResourceSummary);
	        this.unavailable = source["unavailable"];
	        this.authInvalid = source["authInvalid"];
	        this.lastRefreshedAt = source["lastRefreshedAt"];
	        this.errorMessage = source["errorMessage"];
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

export namespace telecom {
	
	export class AccountDisplay {
	    id: string;
	    carrier: string;
	    name: string;
	    phone: string;
	    phoneMasked: string;
	    createdAt: string;
	    usage: storage.TelecomUsageSnapshot;
	
	    static createFrom(source: any = {}) {
	        return new AccountDisplay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.carrier = source["carrier"];
	        this.name = source["name"];
	        this.phone = source["phone"];
	        this.phoneMasked = source["phoneMasked"];
	        this.createdAt = source["createdAt"];
	        this.usage = this.convertValues(source["usage"], storage.TelecomUsageSnapshot);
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
	export class BatchRefreshResult {
	    accountId: string;
	    carrier: string;
	    label: string;
	    success: boolean;
	    account?: AccountDisplay;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new BatchRefreshResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accountId = source["accountId"];
	        this.carrier = source["carrier"];
	        this.label = source["label"];
	        this.success = source["success"];
	        this.account = this.convertValues(source["account"], AccountDisplay);
	        this.error = source["error"];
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
	export class CarrierInfo {
	    id: string;
	    name: string;
	    shortName: string;
	    supported: boolean;
	    authType: string;
	    description: string;
	
	    static createFrom(source: any = {}) {
	        return new CarrierInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.shortName = source["shortName"];
	        this.supported = source["supported"];
	        this.authType = source["authType"];
	        this.description = source["description"];
	    }
	}
	export class SMSCaptcha {
	    id: string;
	    image: string;
	
	    static createFrom(source: any = {}) {
	        return new SMSCaptcha(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.image = source["image"];
	    }
	}
	export class SMSPuzzle {
	    id: string;
	    background: string;
	    piece: string;
	
	    static createFrom(source: any = {}) {
	        return new SMSPuzzle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.background = source["background"];
	        this.piece = source["piece"];
	    }
	}
	export class SMSRequestResult {
	    carrier: string;
	    phoneMasked: string;
	    cooldownSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new SMSRequestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.carrier = source["carrier"];
	        this.phoneMasked = source["phoneMasked"];
	        this.cooldownSeconds = source["cooldownSeconds"];
	    }
	}
	export class SliderPoint {
	    position: number;
	    x: number;
	    y: number;
	    timeMs: number;
	
	    static createFrom(source: any = {}) {
	        return new SliderPoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position = source["position"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.timeMs = source["timeMs"];
	    }
	}

}

export namespace updater {
	
	export class UpdateState {
	    status: string;
	    currentVersion: string;
	    channel: string;
	    installMode: string;
	    latestVersion?: string;
	    releaseTitle?: string;
	    releaseNotes?: string;
	    releaseUrl?: string;
	    publishedAt?: string;
	    assetName?: string;
	    downloadedBytes: number;
	    totalBytes: number;
	    progress: number;
	    errorMessage?: string;
	    checkedAt?: string;
	    pendingRestart: boolean;
	    busyReasons?: string[];
	    autoCheckEnabled: boolean;
	    mirrorUrl: string;
	    skippedVersion?: string;
	    updatedFromVersion?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.currentVersion = source["currentVersion"];
	        this.channel = source["channel"];
	        this.installMode = source["installMode"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseTitle = source["releaseTitle"];
	        this.releaseNotes = source["releaseNotes"];
	        this.releaseUrl = source["releaseUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.assetName = source["assetName"];
	        this.downloadedBytes = source["downloadedBytes"];
	        this.totalBytes = source["totalBytes"];
	        this.progress = source["progress"];
	        this.errorMessage = source["errorMessage"];
	        this.checkedAt = source["checkedAt"];
	        this.pendingRestart = source["pendingRestart"];
	        this.busyReasons = source["busyReasons"];
	        this.autoCheckEnabled = source["autoCheckEnabled"];
	        this.mirrorUrl = source["mirrorUrl"];
	        this.skippedVersion = source["skippedVersion"];
	        this.updatedFromVersion = source["updatedFromVersion"];
	    }
	}

}

export namespace widget {
	
	export class WindowBounds {
	    x: number;
	    y: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new WindowBounds(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class WorkArea {
	    left: number;
	    top: number;
	    right: number;
	    bottom: number;
	
	    static createFrom(source: any = {}) {
	        return new WorkArea(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.left = source["left"];
	        this.top = source["top"];
	        this.right = source["right"];
	        this.bottom = source["bottom"];
	    }
	}

}

