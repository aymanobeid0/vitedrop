export namespace config {
	
	export class Config {
	    deviceId: string;
	    deviceName: string;
	    token: string;
	    inboxDir: string;
	    httpPort: number;
	    udpPort: number;
	    autoCopyText: boolean;
	    startWithWindows: boolean;
	    minimizeToTray: boolean;
	    contextMenuEnabled: boolean;
	    theme: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deviceId = source["deviceId"];
	        this.deviceName = source["deviceName"];
	        this.token = source["token"];
	        this.inboxDir = source["inboxDir"];
	        this.httpPort = source["httpPort"];
	        this.udpPort = source["udpPort"];
	        this.autoCopyText = source["autoCopyText"];
	        this.startWithWindows = source["startWithWindows"];
	        this.minimizeToTray = source["minimizeToTray"];
	        this.contextMenuEnabled = source["contextMenuEnabled"];
	        this.theme = source["theme"];
	    }
	}

}

export namespace history {
	
	export class Entry {
	    id: string;
	    kind: string;
	    direction: string;
	    title: string;
	    filePath?: string;
	    text?: string;
	    sizeBytes?: number;
	    speedMBs?: number;
	    chunks?: number;
	    sender?: string;
	    status: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.direction = source["direction"];
	        this.title = source["title"];
	        this.filePath = source["filePath"];
	        this.text = source["text"];
	        this.sizeBytes = source["sizeBytes"];
	        this.speedMBs = source["speedMBs"];
	        this.chunks = source["chunks"];
	        this.sender = source["sender"];
	        this.status = source["status"];
	        this.createdAt = source["createdAt"];
	    }
	}

}

export namespace main {
	
	export class AppState {
	    config: config.Config;
	    localIp: string;
	    allIps: string[];
	    peer: server.PeerInfo;
	    history: history.Entry[];
	    firewallOk: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], config.Config);
	        this.localIp = source["localIp"];
	        this.allIps = source["allIps"];
	        this.peer = this.convertValues(source["peer"], server.PeerInfo);
	        this.history = this.convertValues(source["history"], history.Entry);
	        this.firewallOk = source["firewallOk"];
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
	export class PairingInfo {
	    payload: server.PairingPayload;
	    qrImage: string;
	
	    static createFrom(source: any = {}) {
	        return new PairingInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.payload = this.convertValues(source["payload"], server.PairingPayload);
	        this.qrImage = source["qrImage"];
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
	export class SettingsPatch {
	    inboxDir?: string;
	    autoCopyText?: boolean;
	    startWithWindows?: boolean;
	    minimizeToTray?: boolean;
	    contextMenuEnabled?: boolean;
	    theme?: string;
	    deviceName?: string;
	
	    static createFrom(source: any = {}) {
	        return new SettingsPatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inboxDir = source["inboxDir"];
	        this.autoCopyText = source["autoCopyText"];
	        this.startWithWindows = source["startWithWindows"];
	        this.minimizeToTray = source["minimizeToTray"];
	        this.contextMenuEnabled = source["contextMenuEnabled"];
	        this.theme = source["theme"];
	        this.deviceName = source["deviceName"];
	    }
	}

}

export namespace server {
	
	export class PairingPayload {
	    app: string;
	    v: number;
	    ip: string;
	    port: number;
	    token: string;
	    deviceId: string;
	    deviceName: string;
	
	    static createFrom(source: any = {}) {
	        return new PairingPayload(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.app = source["app"];
	        this.v = source["v"];
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.token = source["token"];
	        this.deviceId = source["deviceId"];
	        this.deviceName = source["deviceName"];
	    }
	}
	export class PeerInfo {
	    connected: boolean;
	    name?: string;
	    ip?: string;
	    since?: string;
	
	    static createFrom(source: any = {}) {
	        return new PeerInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.name = source["name"];
	        this.ip = source["ip"];
	        this.since = source["since"];
	    }
	}

}

