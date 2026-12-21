export namespace app {
	
	export class CollectionStatus {
	    collecting: boolean;
	    lastRun?: number;
	    nextRun?: number;
	    lastStatus: string;
	
	    static createFrom(source: any = {}) {
	        return new CollectionStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.collecting = source["collecting"];
	        this.lastRun = source["lastRun"];
	        this.nextRun = source["nextRun"];
	        this.lastStatus = source["lastStatus"];
	    }
	}
	export class Settings {
	    intervalMinutes: number;
	    collectOnStart: boolean;
	    requestDelaySeconds: number;
	    dbPath: string;
	    dataDir: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.intervalMinutes = source["intervalMinutes"];
	        this.collectOnStart = source["collectOnStart"];
	        this.requestDelaySeconds = source["requestDelaySeconds"];
	        this.dbPath = source["dbPath"];
	        this.dataDir = source["dataDir"];
	    }
	}

}

export namespace storage {
	
	export class Activity {
	    productId: string;
	    name: string;
	    marketplace: string;
	    time: number;
	    price?: number;
	    status: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new Activity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.productId = source["productId"];
	        this.name = source["name"];
	        this.marketplace = source["marketplace"];
	        this.time = source["time"];
	        this.price = source["price"];
	        this.status = source["status"];
	        this.detail = source["detail"];
	    }
	}
	export class Price {
	    cents: number;
	    time: number;
	
	    static createFrom(source: any = {}) {
	        return new Price(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cents = source["cents"];
	        this.time = source["time"];
	    }
	}
	export class Product {
	    id: string;
	    url: string;
	    name: string;
	    marketplace: string;
	    imageUrl: string;
	    current?: Price;
	    minimum?: Price;
	    previous?: Price;
	    lastChecked?: number;
	    lastStatus: string;
	    lastDetail?: string;
	    removed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Product(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.url = source["url"];
	        this.name = source["name"];
	        this.marketplace = source["marketplace"];
	        this.imageUrl = source["imageUrl"];
	        this.current = this.convertValues(source["current"], Price);
	        this.minimum = this.convertValues(source["minimum"], Price);
	        this.previous = this.convertValues(source["previous"], Price);
	        this.lastChecked = source["lastChecked"];
	        this.lastStatus = source["lastStatus"];
	        this.lastDetail = source["lastDetail"];
	        this.removed = source["removed"];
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
	export class Sample {
	    time: number;
	    price?: number;
	    status: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new Sample(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.price = source["price"];
	        this.status = source["status"];
	        this.detail = source["detail"];
	    }
	}

}

