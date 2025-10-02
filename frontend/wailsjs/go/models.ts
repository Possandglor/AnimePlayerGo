export namespace main {
	
	export class Anime {
	    id: number;
	    shikimori_id: number;
	    name: string;
	    episodes: number;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new Anime(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.shikimori_id = source["shikimori_id"];
	        this.name = source["name"];
	        this.episodes = source["episodes"];
	        this.url = source["url"];
	    }
	}

}

