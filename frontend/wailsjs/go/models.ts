export namespace encode {
	
	export class Settings {
	    bitrateKbps: number;
	    crf: number;
	    preset: string;
	    maxHeight: number;
	    hdrMode: string;
	    encoder: string;
	    audioMode: string;
	    audioBitrateKbps: number;
	    sampleRate: number;
	    outputDir: string;
	    nameTemplate: string;
	    concurrency: number;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bitrateKbps = source["bitrateKbps"];
	        this.crf = source["crf"];
	        this.preset = source["preset"];
	        this.maxHeight = source["maxHeight"];
	        this.hdrMode = source["hdrMode"];
	        this.encoder = source["encoder"];
	        this.audioMode = source["audioMode"];
	        this.audioBitrateKbps = source["audioBitrateKbps"];
	        this.sampleRate = source["sampleRate"];
	        this.outputDir = source["outputDir"];
	        this.nameTemplate = source["nameTemplate"];
	        this.concurrency = source["concurrency"];
	    }
	}

}

export namespace framedetect {
	
	export class FrameReport {
	    nbFrames: number;
	    estimated: boolean;
	    fps: number;
	    computedFps: number;
	    rFrameRate: string;
	    avgFrameRate: string;
	    isVfr: boolean;
	    duration: number;
	    keyframes: number[];
	    keyframeCount: number;
	    avgKeyframeInterval: number;
	    maxKeyframeInterval: number;
	
	    static createFrom(source: any = {}) {
	        return new FrameReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nbFrames = source["nbFrames"];
	        this.estimated = source["estimated"];
	        this.fps = source["fps"];
	        this.computedFps = source["computedFps"];
	        this.rFrameRate = source["rFrameRate"];
	        this.avgFrameRate = source["avgFrameRate"];
	        this.isVfr = source["isVfr"];
	        this.duration = source["duration"];
	        this.keyframes = source["keyframes"];
	        this.keyframeCount = source["keyframeCount"];
	        this.avgKeyframeInterval = source["avgKeyframeInterval"];
	        this.maxKeyframeInterval = source["maxKeyframeInterval"];
	    }
	}

}

export namespace loudness {
	
	export class Report {
	    meanDb: number;
	    maxDb: number;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.meanDb = source["meanDb"];
	        this.maxDb = source["maxDb"];
	    }
	}

}

export namespace main {
	
	export class EnvView {
	    title: string;
	    ok: boolean;
	    ffmpeg: string;
	    ffprobe: string;
	    source: string;
	    version: string;
	    error: string;
	    hwEncoders: string[];
	
	    static createFrom(source: any = {}) {
	        return new EnvView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.ok = source["ok"];
	        this.ffmpeg = source["ffmpeg"];
	        this.ffprobe = source["ffprobe"];
	        this.source = source["source"];
	        this.version = source["version"];
	        this.error = source["error"];
	        this.hwEncoders = source["hwEncoders"];
	    }
	}
	export class FrameDetectView {
	    info?: probe.MediaInfo;
	    frame?: framedetect.FrameReport;
	
	    static createFrom(source: any = {}) {
	        return new FrameDetectView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.info = this.convertValues(source["info"], probe.MediaInfo);
	        this.frame = this.convertValues(source["frame"], framedetect.FrameReport);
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
	export class RulesStatusView {
	    available: boolean;
	    source: string;
	    version: number;
	    fetchedAt: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new RulesStatusView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.source = source["source"];
	        this.version = source["version"];
	        this.fetchedAt = source["fetchedAt"];
	        this.error = source["error"];
	    }
	}
	export class ValidateView {
	    path: string;
	    report?: validate.Report;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ValidateView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.report = this.convertValues(source["report"], validate.Report);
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

export namespace probe {
	
	export class AudioStream {
	    index: number;
	    codec: string;
	    profile: string;
	    channels: number;
	    channelLayout: string;
	    bitRate: number;
	    sampleRate: number;
	    default: boolean;
	    language: string;
	    title: string;
	
