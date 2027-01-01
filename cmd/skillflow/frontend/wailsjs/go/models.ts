export namespace app {
	
	export class AdoptHookItem {
	    agentName: string;
	    signature: string;
	    name?: string;
	    category?: string;
	
	    static createFrom(source: any = {}) {
	        return new AdoptHookItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.signature = source["signature"];
	        this.name = source["name"];
	        this.category = source["category"];
	    }
	}
	export class AdoptPersonaCommand {
	    platform: string;
	    localPath: string;
	    name?: string;
	    slug?: string;
	
	    static createFrom(source: any = {}) {
	        return new AdoptPersonaCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.platform = source["platform"];
	        this.localPath = source["localPath"];
	        this.name = source["name"];
	        this.slug = source["slug"];
	    }
	}
	export class AdoptResult {
	    imported: number;
	    skipped: number;
	    hookIds?: string[];
	    errors?: string[];
	
	    static createFrom(source: any = {}) {
	        return new AdoptResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.skipped = source["skipped"];
	        this.hookIds = source["hookIds"];
	        this.errors = source["errors"];
	    }
	}
	export class AgentHooksPreview {
	    agentName: string;
	    hooksConfigPath: string;
	    fileExists: boolean;
	    supportsHooks: boolean;
	    maturity: string;
	    parseError?: string;
	    hooks: domain.ObservedNativeHook[];
	
	    static createFrom(source: any = {}) {
	        return new AgentHooksPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.hooksConfigPath = source["hooksConfigPath"];
	        this.fileExists = source["fileExists"];
	        this.supportsHooks = source["supportsHooks"];
	        this.maturity = source["maturity"];
	        this.parseError = source["parseError"];
	        this.hooks = this.convertValues(source["hooks"], domain.ObservedNativeHook);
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
	export class ObservedKeyInfo {
	    key: string;
	    likelySecret: boolean;
	    hasValue: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ObservedKeyInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.likelySecret = source["likelySecret"];
	        this.hasValue = source["hasValue"];
	    }
	}
	export class AgentMCPServerView {
	    name: string;
	    transport: string;
	    command?: string;
	    args?: string[];
	    url?: string;
	    enabled: boolean;
	    envKeys?: ObservedKeyInfo[];
	    headerKeys?: ObservedKeyInfo[];
	    managed: boolean;
	    inLibrary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentMCPServerView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.url = source["url"];
	        this.enabled = source["enabled"];
	        this.envKeys = this.convertValues(source["envKeys"], ObservedKeyInfo);
	        this.headerKeys = this.convertValues(source["headerKeys"], ObservedKeyInfo);
	        this.managed = source["managed"];
	        this.inLibrary = source["inLibrary"];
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
	export class AgentMCPPreview {
	    agentName: string;
	    mcpConfigPath: string;
	    fileExists: boolean;
	    servers: AgentMCPServerView[];
	    parseError?: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentMCPPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.mcpConfigPath = source["mcpConfigPath"];
	        this.fileExists = source["fileExists"];
	        this.servers = this.convertValues(source["servers"], AgentMCPServerView);
	        this.parseError = source["parseError"];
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
	
	export class AgentSubagentEntry {
	    name: string;
	    displayName?: string;
	    description?: string;
	    emoji?: string;
	    vibe?: string;
	    filePath: string;
	    content: string;
	    inLibrary: boolean;
	    importable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentSubagentEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.description = source["description"];
	        this.emoji = source["emoji"];
	        this.vibe = source["vibe"];
	        this.filePath = source["filePath"];
	        this.content = source["content"];
	        this.inLibrary = source["inLibrary"];
	        this.importable = source["importable"];
	    }
	}
	export class AgentSubagentsPreview {
	    agentName: string;
	    agentsDir: string;
	    dirExists: boolean;
	    subagents: AgentSubagentEntry[];
	
	    static createFrom(source: any = {}) {
	        return new AgentSubagentsPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.agentsDir = source["agentsDir"];
	        this.dirExists = source["dirExists"];
	        this.subagents = this.convertValues(source["subagents"], AgentSubagentEntry);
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
	export class BindPersonaCommand {
	    personaId: string;
	    localPath: string;
	
	    static createFrom(source: any = {}) {
	        return new BindPersonaCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.personaId = source["personaId"];
	        this.localPath = source["localPath"];
	    }
	}
	export class CloudConfig {
	    provider: string;
	    enabled: boolean;
	    bucketName: string;
	    remotePath: string;
	    credentials: Record<string, string>;
	    syncIntervalMinutes: number;
	
	    static createFrom(source: any = {}) {
	        return new CloudConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.provider = source["provider"];
	        this.enabled = source["enabled"];
	        this.bucketName = source["bucketName"];
	        this.remotePath = source["remotePath"];
	        this.credentials = source["credentials"];
	        this.syncIntervalMinutes = source["syncIntervalMinutes"];
	    }
	}
	export class CloudProviderConfig {
	    bucketName: string;
	    remotePath: string;
	    credentials: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new CloudProviderConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bucketName = source["bucketName"];
	        this.remotePath = source["remotePath"];
	        this.credentials = source["credentials"];
	    }
	}
	export class HookDetail {
	    hook: domain.Hook;
	    scripts: string[];
	    hookDir: string;
	    hasSecrets: boolean;
	    vaultLocked: boolean;
	    secretEnv?: Record<string, string>;
	    secretHeaders?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new HookDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hook = this.convertValues(source["hook"], domain.Hook);
	        this.scripts = source["scripts"];
	        this.hookDir = source["hookDir"];
	        this.hasSecrets = source["hasSecrets"];
	        this.vaultLocked = source["vaultLocked"];
	        this.secretEnv = source["secretEnv"];
	        this.secretHeaders = source["secretHeaders"];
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
	export class HookSummary {
	    id: string;
	    name: string;
	    description?: string;
	    category: string;
	    enabled: boolean;
	    event: string;
	    handlerType: string;
	    capabilities?: string[];
	    pattern?: string;
	    hasSecrets: boolean;
	    secretEnvKeys?: string[];
	    secretHeaderKeys?: string[];
	    scriptCount: number;
	    logicalKey?: string;
	    sourceRepoUrl?: string;
	    tags?: string[];
	    selectedAgents?: string[];
	    pushedAgents?: string[];
	    updatedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new HookSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.enabled = source["enabled"];
	        this.event = source["event"];
	        this.handlerType = source["handlerType"];
	        this.capabilities = source["capabilities"];
	        this.pattern = source["pattern"];
	        this.hasSecrets = source["hasSecrets"];
	        this.secretEnvKeys = source["secretEnvKeys"];
	        this.secretHeaderKeys = source["secretHeaderKeys"];
	        this.scriptCount = source["scriptCount"];
	        this.logicalKey = source["logicalKey"];
	        this.sourceRepoUrl = source["sourceRepoUrl"];
	        this.tags = source["tags"];
	        this.selectedAgents = source["selectedAgents"];
	        this.pushedAgents = source["pushedAgents"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class ImportFilesResult {
	    imported: number;
	    updated: number;
	    skipped: number;
	    names?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportFilesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.updated = source["updated"];
	        this.skipped = source["skipped"];
	        this.names = source["names"];
	    }
	}
	export class ImportFromAgentItem {
	    agentName: string;
	    serverName: string;
	    targetName?: string;
	    secretEnvKeys?: string[];
	    secretHeaderKeys?: string[];
	    adoptAsManaged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportFromAgentItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.serverName = source["serverName"];
	        this.targetName = source["targetName"];
	        this.secretEnvKeys = source["secretEnvKeys"];
	        this.secretHeaderKeys = source["secretHeaderKeys"];
	        this.adoptAsManaged = source["adoptAsManaged"];
	    }
	}
	export class ImportFromAgentCommand {
	    items: ImportFromAgentItem[];
	    overwrite: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportFromAgentCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], ImportFromAgentItem);
	        this.overwrite = source["overwrite"];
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
	
	export class ImportPrompt {
	    name: string;
	    description?: string;
	    category: string;
	    content: string;
	    imageURLs?: string[];
	    webLinks?: domain.PromptLink[];
	
	    static createFrom(source: any = {}) {
	        return new ImportPrompt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.content = source["content"];
	        this.imageURLs = source["imageURLs"];
	        this.webLinks = this.convertValues(source["webLinks"], domain.PromptLink);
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
	export class ImportResult {
	    imported: number;
	    skipped: number;
	    names?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.skipped = source["skipped"];
	        this.names = source["names"];
	    }
	}
	export class KeyMetaSummary {
	    key: string;
	    secret: boolean;
	    configured: boolean;
	    valuePreview?: string;
	
	    static createFrom(source: any = {}) {
	        return new KeyMetaSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.secret = source["secret"];
	        this.configured = source["configured"];
	        this.valuePreview = source["valuePreview"];
	    }
	}
	export class KeyValueEntry {
	    key: string;
	    value: string;
	    secret: boolean;
	
	    static createFrom(source: any = {}) {
	        return new KeyValueEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.value = source["value"];
	        this.secret = source["secret"];
	    }
	}
	
	export class ServerDetail {
	    originalName: string;
	    name: string;
	    description: string;
	    enabled: boolean;
	    transport: string;
	    command: string;
	    args: string[];
	    envEntries: KeyValueEntry[];
	    url: string;
	    headerEntries: KeyValueEntry[];
	
	    static createFrom(source: any = {}) {
	        return new ServerDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originalName = source["originalName"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.enabled = source["enabled"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.envEntries = this.convertValues(source["envEntries"], KeyValueEntry);
	        this.url = source["url"];
	        this.headerEntries = this.convertValues(source["headerEntries"], KeyValueEntry);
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
	export class ParsedSnippetCandidate {
	    detail: ServerDetail;
	    existingInLibrary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ParsedSnippetCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.detail = this.convertValues(source["detail"], ServerDetail);
	        this.existingInLibrary = source["existingInLibrary"];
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
	export class PushAgentResult {
	    agentName: string;
	    success: boolean;
	    conflicts?: string[];
	    warnings?: string[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new PushAgentResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.success = source["success"];
	        this.conflicts = source["conflicts"];
	        this.warnings = source["warnings"];
	        this.error = source["error"];
	    }
	}
	export class PushCommand {
	    serverNames: string[];
	    agentNames: string[];
	    mode: string;
	    forceConflicts?: Record<string, Array<string>>;
	    forceAll?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PushCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serverNames = source["serverNames"];
	        this.agentNames = source["agentNames"];
	        this.mode = source["mode"];
	        this.forceConflicts = source["forceConflicts"];
	        this.forceAll = source["forceAll"];
	    }
	}
	export class PushPreview {
	    conflicts?: domain.PushConflict[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new PushPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.conflicts = this.convertValues(source["conflicts"], domain.PushConflict);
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
	export class PushTargetResult {
	    agentName: string;
	    success: boolean;
	    error?: string;
	    conflicts?: domain.DriftConflict[];
	    warnings?: domain.CompatibilityWarning[];
	    managedCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PushTargetResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.success = source["success"];
	        this.error = source["error"];
	        this.conflicts = this.convertValues(source["conflicts"], domain.DriftConflict);
	        this.warnings = this.convertValues(source["warnings"], domain.CompatibilityWarning);
	        this.managedCount = source["managedCount"];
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
	export class ResolveConflictCommand {
	    personaId: string;
	    relPath: string;
	    resolution: string;
	    mergedContent?: string;
	
	    static createFrom(source: any = {}) {
	        return new ResolveConflictCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.personaId = source["personaId"];
	        this.relPath = source["relPath"];
	        this.resolution = source["resolution"];
	        this.mergedContent = source["mergedContent"];
	    }
	}
	export class SaveHookCommand {
	    originalId?: string;
	    hook: domain.Hook;
	    secretEnv?: Record<string, string>;
	    secretHeaders?: Record<string, string>;
	    updateSecrets: boolean;
	    allowOverwrite: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SaveHookCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originalId = source["originalId"];
	        this.hook = this.convertValues(source["hook"], domain.Hook);
	        this.secretEnv = source["secretEnv"];
	        this.secretHeaders = source["secretHeaders"];
	        this.updateSecrets = source["updateSecrets"];
	        this.allowOverwrite = source["allowOverwrite"];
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
	export class SaveServerCommand {
	    originalName: string;
	    name: string;
	    description: string;
	    enabled: boolean;
	    transport: string;
	    command: string;
	    args: string[];
	    envEntries: KeyValueEntry[];
	    url: string;
	    headerEntries: KeyValueEntry[];
	    allowOverwrite: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SaveServerCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originalName = source["originalName"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.enabled = source["enabled"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.envEntries = this.convertValues(source["envEntries"], KeyValueEntry);
	        this.url = source["url"];
	        this.headerEntries = this.convertValues(source["headerEntries"], KeyValueEntry);
	        this.allowOverwrite = source["allowOverwrite"];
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
	export class ScannedAgentServer {
	    agentName: string;
	    name: string;
	    transport: string;
	    command?: string;
	    args?: string[];
	    url?: string;
	    envKeys?: ObservedKeyInfo[];
	    headerKeys?: ObservedKeyInfo[];
	    managed: boolean;
	    existingInLibrary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ScannedAgentServer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.name = source["name"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.url = source["url"];
	        this.envKeys = this.convertValues(source["envKeys"], ObservedKeyInfo);
	        this.headerKeys = this.convertValues(source["headerKeys"], ObservedKeyInfo);
	        this.managed = source["managed"];
	        this.existingInLibrary = source["existingInLibrary"];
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
	
	export class ServerSummary {
	    name: string;
	    description?: string;
	    enabled: boolean;
	    transport: string;
	    command?: string;
	    args?: string[];
	    envKeys?: KeyMetaSummary[];
	    url?: string;
	    headerKeys?: KeyMetaSummary[];
	    readyToPush: boolean;
	    missingSecrets?: domain.MissingSecretItem[];
	    pushedAgents?: string[];
	    managedAgents?: string[];
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ServerSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.enabled = source["enabled"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.envKeys = this.convertValues(source["envKeys"], KeyMetaSummary);
	        this.url = source["url"];
	        this.headerKeys = this.convertValues(source["headerKeys"], KeyMetaSummary);
	        this.readyToPush = source["readyToPush"];
	        this.missingSecrets = this.convertValues(source["missingSecrets"], domain.MissingSecretItem);
	        this.pushedAgents = source["pushedAgents"];
	        this.managedAgents = source["managedAgents"];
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
	export class SyncResult {
	    repoUrl: string;
	    repoName: string;
	    lang: string;
	    localDir: string;
	    added: number;
	    updated: number;
	    unchanged: number;
	    total: number;
	    syncError?: string;
	    lastSyncAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoUrl = source["repoUrl"];
	        this.repoName = source["repoName"];
	        this.lang = source["lang"];
	        this.localDir = source["localDir"];
	        this.added = source["added"];
	        this.updated = source["updated"];
	        this.unchanged = source["unchanged"];
	        this.total = source["total"];
	        this.syncError = source["syncError"];
	        this.lastSyncAt = source["lastSyncAt"];
	    }
	}
	export class TargetStatusView {
	    agentName: string;
	    displayName: string;
	    agentKind: string;
	    hostId?: string;
	    hostName?: string;
	    isLocal: boolean;
	    hostState?: string;
	    hooksConfigPath: string;
	    custom: boolean;
	    maturity: string;
	    supportsHooks: boolean;
	    blockingSemantics: string;
	    autoPush: boolean;
	    allowSecretPush: boolean;
	    selectedHookIds: string[];
	    pushedHookIds: string[];
	    status: string;
	    managedCount: number;
	    lastPushedAt?: string;
	    lastError?: string;
	    warnings?: domain.CompatibilityWarning[];
	
	    static createFrom(source: any = {}) {
	        return new TargetStatusView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.displayName = source["displayName"];
	        this.agentKind = source["agentKind"];
	        this.hostId = source["hostId"];
	        this.hostName = source["hostName"];
	        this.isLocal = source["isLocal"];
	        this.hostState = source["hostState"];
	        this.hooksConfigPath = source["hooksConfigPath"];
	        this.custom = source["custom"];
	        this.maturity = source["maturity"];
	        this.supportsHooks = source["supportsHooks"];
	        this.blockingSemantics = source["blockingSemantics"];
	        this.autoPush = source["autoPush"];
	        this.allowSecretPush = source["allowSecretPush"];
	        this.selectedHookIds = source["selectedHookIds"];
	        this.pushedHookIds = source["pushedHookIds"];
	        this.status = source["status"];
	        this.managedCount = source["managedCount"];
	        this.lastPushedAt = source["lastPushedAt"];
	        this.lastError = source["lastError"];
	        this.warnings = this.convertValues(source["warnings"], domain.CompatibilityWarning);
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

export namespace config {
	
	export class AppConfig {
	    repoCacheDir: string;
	    launchAtLogin: boolean;
	    defaultCategory: string;
	    logLevel: string;
	    repoScanMaxDepth: number;
	    skillInstallMode: string;
	    agents: domain.AgentProfile[];
	    cloud: app.CloudConfig;
	    cloudProfiles?: Record<string, app.CloudProviderConfig>;
	    proxy: shellsettings.ProxyConfig;
	    skippedUpdateVersion?: string;
	    subagentSourceLang?: string;
	
	    static createFrom(source: any = {}) {
	        return new AppConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoCacheDir = source["repoCacheDir"];
	        this.launchAtLogin = source["launchAtLogin"];
	        this.defaultCategory = source["defaultCategory"];
	        this.logLevel = source["logLevel"];
	        this.repoScanMaxDepth = source["repoScanMaxDepth"];
	        this.skillInstallMode = source["skillInstallMode"];
	        this.agents = this.convertValues(source["agents"], domain.AgentProfile);
	        this.cloud = this.convertValues(source["cloud"], app.CloudConfig);
	        this.cloudProfiles = this.convertValues(source["cloudProfiles"], app.CloudProviderConfig, true);
	        this.proxy = this.convertValues(source["proxy"], shellsettings.ProxyConfig);
	        this.skippedUpdateVersion = source["skippedUpdateVersion"];
	        this.subagentSourceLang = source["subagentSourceLang"];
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

export namespace domain {
	
	export class AgentCapability {
	    agentKind: string;
	    maturity: string;
	    supportsHooks: boolean;
	    supportedEvents: string[];
	    supportedHandlers: string[];
	    blockingSemantics: string;
	    notes?: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentCapability(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentKind = source["agentKind"];
	        this.maturity = source["maturity"];
	        this.supportsHooks = source["supportsHooks"];
	        this.supportedEvents = source["supportedEvents"];
	        this.supportedHandlers = source["supportedHandlers"];
	        this.blockingSemantics = source["blockingSemantics"];
	        this.notes = source["notes"];
	    }
	}
	export class HookMatcher {
	    capabilities?: string[];
	    pattern?: string;
	
	    static createFrom(source: any = {}) {
	        return new HookMatcher(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.capabilities = source["capabilities"];
	        this.pattern = source["pattern"];
	    }
	}
	export class AgentHookOverride {
	    event?: string;
	    matcher?: HookMatcher;
	    command?: string;
	    enabled?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentHookOverride(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.event = source["event"];
	        this.matcher = this.convertValues(source["matcher"], HookMatcher);
	        this.command = source["command"];
	        this.enabled = source["enabled"];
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
	export class AgentProfile {
	    name: string;
	    scanDirs: string[];
	    pushDir: string;
	    memoryPath: string;
	    rulesDir: string;
	    agentsDir: string;
	    mcpConfigPath: string;
	    hooksConfigPath: string;
	    enabled: boolean;
	    custom: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.scanDirs = source["scanDirs"];
	        this.pushDir = source["pushDir"];
	        this.memoryPath = source["memoryPath"];
	        this.rulesDir = source["rulesDir"];
	        this.agentsDir = source["agentsDir"];
	        this.mcpConfigPath = source["mcpConfigPath"];
	        this.hooksConfigPath = source["hooksConfigPath"];
	        this.enabled = source["enabled"];
	        this.custom = source["custom"];
	    }
	}
	export class AgentSkillCandidate {
	    name: string;
	    path: string;
	    source: string;
	    logicalKey: string;
	    installed: boolean;
	    imported: boolean;
	    updatable: boolean;
	    pushed: boolean;
	    pushedAgents: string[];
	
	    static createFrom(source: any = {}) {
	        return new AgentSkillCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.source = source["source"];
	        this.logicalKey = source["logicalKey"];
	        this.installed = source["installed"];
	        this.imported = source["imported"];
	        this.updatable = source["updatable"];
	        this.pushed = source["pushed"];
	        this.pushedAgents = source["pushedAgents"];
	    }
	}
	export class AgentSkillEntry {
	    name: string;
	    path: string;
	    source: string;
	    logicalKey: string;
	    installed: boolean;
	    imported: boolean;
	    updatable: boolean;
	    pushed: boolean;
	    pushedAgents: string[];
	    seenInAgentScan: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentSkillEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.source = source["source"];
	        this.logicalKey = source["logicalKey"];
	        this.installed = source["installed"];
	        this.imported = source["imported"];
	        this.updatable = source["updatable"];
	        this.pushed = source["pushed"];
	        this.pushedAgents = source["pushedAgents"];
	        this.seenInAgentScan = source["seenInAgentScan"];
	    }
	}
	export class BatchTargetOpResult {
	    targetKey: string;
	    hostId: string;
	    agentName: string;
	    ok: boolean;
	    errorCode?: string;
	    errorMessage?: string;
	
	    static createFrom(source: any = {}) {
	        return new BatchTargetOpResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetKey = source["targetKey"];
	        this.hostId = source["hostId"];
	        this.agentName = source["agentName"];
	        this.ok = source["ok"];
	        this.errorCode = source["errorCode"];
	        this.errorMessage = source["errorMessage"];
	    }
	}
	export class CompatibilityWarning {
	    hookId?: string;
	    hookName?: string;
	    code: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new CompatibilityWarning(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hookId = source["hookId"];
	        this.hookName = source["hookName"];
	        this.code = source["code"];
	        this.message = source["message"];
	    }
	}
	export class ConflictView {
	    relPath: string;
	    kind: string;
	    encrypted: boolean;
	    locked: boolean;
	    localExists: boolean;
	    mirrorExists: boolean;
	    localContent: string;
	    mirrorContent: string;
	
	    static createFrom(source: any = {}) {
	        return new ConflictView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relPath = source["relPath"];
	        this.kind = source["kind"];
	        this.encrypted = source["encrypted"];
	        this.locked = source["locked"];
	        this.localExists = source["localExists"];
	        this.mirrorExists = source["mirrorExists"];
	        this.localContent = source["localContent"];
	        this.mirrorContent = source["mirrorContent"];
	    }
	}
	export class DiscoveredPersona {
	    platform: string;
	    slug: string;
	    name: string;
	    agent?: string;
	    avatar?: string;
	    localPath: string;
	    fileCount: number;
	    skillCount: number;
	    hasSecrets: boolean;
	    alreadyManaged: boolean;
	    matchedPersonaId?: string;
	    matchedPersonaName?: string;
	
	    static createFrom(source: any = {}) {
	        return new DiscoveredPersona(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.platform = source["platform"];
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.agent = source["agent"];
	        this.avatar = source["avatar"];
	        this.localPath = source["localPath"];
	        this.fileCount = source["fileCount"];
	        this.skillCount = source["skillCount"];
	        this.hasSecrets = source["hasSecrets"];
	        this.alreadyManaged = source["alreadyManaged"];
	        this.matchedPersonaId = source["matchedPersonaId"];
	        this.matchedPersonaName = source["matchedPersonaName"];
	    }
	}
	export class DiscoveredRemoteAgent {
	    kind: string;
	    name: string;
	    scanDirs: string[];
	    pushDir: string;
	    memoryPath: string;
	    rulesDir: string;
	    agentsDir: string;
	    mcpConfigPath: string;
	    hooksConfigPath?: string;
	    existsOnHost: boolean;
	    alreadyConfigured: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiscoveredRemoteAgent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.scanDirs = source["scanDirs"];
	        this.pushDir = source["pushDir"];
	        this.memoryPath = source["memoryPath"];
	        this.rulesDir = source["rulesDir"];
	        this.agentsDir = source["agentsDir"];
	        this.mcpConfigPath = source["mcpConfigPath"];
	        this.hooksConfigPath = source["hooksConfigPath"];
	        this.existsOnHost = source["existsOnHost"];
	        this.alreadyConfigured = source["alreadyConfigured"];
	    }
	}
	export class DriftConflict {
	    agentName: string;
	    hookId: string;
	    hookName: string;
	    nativeEvent: string;
	    existingSummary: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new DriftConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.hookId = source["hookId"];
	        this.hookName = source["hookName"];
	        this.nativeEvent = source["nativeEvent"];
	        this.existingSummary = source["existingSummary"];
	        this.reason = source["reason"];
	    }
	}
	export class DryRunRequest {
	    hookId: string;
	    stdinJson: string;
	    executeHttp: boolean;
	    timeoutSec: number;
	
	    static createFrom(source: any = {}) {
	        return new DryRunRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hookId = source["hookId"];
	        this.stdinJson = source["stdinJson"];
	        this.executeHttp = source["executeHttp"];
	        this.timeoutSec = source["timeoutSec"];
	    }
	}
	export class DryRunResult {
	    exitCode: number;
	    stdout: string;
	    stderr: string;
	    durationMs: number;
	    simulated: boolean;
	    httpStatus?: number;
	    maskedSecretsCount?: number;
	    blocked: boolean;
	    notes?: string;
	
	    static createFrom(source: any = {}) {
	        return new DryRunResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exitCode = source["exitCode"];
	        this.stdout = source["stdout"];
	        this.stderr = source["stderr"];
	        this.durationMs = source["durationMs"];
	        this.simulated = source["simulated"];
	        this.httpStatus = source["httpStatus"];
	        this.maskedSecretsCount = source["maskedSecretsCount"];
	        this.blocked = source["blocked"];
	        this.notes = source["notes"];
	    }
	}
	export class HookHandler {
	    type: string;
	    command?: string;
	    url?: string;
	    headers?: Record<string, string>;
	    prompt?: string;
	    timeoutSec?: number;
	    failClosed?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HookHandler(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.command = source["command"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.prompt = source["prompt"];
	        this.timeoutSec = source["timeoutSec"];
	        this.failClosed = source["failClosed"];
	    }
	}
	export class Hook {
	    id: string;
	    name: string;
	    description?: string;
	    category?: string;
	    enabled: boolean;
	    event: string;
	    matcher?: HookMatcher;
	    handler: HookHandler;
	    env?: Record<string, string>;
	    secretEnvKeys?: string[];
	    secretHeaderKeys?: string[];
	    agentOverrides?: Record<string, AgentHookOverride>;
	    sourceRepoUrl?: string;
	    sourceSubPath?: string;
	    logicalKey?: string;
	    tags?: string[];
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Hook(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.enabled = source["enabled"];
	        this.event = source["event"];
	        this.matcher = this.convertValues(source["matcher"], HookMatcher);
	        this.handler = this.convertValues(source["handler"], HookHandler);
	        this.env = source["env"];
	        this.secretEnvKeys = source["secretEnvKeys"];
	        this.secretHeaderKeys = source["secretHeaderKeys"];
	        this.agentOverrides = this.convertValues(source["agentOverrides"], AgentHookOverride, true);
	        this.sourceRepoUrl = source["sourceRepoUrl"];
	        this.sourceSubPath = source["sourceSubPath"];
	        this.logicalKey = source["logicalKey"];
	        this.tags = source["tags"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	
	
	export class HookPreset {
	    id: string;
	    name: string;
	    description: string;
	    category: string;
	    securityBlocking: boolean;
	    hook: Hook;
	    scripts?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new HookPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.securityBlocking = source["securityBlocking"];
	        this.hook = this.convertValues(source["hook"], Hook);
	        this.scripts = source["scripts"];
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
	export class HostConnectionTestResult {
	    ok: boolean;
	    needsHostKeyTrust?: boolean;
	    hostKeyMismatch?: boolean;
	    vaultLocked?: boolean;
	    fingerprint?: string;
	    expectedFingerprint?: string;
	    keyType?: string;
	    remoteOs?: string;
	    remoteHome?: string;
	    latencyMs?: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new HostConnectionTestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.needsHostKeyTrust = source["needsHostKeyTrust"];
	        this.hostKeyMismatch = source["hostKeyMismatch"];
	        this.vaultLocked = source["vaultLocked"];
	        this.fingerprint = source["fingerprint"];
	        this.expectedFingerprint = source["expectedFingerprint"];
	        this.keyType = source["keyType"];
	        this.remoteOs = source["remoteOs"];
	        this.remoteHome = source["remoteHome"];
	        this.latencyMs = source["latencyMs"];
	        this.error = source["error"];
	    }
	}
	export class InstallResult {
	    agentName: string;
	    mode: string;
	    downgraded?: boolean;
	    overwroteUnmanaged?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new InstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.mode = source["mode"];
	        this.downgraded = source["downgraded"];
	        this.overwroteUnmanaged = source["overwroteUnmanaged"];
	    }
	}
	export class InstalledSkill {
	    ID: string;
	    Name: string;
	    Path: string;
	    Category: string;
	    Source: string;
	    SourceURL: string;
	    SourceSubPath: string;
	    SourceSHA: string;
	    LatestSHA: string;
	    ContentHash: string;
	    // Go type: time
	    InstalledAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: time
	    LastCheckedAt: any;
	    LastUpdateError: string;
	    // Go type: time
	    LastUpdateErrorAt: any;
	
	    static createFrom(source: any = {}) {
	        return new InstalledSkill(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.Name = source["Name"];
	        this.Path = source["Path"];
	        this.Category = source["Category"];
	        this.Source = source["Source"];
	        this.SourceURL = source["SourceURL"];
	        this.SourceSubPath = source["SourceSubPath"];
	        this.SourceSHA = source["SourceSHA"];
	        this.LatestSHA = source["LatestSHA"];
	        this.ContentHash = source["ContentHash"];
	        this.InstalledAt = this.convertValues(source["InstalledAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.LastCheckedAt = this.convertValues(source["LastCheckedAt"], null);
	        this.LastUpdateError = source["LastUpdateError"];
	        this.LastUpdateErrorAt = this.convertValues(source["LastUpdateErrorAt"], null);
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
	export class MissingSecretItem {
	    serverName: string;
	    kind: string;
	    key: string;
	
	    static createFrom(source: any = {}) {
	        return new MissingSecretItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serverName = source["serverName"];
	        this.kind = source["kind"];
	        this.key = source["key"];
	    }
	}
	export class ObservedNativeHook {
	    agentName: string;
	    nativeEvent: string;
	    canonicalEvent?: string;
	    matcher?: string;
	    handlerType: string;
	    command?: string;
	    url?: string;
	    headers?: Record<string, string>;
	    env?: Record<string, string>;
	    prompt?: string;
	    timeoutSec?: number;
	    failClosed?: boolean;
	    signature: string;
	    isManaged: boolean;
	    managedHookId?: string;
	
	    static createFrom(source: any = {}) {
	        return new ObservedNativeHook(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.nativeEvent = source["nativeEvent"];
	        this.canonicalEvent = source["canonicalEvent"];
	        this.matcher = source["matcher"];
	        this.handlerType = source["handlerType"];
	        this.command = source["command"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.env = source["env"];
	        this.prompt = source["prompt"];
	        this.timeoutSec = source["timeoutSec"];
	        this.failClosed = source["failClosed"];
	        this.signature = source["signature"];
	        this.isManaged = source["isManaged"];
	        this.managedHookId = source["managedHookId"];
	    }
	}
	export class PersonaSkillEntry {
	    name: string;
	    description: string;
	    relDir: string;
	
	    static createFrom(source: any = {}) {
	        return new PersonaSkillEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.relDir = source["relDir"];
	    }
	}
	export class PersonaFileEntry {
	    relPath: string;
	    group: string;
	    encrypted: boolean;
	    locked: boolean;
	    inLocal: boolean;
	    inMirror: boolean;
	    status: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new PersonaFileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relPath = source["relPath"];
	        this.group = source["group"];
	        this.encrypted = source["encrypted"];
	        this.locked = source["locked"];
	        this.inLocal = source["inLocal"];
	        this.inMirror = source["inMirror"];
	        this.status = source["status"];
	        this.size = source["size"];
	    }
	}
	export class PersonaHostBindingView {
	    hostId: string;
	    hostName: string;
	    isLocal: boolean;
	    hostState: string;
	    targetPath: string;
	    autoSync: boolean;
	    syncStatus: string;
	    localAhead: number;
	    mirrorAhead: number;
	    conflictCount: number;
	    lockedCount: number;
	    lastSyncedAt?: string;
	    lastSyncError?: string;
	
	    static createFrom(source: any = {}) {
	        return new PersonaHostBindingView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostId = source["hostId"];
	        this.hostName = source["hostName"];
	        this.isLocal = source["isLocal"];
	        this.hostState = source["hostState"];
	        this.targetPath = source["targetPath"];
	        this.autoSync = source["autoSync"];
	        this.syncStatus = source["syncStatus"];
	        this.localAhead = source["localAhead"];
	        this.mirrorAhead = source["mirrorAhead"];
	        this.conflictCount = source["conflictCount"];
	        this.lockedCount = source["lockedCount"];
	        this.lastSyncedAt = source["lastSyncedAt"];
	        this.lastSyncError = source["lastSyncError"];
	    }
	}
	export class PersonaDetail {
	    id: string;
	    platform: string;
	    slug: string;
	    name: string;
	    description?: string;
	    avatar?: string;
	    agent?: string;
	    bound: boolean;
	    autoSync: boolean;
	    localPath?: string;
	    syncStatus: string;
	    fileCount: number;
	    memoryCount: number;
	    skillCount: number;
	    secretCount: number;
	    conflictCount: number;
	    lockedCount: number;
	    localAhead: number;
	    mirrorAhead: number;
	    lastSyncedAt?: string;
	    lastSyncError?: string;
	    updatedAt?: string;
	    hostBindings?: PersonaHostBindingView[];
	    files: PersonaFileEntry[];
	    skills: PersonaSkillEntry[];
	    conflicts: ConflictView[];
	
	    static createFrom(source: any = {}) {
	        return new PersonaDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.platform = source["platform"];
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.avatar = source["avatar"];
	        this.agent = source["agent"];
	        this.bound = source["bound"];
	        this.autoSync = source["autoSync"];
	        this.localPath = source["localPath"];
	        this.syncStatus = source["syncStatus"];
	        this.fileCount = source["fileCount"];
	        this.memoryCount = source["memoryCount"];
	        this.skillCount = source["skillCount"];
	        this.secretCount = source["secretCount"];
	        this.conflictCount = source["conflictCount"];
	        this.lockedCount = source["lockedCount"];
	        this.localAhead = source["localAhead"];
	        this.mirrorAhead = source["mirrorAhead"];
	        this.lastSyncedAt = source["lastSyncedAt"];
	        this.lastSyncError = source["lastSyncError"];
	        this.updatedAt = source["updatedAt"];
	        this.hostBindings = this.convertValues(source["hostBindings"], PersonaHostBindingView);
	        this.files = this.convertValues(source["files"], PersonaFileEntry);
	        this.skills = this.convertValues(source["skills"], PersonaSkillEntry);
	        this.conflicts = this.convertValues(source["conflicts"], ConflictView);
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
	
	
	export class PersonaPlatformRoots {
	    orca?: string;
	    openclaw?: string;
	    hermes?: string;
	
	    static createFrom(source: any = {}) {
	        return new PersonaPlatformRoots(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.orca = source["orca"];
	        this.openclaw = source["openclaw"];
	        this.hermes = source["hermes"];
	    }
	}
	
	export class PersonaSummary {
	    id: string;
	    platform: string;
	    slug: string;
	    name: string;
	    description?: string;
	    avatar?: string;
	    agent?: string;
	    bound: boolean;
	    autoSync: boolean;
	    localPath?: string;
	    syncStatus: string;
	    fileCount: number;
	    memoryCount: number;
	    skillCount: number;
	    secretCount: number;
	    conflictCount: number;
	    lockedCount: number;
	    localAhead: number;
	    mirrorAhead: number;
	    lastSyncedAt?: string;
	    lastSyncError?: string;
	    updatedAt?: string;
	    hostBindings?: PersonaHostBindingView[];
	
	    static createFrom(source: any = {}) {
	        return new PersonaSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.platform = source["platform"];
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.avatar = source["avatar"];
	        this.agent = source["agent"];
	        this.bound = source["bound"];
	        this.autoSync = source["autoSync"];
	        this.localPath = source["localPath"];
	        this.syncStatus = source["syncStatus"];
	        this.fileCount = source["fileCount"];
	        this.memoryCount = source["memoryCount"];
	        this.skillCount = source["skillCount"];
	        this.secretCount = source["secretCount"];
	        this.conflictCount = source["conflictCount"];
	        this.lockedCount = source["lockedCount"];
	        this.localAhead = source["localAhead"];
	        this.mirrorAhead = source["mirrorAhead"];
	        this.lastSyncedAt = source["lastSyncedAt"];
	        this.lastSyncError = source["lastSyncError"];
	        this.updatedAt = source["updatedAt"];
	        this.hostBindings = this.convertValues(source["hostBindings"], PersonaHostBindingView);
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
	export class PlatformRoots {
	    orca: string;
	    openclaw: string;
	    hermes: string;
	
	    static createFrom(source: any = {}) {
	        return new PlatformRoots(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.orca = source["orca"];
	        this.openclaw = source["openclaw"];
	        this.hermes = source["hermes"];
	    }
	}
	export class PromptLink {
	    label: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new PromptLink(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.url = source["url"];
	    }
	}
	export class Prompt {
	    name: string;
	    description?: string;
	    category: string;
	    path: string;
	    filePath: string;
	    content: string;
	    imageURLs?: string[];
	    webLinks?: PromptLink[];
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Prompt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.path = source["path"];
	        this.filePath = source["filePath"];
	        this.content = source["content"];
	        this.imageURLs = source["imageURLs"];
	        this.webLinks = this.convertValues(source["webLinks"], PromptLink);
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	
	export class PushConflict {
	    agentName: string;
	    serverName: string;
	
	    static createFrom(source: any = {}) {
	        return new PushConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.serverName = source["serverName"];
	    }
	}
	export class RemoteAgentProfile {
	    name: string;
	    kind: string;
	    scanDirs: string[];
	    pushDir: string;
	    memoryPath: string;
	    rulesDir: string;
	    agentsDir: string;
	    mcpConfigPath: string;
	    hooksConfigPath?: string;
	    enabled: boolean;
	    custom: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RemoteAgentProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.scanDirs = source["scanDirs"];
	        this.pushDir = source["pushDir"];
	        this.memoryPath = source["memoryPath"];
	        this.rulesDir = source["rulesDir"];
	        this.agentsDir = source["agentsDir"];
	        this.mcpConfigPath = source["mcpConfigPath"];
	        this.hooksConfigPath = source["hooksConfigPath"];
	        this.enabled = source["enabled"];
	        this.custom = source["custom"];
	    }
	}
	export class RemoteFile {
	    path: string;
	    size: number;
	    isDir: boolean;
	    action?: string;
	
	    static createFrom(source: any = {}) {
	        return new RemoteFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.isDir = source["isDir"];
	        this.action = source["action"];
	    }
	}
	export class RemotePersonaBinding {
	    personaId: string;
	    remotePath: string;
	    hostBotId?: string;
	    autoSync: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RemotePersonaBinding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.personaId = source["personaId"];
	        this.remotePath = source["remotePath"];
	        this.hostBotId = source["hostBotId"];
	        this.autoSync = source["autoSync"];
	    }
	}
	export class SSHConfig {
	    host: string;
	    port: number;
	    user: string;
	    authMethod: string;
	    sshConfigAlias?: string;
	    proxyJump?: string;
	    connectTimeoutSec: number;
	
	    static createFrom(source: any = {}) {
	        return new SSHConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.authMethod = source["authMethod"];
	        this.sshConfigAlias = source["sshConfigAlias"];
	        this.proxyJump = source["proxyJump"];
	        this.connectTimeoutSec = source["connectTimeoutSec"];
	    }
	}
	export class RemoteHostDetail {
	    id: string;
	    name: string;
	    tags: string[];
	    enabled: boolean;
	    hidden: boolean;
	    endpointLabel: string;
	    authMethod: string;
	    remoteOs: string;
	    remoteHome: string;
	    autoSyncOnline: boolean;
	    state: string;
	    latencyMs?: number;
	    lastConnectedAt?: string;
	    lastSyncedStateAt?: string;
	    lastError?: string;
	    pendingFingerprint?: string;
	    hostKeyFingerprint?: string;
	    agentCount: number;
	    enabledAgentCount: number;
	    personaBindingCount: number;
	    outdatedSkillCount: number;
	    ssh: SSHConfig;
	    localKeyPath?: string;
	    hasVaultSecret: boolean;
	    agents: RemoteAgentProfile[];
	    personaRoots: PersonaPlatformRoots;
	    personaBindings: RemotePersonaBinding[];
	
	    static createFrom(source: any = {}) {
	        return new RemoteHostDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.tags = source["tags"];
	        this.enabled = source["enabled"];
	        this.hidden = source["hidden"];
	        this.endpointLabel = source["endpointLabel"];
	        this.authMethod = source["authMethod"];
	        this.remoteOs = source["remoteOs"];
	        this.remoteHome = source["remoteHome"];
	        this.autoSyncOnline = source["autoSyncOnline"];
	        this.state = source["state"];
	        this.latencyMs = source["latencyMs"];
	        this.lastConnectedAt = source["lastConnectedAt"];
	        this.lastSyncedStateAt = source["lastSyncedStateAt"];
	        this.lastError = source["lastError"];
	        this.pendingFingerprint = source["pendingFingerprint"];
	        this.hostKeyFingerprint = source["hostKeyFingerprint"];
	        this.agentCount = source["agentCount"];
	        this.enabledAgentCount = source["enabledAgentCount"];
	        this.personaBindingCount = source["personaBindingCount"];
	        this.outdatedSkillCount = source["outdatedSkillCount"];
	        this.ssh = this.convertValues(source["ssh"], SSHConfig);
	        this.localKeyPath = source["localKeyPath"];
	        this.hasVaultSecret = source["hasVaultSecret"];
	        this.agents = this.convertValues(source["agents"], RemoteAgentProfile);
	        this.personaRoots = this.convertValues(source["personaRoots"], PersonaPlatformRoots);
	        this.personaBindings = this.convertValues(source["personaBindings"], RemotePersonaBinding);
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
	export class RemoteHostSummary {
	    id: string;
	    name: string;
	    tags: string[];
	    enabled: boolean;
	    hidden: boolean;
	    endpointLabel: string;
	    authMethod: string;
	    remoteOs: string;
	    remoteHome: string;
	    autoSyncOnline: boolean;
	    state: string;
	    latencyMs?: number;
	    lastConnectedAt?: string;
	    lastSyncedStateAt?: string;
	    lastError?: string;
	    pendingFingerprint?: string;
	    hostKeyFingerprint?: string;
	    agentCount: number;
	    enabledAgentCount: number;
	    personaBindingCount: number;
	    outdatedSkillCount: number;
	
	    static createFrom(source: any = {}) {
	        return new RemoteHostSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.tags = source["tags"];
	        this.enabled = source["enabled"];
	        this.hidden = source["hidden"];
	        this.endpointLabel = source["endpointLabel"];
	        this.authMethod = source["authMethod"];
	        this.remoteOs = source["remoteOs"];
	        this.remoteHome = source["remoteHome"];
	        this.autoSyncOnline = source["autoSyncOnline"];
	        this.state = source["state"];
	        this.latencyMs = source["latencyMs"];
	        this.lastConnectedAt = source["lastConnectedAt"];
	        this.lastSyncedStateAt = source["lastSyncedStateAt"];
	        this.lastError = source["lastError"];
	        this.pendingFingerprint = source["pendingFingerprint"];
	        this.hostKeyFingerprint = source["hostKeyFingerprint"];
	        this.agentCount = source["agentCount"];
	        this.enabledAgentCount = source["enabledAgentCount"];
	        this.personaBindingCount = source["personaBindingCount"];
	        this.outdatedSkillCount = source["outdatedSkillCount"];
	    }
	}
	
	
	export class SecretUpdate {
	    password?: string;
	    privateKeyPem?: string;
	    passphrase?: string;
	    clear?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SecretUpdate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.password = source["password"];
	        this.privateKeyPem = source["privateKeyPem"];
	        this.passphrase = source["passphrase"];
	        this.clear = source["clear"];
	    }
	}
	export class SaveRemoteHostCommand {
	    id?: string;
	    name: string;
	    tags?: string[];
	    enabled: boolean;
	    autoSyncOnline: boolean;
	    ssh: SSHConfig;
	    localKeyPath?: string;
	    trustedFingerprint?: string;
	    secretUpdate?: SecretUpdate;
	    agents?: RemoteAgentProfile[];
	    personaRoots?: PersonaPlatformRoots;
	
	    static createFrom(source: any = {}) {
	        return new SaveRemoteHostCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.tags = source["tags"];
	        this.enabled = source["enabled"];
	        this.autoSyncOnline = source["autoSyncOnline"];
	        this.ssh = this.convertValues(source["ssh"], SSHConfig);
	        this.localKeyPath = source["localKeyPath"];
	        this.trustedFingerprint = source["trustedFingerprint"];
	        this.secretUpdate = this.convertValues(source["secretUpdate"], SecretUpdate);
	        this.agents = this.convertValues(source["agents"], RemoteAgentProfile);
	        this.personaRoots = this.convertValues(source["personaRoots"], PersonaPlatformRoots);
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
	
	export class SkillMeta {
	    Name: string;
	    Description: string;
	    ArgumentHint: string;
	    AllowedTools: string;
	    Context: string;
	    DisableModelInvocation: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SkillMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Name = source["Name"];
	        this.Description = source["Description"];
	        this.ArgumentHint = source["ArgumentHint"];
	        this.AllowedTools = source["AllowedTools"];
	        this.Context = source["Context"];
	        this.DisableModelInvocation = source["DisableModelInvocation"];
	    }
	}
	export class StarRepo {
	    kind: string;
	    subGroup?: string;
	    note?: string;
	    url: string;
	    name: string;
	    source: string;
	    localDir: string;
	    // Go type: time
	    lastSync: any;
	    syncError?: string;
	
	    static createFrom(source: any = {}) {
	        return new StarRepo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.subGroup = source["subGroup"];
	        this.note = source["note"];
	        this.url = source["url"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.localDir = source["localDir"];
	        this.lastSync = this.convertValues(source["lastSync"], null);
	        this.syncError = source["syncError"];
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
	export class StarRepoGroup {
	    id: string;
	    name?: string;
	    builtin: boolean;
	    subGroups?: string[];
	
	    static createFrom(source: any = {}) {
	        return new StarRepoGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.builtin = source["builtin"];
	        this.subGroups = source["subGroups"];
	    }
	}
	export class Subagent {
	    name: string;
	    displayName?: string;
	    description?: string;
	    category: string;
	    color?: string;
	    emoji?: string;
	    vibe?: string;
	    path: string;
	    filePath: string;
	    source?: string;
	    sourceURL?: string;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Subagent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.color = source["color"];
	        this.emoji = source["emoji"];
	        this.vibe = source["vibe"];
	        this.path = source["path"];
	        this.filePath = source["filePath"];
	        this.source = source["source"];
	        this.sourceURL = source["sourceURL"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	export class SyncReport {
	    personaId: string;
	    localToMirror: string[];
	    mirrorToLocal: string[];
	    deletedFromMirror: string[];
	    deletedFromLocal: string[];
	    conflicts: string[];
	    lockedSecrets: string[];
	
	    static createFrom(source: any = {}) {
	        return new SyncReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.personaId = source["personaId"];
	        this.localToMirror = source["localToMirror"];
	        this.mirrorToLocal = source["mirrorToLocal"];
	        this.deletedFromMirror = source["deletedFromMirror"];
	        this.deletedFromLocal = source["deletedFromLocal"];
	        this.conflicts = source["conflicts"];
	        this.lockedSecrets = source["lockedSecrets"];
	    }
	}
	export class TestHostConnectionCommand {
	    hostId?: string;
	    ssh: SSHConfig;
	    localKeyPath?: string;
	    trustedFingerprint?: string;
	    secretUpdate?: SecretUpdate;
	
	    static createFrom(source: any = {}) {
	        return new TestHostConnectionCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostId = source["hostId"];
	        this.ssh = this.convertValues(source["ssh"], SSHConfig);
	        this.localKeyPath = source["localKeyPath"];
	        this.trustedFingerprint = source["trustedFingerprint"];
	        this.secretUpdate = this.convertValues(source["secretUpdate"], SecretUpdate);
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
	
	export class AdoptPersonaOnHostCommand {
	    hostId: string;
	    platform: string;
	    targetPath: string;
	    name?: string;
	    slug?: string;
	
	    static createFrom(source: any = {}) {
	        return new AdoptPersonaOnHostCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostId = source["hostId"];
	        this.platform = source["platform"];
	        this.targetPath = source["targetPath"];
	        this.name = source["name"];
	        this.slug = source["slug"];
	    }
	}
	export class AgentMemoryRuleDTO {
	    name: string;
	    path: string;
	    content: string;
	    managed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentMemoryRuleDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.content = source["content"];
	        this.managed = source["managed"];
	    }
	}
	export class AgentMemoryPreviewDTO {
	    agentName: string;
	    memoryPath: string;
	    rulesDir: string;
	    mainExists: boolean;
	    mainContent: string;
	    rulesDirExists: boolean;
	    rules: AgentMemoryRuleDTO[];
	
	    static createFrom(source: any = {}) {
	        return new AgentMemoryPreviewDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.memoryPath = source["memoryPath"];
	        this.rulesDir = source["rulesDir"];
	        this.mainExists = source["mainExists"];
	        this.mainContent = source["mainContent"];
	        this.rulesDirExists = source["rulesDirExists"];
	        this.rules = this.convertValues(source["rules"], AgentMemoryRuleDTO);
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
	
	export class AppUpdateInfo {
	    hasUpdate: boolean;
	    currentVersion: string;
	    latestVersion: string;
	    releaseUrl: string;
	    downloadUrl: string;
	    releaseNotes: string;
	    canAutoUpdate: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppUpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasUpdate = source["hasUpdate"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseUrl = source["releaseUrl"];
	        this.downloadUrl = source["downloadUrl"];
	        this.releaseNotes = source["releaseNotes"];
	        this.canAutoUpdate = source["canAutoUpdate"];
	    }
	}
	export class BackendClientConfig {
	    baseUrl: string;
	    token: string;
	
	    static createFrom(source: any = {}) {
	        return new BackendClientConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.baseUrl = source["baseUrl"];
	        this.token = source["token"];
	    }
	}
	export class BindPersonaToHostCommand {
	    personaId: string;
	    hostId: string;
	    targetPath?: string;
	
	    static createFrom(source: any = {}) {
	        return new BindPersonaToHostCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.personaId = source["personaId"];
	        this.hostId = source["hostId"];
	        this.targetPath = source["targetPath"];
	    }
	}
	export class ImportStarHookItem {
	    repoUrl: string;
	    candidateId: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportStarHookItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoUrl = source["repoUrl"];
	        this.candidateId = source["candidateId"];
	    }
	}
	export class ImportStarMCPItem {
	    repoUrl: string;
	    candidateId: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportStarMCPItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoUrl = source["repoUrl"];
	        this.candidateId = source["candidateId"];
	    }
	}
	export class MCPDistributionResultDTO {
	    results: app.PushAgentResult[];
	    conflicts?: domain.PushConflict[];
	
	    static createFrom(source: any = {}) {
	        return new MCPDistributionResultDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.results = this.convertValues(source["results"], app.PushAgentResult);
	        this.conflicts = this.convertValues(source["conflicts"], domain.PushConflict);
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
	export class MainMemoryDTO {
	    content: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new MainMemoryDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content = source["content"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class MemoryPushConfigDTO {
	    agentType: string;
	    mode: string;
	    autoPush: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MemoryPushConfigDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentType = source["agentType"];
	        this.mode = source["mode"];
	        this.autoPush = source["autoPush"];
	    }
	}
	export class ModuleMemoryDTO {
	    name: string;
	    content: string;
	    enabled: boolean;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ModuleMemoryDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.content = source["content"];
	        this.enabled = source["enabled"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class PersonaAdoptResultDTO {
	    persona?: domain.PersonaSummary;
	    report?: domain.SyncReport;
	
	    static createFrom(source: any = {}) {
	        return new PersonaAdoptResultDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.persona = this.convertValues(source["persona"], domain.PersonaSummary);
	        this.report = this.convertValues(source["report"], domain.SyncReport);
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
	export class PromptImportPrepareResult {
	    sessionId: string;
	    creates: app.ImportPrompt[];
	    conflicts: app.ImportPrompt[];
	
	    static createFrom(source: any = {}) {
	        return new PromptImportPrepareResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.creates = this.convertValues(source["creates"], app.ImportPrompt);
	        this.conflicts = this.convertValues(source["conflicts"], app.ImportPrompt);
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
	export class ProxyConnectionTestResult {
	    targetURL: string;
	    success: boolean;
	    statusCode: number;
	    elapsedMs: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ProxyConnectionTestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetURL = source["targetURL"];
	        this.success = source["success"];
	        this.statusCode = source["statusCode"];
	        this.elapsedMs = source["elapsedMs"];
	        this.message = source["message"];
	    }
	}
	export class PushResultDTO {
	    agentType: string;
	    success: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new PushResultDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentType = source["agentType"];
	        this.success = source["success"];
	        this.error = source["error"];
	    }
	}
	export class PushStatusDTO {
	    agentType: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new PushStatusDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentType = source["agentType"];
	        this.status = source["status"];
	    }
	}
	export class ResolvePersonaConflictOnHostCommand {
	    personaId: string;
	    hostId: string;
	    relPath: string;
	    resolution: string;
	    mergedContent?: string;
	
	    static createFrom(source: any = {}) {
	        return new ResolvePersonaConflictOnHostCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.personaId = source["personaId"];
	        this.hostId = source["hostId"];
	        this.relPath = source["relPath"];
	        this.resolution = source["resolution"];
	        this.mergedContent = source["mergedContent"];
	    }
	}
	export class SkillInstallTarget {
	    agentName: string;
	    displayName?: string;
	    agentKind?: string;
	    hostId?: string;
	    hostName?: string;
	    isLocal: boolean;
	    hostState?: string;
	    supportsSymlink: boolean;
	    dir: string;
	    dirExists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SkillInstallTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.displayName = source["displayName"];
	        this.agentKind = source["agentKind"];
	        this.hostId = source["hostId"];
	        this.hostName = source["hostName"];
	        this.isLocal = source["isLocal"];
	        this.hostState = source["hostState"];
	        this.supportsSymlink = source["supportsSymlink"];
	        this.dir = source["dir"];
	        this.dirExists = source["dirExists"];
	    }
	}
	export class StarHookEntry {
	    id: string;
	    hookId: string;
	    name: string;
	    description?: string;
	    category: string;
	    event: string;
	    handlerType: string;
	    command?: string;
	    url?: string;
	    scriptCount: number;
	    path: string;
	    subPath: string;
	    repoUrl: string;
	    repoName: string;
	    source: string;
	    logicalKey: string;
	    imported: boolean;
	    pushedAgents?: string[];
	
	    static createFrom(source: any = {}) {
	        return new StarHookEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hookId = source["hookId"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.event = source["event"];
	        this.handlerType = source["handlerType"];
	        this.command = source["command"];
	        this.url = source["url"];
	        this.scriptCount = source["scriptCount"];
	        this.path = source["path"];
	        this.subPath = source["subPath"];
	        this.repoUrl = source["repoUrl"];
	        this.repoName = source["repoName"];
	        this.source = source["source"];
	        this.logicalKey = source["logicalKey"];
	        this.imported = source["imported"];
	        this.pushedAgents = source["pushedAgents"];
	    }
	}
	export class StarMCPEntry {
	    id: string;
	    name: string;
	    description?: string;
	    transport: string;
	    command?: string;
	    args?: string[];
	    env?: Record<string, string>;
	    secretEnvKeys?: string[];
	    url?: string;
	    headers?: Record<string, string>;
	    secretHeaderKeys?: string[];
	    path: string;
	    subPath: string;
	    repoUrl: string;
	    repoName: string;
	    source: string;
	    imported: boolean;
	    pushedAgents?: string[];
	
	    static createFrom(source: any = {}) {
	        return new StarMCPEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.env = source["env"];
	        this.secretEnvKeys = source["secretEnvKeys"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.secretHeaderKeys = source["secretHeaderKeys"];
	        this.path = source["path"];
	        this.subPath = source["subPath"];
	        this.repoUrl = source["repoUrl"];
	        this.repoName = source["repoName"];
	        this.source = source["source"];
	        this.imported = source["imported"];
	        this.pushedAgents = source["pushedAgents"];
	    }
	}
	export class StarSubagentEntry {
	    name: string;
	    displayName?: string;
	    description?: string;
	    category: string;
	    color?: string;
	    emoji?: string;
	    vibe?: string;
	    path: string;
	    subPath: string;
	    repoUrl: string;
	    repoName: string;
	    source: string;
	    imported: boolean;
	    installedAgents?: string[];
	
	    static createFrom(source: any = {}) {
	        return new StarSubagentEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.color = source["color"];
	        this.emoji = source["emoji"];
	        this.vibe = source["vibe"];
	        this.path = source["path"];
	        this.subPath = source["subPath"];
	        this.repoUrl = source["repoUrl"];
	        this.repoName = source["repoName"];
	        this.source = source["source"];
	        this.imported = source["imported"];
	        this.installedAgents = source["installedAgents"];
	    }
	}
	export class SubagentInstallTarget {
	    agentName: string;
	    displayName?: string;
	    agentKind?: string;
	    hostId?: string;
	    hostName?: string;
	    isLocal: boolean;
	    hostState?: string;
	    dir: string;
	    dirExists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SubagentInstallTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.displayName = source["displayName"];
	        this.agentKind = source["agentKind"];
	        this.hostId = source["hostId"];
	        this.hostName = source["hostName"];
	        this.isLocal = source["isLocal"];
	        this.hostState = source["hostState"];
	        this.dir = source["dir"];
	        this.dirExists = source["dirExists"];
	    }
	}
	export class SubagentSourceInfo {
	    configLang: string;
	    effectiveLang: string;
	    repoUrl: string;
	    repoName: string;
	
	    static createFrom(source: any = {}) {
	        return new SubagentSourceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configLang = source["configLang"];
	        this.effectiveLang = source["effectiveLang"];
	        this.repoUrl = source["repoUrl"];
	        this.repoName = source["repoName"];
	    }
	}

}

export namespace orchestration {
	
	export class InstallNameConflict {
	    agentName: string;
	    existingSkillId: string;
	    existingCategory: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallNameConflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.existingSkillId = source["existingSkillId"];
	        this.existingCategory = source["existingCategory"];
	    }
	}
	export class InstallSkillResult {
	    Results: domain.InstallResult[];
	    Conflicts: InstallNameConflict[];
	
	    static createFrom(source: any = {}) {
	        return new InstallSkillResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Results = this.convertValues(source["Results"], domain.InstallResult);
	        this.Conflicts = this.convertValues(source["Conflicts"], InstallNameConflict);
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
	export class SkillInstallStatusEntry {
	    agentName: string;
	    dir: string;
	    dirExists: boolean;
	    installed: boolean;
	    mode?: string;
	    unmanagedExists: boolean;
	    foreignLink: boolean;
	    nameConflict: boolean;
	    conflictSkillId?: string;
	    outdated?: boolean;
	    displayName?: string;
	    agentKind?: string;
	    hostId?: string;
	    hostName?: string;
	    hostState?: string;
	    isLocal: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SkillInstallStatusEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agentName = source["agentName"];
	        this.dir = source["dir"];
	        this.dirExists = source["dirExists"];
	        this.installed = source["installed"];
	        this.mode = source["mode"];
	        this.unmanagedExists = source["unmanagedExists"];
	        this.foreignLink = source["foreignLink"];
	        this.nameConflict = source["nameConflict"];
	        this.conflictSkillId = source["conflictSkillId"];
	        this.outdated = source["outdated"];
	        this.displayName = source["displayName"];
	        this.agentKind = source["agentKind"];
	        this.hostId = source["hostId"];
	        this.hostName = source["hostName"];
	        this.hostState = source["hostState"];
	        this.isLocal = source["isLocal"];
	    }
	}

}

export namespace shellsettings {
	
	export class ProxyConfig {
	    mode: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new ProxyConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.url = source["url"];
	    }
	}

}

export namespace skills {
	
	export class InstalledSkillEntry {
	    id: string;
	    name: string;
	    path: string;
	    category: string;
	    source: string;
	    sourceUrl: string;
	    sourceSubPath: string;
	    sourceSha: string;
	    latestSha: string;
	    updatable: boolean;
	    pushed: boolean;
	    pushedAgents: string[];
	    installedAgents: string[];
	    installedModes: Record<string, string>;
	    outdatedRemoteTargets?: string[];
	    // Go type: time
	    installedAt: any;
	    lastUpdateError?: string;
	    // Go type: time
	    lastUpdateErrorAt?: any;
	
	    static createFrom(source: any = {}) {
	        return new InstalledSkillEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.category = source["category"];
	        this.source = source["source"];
	        this.sourceUrl = source["sourceUrl"];
	        this.sourceSubPath = source["sourceSubPath"];
	        this.sourceSha = source["sourceSha"];
	        this.latestSha = source["latestSha"];
	        this.updatable = source["updatable"];
	        this.pushed = source["pushed"];
	        this.pushedAgents = source["pushedAgents"];
	        this.installedAgents = source["installedAgents"];
	        this.installedModes = source["installedModes"];
	        this.outdatedRemoteTargets = source["outdatedRemoteTargets"];
	        this.installedAt = this.convertValues(source["installedAt"], null);
	        this.lastUpdateError = source["lastUpdateError"];
	        this.lastUpdateErrorAt = this.convertValues(source["lastUpdateErrorAt"], null);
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
	export class StarSkillEntry {
	    name: string;
	    path: string;
	    subPath: string;
	    repoUrl: string;
	    repoName: string;
	    source: string;
	    logicalKey: string;
	    installed: boolean;
	    imported: boolean;
	    updatable: boolean;
	    pushed: boolean;
	    pushedAgents: string[];
	    installedAgents: string[];
	
	    static createFrom(source: any = {}) {
	        return new StarSkillEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.subPath = source["subPath"];
	        this.repoUrl = source["repoUrl"];
	        this.repoName = source["repoName"];
	        this.source = source["source"];
	        this.logicalKey = source["logicalKey"];
	        this.installed = source["installed"];
	        this.imported = source["imported"];
	        this.updatable = source["updatable"];
	        this.pushed = source["pushed"];
	        this.pushedAgents = source["pushedAgents"];
	        this.installedAgents = source["installedAgents"];
	    }
	}

}

export namespace vault {
	
	export class Status {
	    initialized: boolean;
	    unlocked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.initialized = source["initialized"];
	        this.unlocked = source["unlocked"];
	    }
	}

}

