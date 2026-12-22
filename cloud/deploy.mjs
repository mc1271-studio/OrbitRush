// Dedicated Worker. No secrets are written to disk. The custom domain must be
// unused, or already mapped to this exact service, before any publish.
import {readFile,writeFile,unlink} from 'node:fs/promises';
import {spawnSync} from 'node:child_process';
import {resolve} from 'node:path';
const env=process.env;
const template=JSON.parse(await readFile('wrangler.jsonc','utf8'));
const local='wrangler.local.json';
const name='play.mc1271.dpdns.org';
const args=process.argv.slice(2);
if(args.some(a=>!['--custom','--dry-run'].includes(a))) throw Error('Use --custom and/or --dry-run');
const dry=args.includes('--dry-run');
const custom=args.includes('--custom');
if(!dry || env.ORBIT_D1_ID){
  if(!/^[\da-f]{8}-[\da-f]{4}-[\da-f]{4}-[\da-f]{4}-[\da-f]{12}$/i.test(env.ORBIT_D1_ID||'')) throw Error('Set ORBIT_D1_ID from wrangler d1 create orbitrush');
  template.d1_databases[0].database_id=env.ORBIT_D1_ID;
}
async function cf(path) {
  const r=await fetch('https://api.cloudflare.com/client/v4/'+path,{
    redirect:'error',headers:{Authorization:'Bearer '+env.CLOUDFLARE_API_TOKEN}
  });
  if(!r.ok)throw Error('Cloudflare preflight failed: '+r.status);
  const payload=await r.json();
  if(!payload.success||!Array.isArray(payload.result))throw Error('Unknown Cloudflare response');
  return payload.result;
}
if(custom){
  template.workers_dev=false;
  template.routes=[{pattern:name,custom_domain:true}];
  if(!dry) {
    const account=env.CLOUDFLARE_ACCOUNT_ID,zone=env.ORBIT_ZONE_ID;
    if(![account,zone].every(v=>/^[0-9a-f]{32}$/i.test(v||'')) || !env.CLOUDFLARE_API_TOKEN)
      throw Error('Set CLOUDFLARE_ACCOUNT_ID, ORBIT_ZONE_ID and CLOUDFLARE_API_TOKEN');
    const domains=await cf('accounts/'+account+'/workers/domains?hostname='+name);
    const records=await cf('zones/'+zone+'/dns_records?name='+name);
    const current=domains.filter(d=>d.hostname===name);
    if(current.some(d=>d.service!==template.name || d.zone_id!==zone) || (!current.length && records.length))
      throw Error('Hostname in use. Refusing to replace another DNS record or service.');
  }
}
function wrangler(...args){
  const r=spawnSync(process.execPath,[resolve('node_modules/wrangler/bin/wrangler.js'),...args,'--config',local],{
    stdio:'inherit',env:{...env,WRANGLER_SEND_METRICS:'false'}
  });
  if(r.status!==0) throw Error('Wrangler failed. Check the operation above.');
}
await writeFile(local,JSON.stringify(template,null,2),{flag:'wx'});
try{
  if(!dry)wrangler('d1','migrations','apply','orbitrush','--remote');
  wrangler('deploy','--keep-vars',...(dry?['--dry-run']:[]));
} finally {await unlink(local);}
