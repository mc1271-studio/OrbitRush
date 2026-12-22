import {Miniflare,convertV4MiniflareOptions,Log,LogLevel} from 'miniflare';
const mf=new Miniflare(convertV4MiniflareOptions({host:'127.0.0.1',port:0,modules:true,script:'export default { fetch(){return new Response("ok")} }',compatibilityDate:'2026-06-01',d1Databases:{DB:'unique-'+Date.now()},d1Persist:'.test-d1-'+Date.now(),log:new Log(LogLevel.DEBUG)}));
try{await mf.ready;const db=await mf.getD1Database('DB');console.log(await db.prepare('CREATE TABLE t (k TEXT)').run());}finally{await mf.dispose()}