	    static createFrom(source: any = {}) {
	        return new AudioStream(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.codec = source["codec"];
	        this.profile = source["profile"];
	        this.channels = source["channels"];
	        this.channelLayout = source["channelLayout"];
	        this.bitRate = source["bitRate"];
	        this.sampleRate = source["sampleRate"];
	        this.default = source["default"];
	        this.language = source["language"];
	        this.title = source["title"];
	    }
	}
	export class VideoStream {
	    index: number;
	    codec: string;
	    profile: string;
	    codecTag: string;
	    width: number;
	    height: number;
	    pixFmt: string;
	    bitDepth: number;
	    colorTransfer: string;
	    colorPrimaries: string;
	    isHdr: boolean;
	    isDolbyVision: boolean;
	    fps: number;
	    rFrameRate: string;
	    avgFrameRate: string;
	    isVfr: boolean;
	    nbFrames: number;
	    rotation: number;
	    duration: number;
	
	    static createFrom(source: any = {}) {
	        return new VideoStream(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.codec = source["codec"];
	        this.profile = source["profile"];
	        this.codecTag = source["codecTag"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.pixFmt = source["pixFmt"];
	        this.bitDepth = source["bitDepth"];
	        this.colorTransfer = source["colorTransfer"];
	        this.colorPrimaries = source["colorPrimaries"];
	        this.isHdr = source["isHdr"];
	        this.isDolbyVision = source["isDolbyVision"];
	        this.fps = source["fps"];
	        this.rFrameRate = source["rFrameRate"];
	        this.avgFrameRate = source["avgFrameRate"];
	        this.isVfr = source["isVfr"];
	        this.nbFrames = source["nbFrames"];
	        this.rotation = source["rotation"];
	        this.duration = source["duration"];
	    }
	}
	export class MediaInfo {
	    path: string;
	    format: string;
	    duration: number;
	    bitRate: number;
	    size: number;
	    video?: VideoStream;
	    audios: AudioStream[];
	
	    static createFrom(source: any = {}) {
	        return new MediaInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.format = source["format"];
	        this.duration = source["duration"];
	        this.bitRate = source["bitRate"];
	        this.size = source["size"];
	        this.video = this.convertValues(source["video"], VideoStream);
	        this.audios = this.convertValues(source["audios"], AudioStream);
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

export namespace runner {
	
	export class Job {
	    id: string;
	    kind?: string;
	    inputPath: string;
	    outputPath: string;
	    clipStart?: number;
	    clipEnd?: number;
	    status: string;
	    progress: number;
	    speed: string;
	    eta: string;
	    err: string;
	    info?: probe.MediaInfo;
	
	    static createFrom(source: any = {}) {
	        return new Job(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.inputPath = source["inputPath"];
	        this.outputPath = source["outputPath"];
	        this.clipStart = source["clipStart"];
	        this.clipEnd = source["clipEnd"];
	        this.status = source["status"];
	        this.progress = source["progress"];
	        this.speed = source["speed"];
	        this.eta = source["eta"];
	        this.err = source["err"];
	        this.info = this.convertValues(source["info"], probe.MediaInfo);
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

export namespace update {
	
	export class CheckResult {
	    configured: boolean;
	    hasUpdate: boolean;
	    current: string;
	    latest: string;
	    notes: string;
	    size: number;
	    assetName: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new CheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configured = source["configured"];
	        this.hasUpdate = source["hasUpdate"];
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.notes = source["notes"];
	        this.size = source["size"];
	        this.assetName = source["assetName"];
	        this.error = source["error"];
	    }
	}

}

export namespace validate {
	
	export class Result {
	    ruleId: string;
	    type: string;
	    level: string;
	    status: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.type = source["type"];
	        this.level = source["level"];
	        this.status = source["status"];
	        this.message = source["message"];
	    }
	}
	export class Report {
	    path: string;
	    version: number;
	    note?: string;
	    passed: boolean;
	    errorCount: number;
	    warnCount: number;
	    results: Result[];
	    // Go type: time
	    fetchedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.version = source["version"];
	        this.note = source["note"];
	        this.passed = source["passed"];
	        this.errorCount = source["errorCount"];
	        this.warnCount = source["warnCount"];
	        this.results = this.convertValues(source["results"], Result);
	        this.fetchedAt = this.convertValues(source["fetchedAt"], null);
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

