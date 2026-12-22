import {Miniflare,convertV4MiniflareOptions,Response as MFResponse} from 'miniflare';
import {DatabaseSync} from 'node:sqlite';
import {readFile} from 'node:fs/promises';
import {randomBytes,createHash} from 'node:crypto';
import assert from 'node:assert/strict';
const secret=()=>randomBytes(32).toString('hex');
const origin='https://orbitrush.example.test';
const providers=['cloudflare','brevo','mc1271','resend'];
for(const provider of providers){
 const DB=new DatabaseSync(':memory:');DB.exec(await readFile('./migrations/0001_orbit.sql','utf8'));
 const key=secret(), sent=[];const inbox=new Map();let attempts=0;
 const fixtureEmails=['one','failed','expired','locked','feedback'].map(n=>n+'@example.test').join(',');
 const mf=new Miniflare(convertV4MiniflareOptions({
  host:'127.0.0.1',port:0,modules:['test/mail-flow-fixture-worker.mjs',...['worker','shared','auth','race'].map(n=>'src/'+n+'.mjs')].map(path=>({type:'ESModule',path})),
  compatibilityDate:'2026-06-01',
  bindings:{PUBLIC_ORIGIN:origin,MAIL_PROVIDER:provider,MAIL_PILOT_ALLOWLIST:fixtureEmails,MAIL_FROM:'verified@example.test',OTP_SECRET:secret(),BREVO_API_KEY:key,MC1271_MAIL_KEY:key,RESEND_API_KEY:key,FEEDBACK_TO:'feedback@example.test',GOOGLE_CLIENT_ID:'fixture',GOOGLE_CLIENT_SECRET:secret(),MICROSOFT_CLIENT_ID:'fixture',MICROSOFT_CLIENT_SECRET:secret()},
  async outboundService(req){
   const url=new URL(req.url);
   if(url.hostname==='db-fixture.test'){
    const queries=await req.json();
    try {
      DB.exec('BEGIN');
      const results=queries.map(({query,args,method})=>{
       const stmt=DB.prepare(query);
       if(method==='first')return stmt.get(...args)??null;
       if(method==='all')return {results:stmt.all(...args)};
       if(/\bRETURNING\b/i.test(query))return {results:stmt.all(...args)};
       stmt.run(...args);return {results:[]};
      });
      DB.exec('COMMIT');return MFResponse.json(results);
    }catch(e){DB.exec('ROLLBACK');throw e;}
   }
   const raw=await req.json();attempts++;
   let to,text;
   if(url.hostname==='native-mail-fixture.test'&&provider==='cloudflare'){
    assert.equal(raw.from,'verify@notify.mc1271.dpdns.org');to=raw.to;text=raw.text;
   }else if(url.hostname==='api.brevo.com'&&provider==='brevo'){
    assert.equal(req.headers.get('api-key'),key);to=raw.to[0].email;text=raw.textContent;
   }else if(url.hostname==='mail-api.mc1271.dpdns.org'&&provider==='mc1271'){
    assert.equal(req.headers.get('Authorization'),'Bearer '+key);to=raw.template==='otp'?raw.to:'feedback@example.test';text=raw.template==='otp'?'\n'+raw.code+'\n':raw.text;
   }else if(url.hostname==='api.resend.com'&&provider==='resend'){
    assert.equal(req.headers.get('Authorization'),'Bearer '+key);to=raw.to[0];text=raw.text;
   }else throw Error('unexpected outbound provider');
   if(to==='failed@example.test')return MFResponse.json({error:'fixture reject'},{status:429});
   const code=/\n(\d{6})\n/.exec(text)?.[1];if(code)inbox.set(to,code);sent.push({to,text});
   return MFResponse.json({messageId:'fixture',id:'fixture',ok:true,status:'queued'},{status:provider==='brevo'?201:provider==='mc1271'?202:200});
  }
 }));
 try{
  await mf.ready;
  const run=(path,data,token,headers={})=>mf.dispatchFetch(origin+'/v1/'+path,{method:data?'POST':'GET',headers:{'Content-Type':'application/json',...(token?{Authorization:'Bearer '+token}:{}),...headers},body:data?JSON.stringify(data):undefined,redirect:'manual'});
  const call=async(path,data,status=200,token)=>{const r=await run(path,data,token);assert.equal(r.status,status,path);return r.json();};
  assert.equal((await call('health')).email,true);
  if(['cloudflare','brevo'].includes(provider)){
   const before=attempts;await call('email/start',{email:'outside@example.test'},403);assert.equal(attempts,before);
  }
  await call('email/start',{email:'failed@example.test'},502);assert.equal(DB.prepare('SELECT count(*) n FROM otp').get().n,0);
  const a=await call('email/start',{email:'one@example.test'});assert.equal(a.status,'queued');
  await call('email/start',{email:'one@example.test'},429);
  const pair=await Promise.all([run('email/verify',{email:'one@example.test',code:inbox.get('one@example.test')}),run('email/verify',{email:'one@example.test',code:inbox.get('one@example.test')})]);
  assert.deepEqual(pair.map(r=>r.status).sort(),[200,401]);
  const account=await pair.find(r=>r.ok).json();assert.ok(account.token);
  assert.equal((await call('me',null,200,account.token)).id,account.id);
  await call('feedback',{message:'test fixture'},200,account.token);assert.equal(sent.at(-1).to,'feedback@example.test');
  await call('email/start',{email:'locked@example.test'});
  const code=inbox.get('locked@example.test'),wrong=code==='000000'?'111111':'000000';
  for(let i=0;i<5;i++)await call('email/verify',{email:'locked@example.test',code:wrong},401);
  await call('email/verify',{email:'locked@example.test',code},401);
  await call('email/start',{email:'expired@example.test'});
  DB.exec('UPDATE otp SET expires=0');
  await call('email/verify',{email:'expired@example.test',code:inbox.get('expired@example.test')},401);
  DB.exec('DELETE FROM limits');
  const exp=(Math.floor(Date.now()/1000/86400)+1)*86400;
  DB.prepare('INSERT INTO limits(key,hits,expires) VALUES(?,?,?)').run(createHash('sha256').update('mail-global-day|'+exp).digest('hex'),100,exp);
  const before=attempts;await call('email/start',{email:'one@example.test'},429);assert.equal(attempts,before);
  for(const p of ['google','microsoft']){
   const {url}=await call('oauth/start',{provider:p});
   const ticket=new URL(url).search;
   const consent=await mf.dispatchFetch(url);
   assert.equal(consent.status,200);
   const formPolicy=consent.headers.get('content-security-policy').split(';').find(x=>x.trim().startsWith('form-action ')).trim();
   assert.equal(formPolicy,p==='google'?"form-action 'self' https://accounts.google.com":"form-action 'self' https://login.microsoftonline.com https://login.live.com");
   const cross=await run('oauth/continue'+ticket,null,null,{'Sec-Fetch-Site':'cross-site'});assert.equal(cross.status,403);
   const redirect=await run('oauth/continue'+ticket,null,null,{'Sec-Fetch-Site':'same-origin'});assert.equal(redirect.status,302);
   assert.equal(new URL(redirect.headers.get('Location')).origin,p==='google'?'https://accounts.google.com':'https://login.microsoftonline.com');
   assert.equal((await mf.dispatchFetch(url)).status,401);
  }
  console.log('PASS Miniflare Worker mail flow with SQLite-backed D1 fixture: '+provider+' — acceptance, recipient policy, OTP rollback, atomic replay prevention, 5-attempt lockout, expiry, global cap, authenticated feedback, OAuth CSP');
 }finally{await mf.dispose();DB.close();}
}
