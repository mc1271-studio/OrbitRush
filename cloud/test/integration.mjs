import {Miniflare,convertV4MiniflareOptions,Response as MFResponse} from 'miniflare';
import {WebSocket} from 'ws';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {randomBytes,createHash} from 'node:crypto';
import {once} from 'node:events';
const fixture=process.argv.includes('--fixture');
const useMcMail=process.argv.includes('--mc1271-mail'), useNative=process.argv.includes('--native-mail'), useBrevo=process.argv.includes('--brevo-mail'), mcKey= randomBytes(32).toString('hex');
const secret=()=>randomBytes(32).toString('hex'), admin=secret();
const origin='https://mock.orbit.test', inbox=new Map(),messages=[];
let outboundCalls=0;
const pilotList=['one','two','pilot0','pilot1','pilot2','pilot3','pilot4','pilot5','pilot6','inbox','failed','lockout','expired'].map(n=>n+'@example.test').join(',');
const mf=new Miniflare(convertV4MiniflareOptions({
  host:'127.0.0.1',port:fixture?18771:0,modules:[...(useNative?['test/native-mail-worker.mjs']:[]),...['worker','shared','auth','race'].map(name=>'src/'+name+'.mjs')].map(path=>({type:'ESModule',path})),
  compatibilityDate:'2026-06-01',d1Databases:{DB:'orbit-test-'+secret().slice(0,12)},
  durableObjects:{ROOMS:{className:'RaceRoom',useSQLite:true},POOLS:{className:'MatchPool',useSQLite:true}},
  bindings:{
    PUBLIC_ORIGIN:origin,ADMIN_KEY:admin,OTP_SECRET:secret(),
    GOOGLE_CLIENT_ID:'mock',GOOGLE_CLIENT_SECRET:secret(),MICROSOFT_CLIENT_ID:'mock',MICROSOFT_CLIENT_SECRET:secret(),
    ...(useMcMail?{MAIL_PROVIDER:'mc1271',MC1271_MAIL_KEY:mcKey}:useNative?{MAIL_PROVIDER:'cloudflare',MAIL_PILOT_ALLOWLIST:pilotList}:useBrevo?{MAIL_PROVIDER:'brevo',MAIL_PILOT_ALLOWLIST:pilotList,MAIL_FROM:'help@example.test',BREVO_API_KEY:mcKey}:{RESEND_API_KEY:secret(),MAIL_FROM:'help@example.test'}),FEEDBACK_TO:'inbox@example.test'
  },
  async outboundService(req){
    outboundCalls++;
    const url=new URL(req.url);
    if(url.hostname==='mail-api.mc1271.dpdns.org'){
      assert.equal(useMcMail,true);
      assert.equal(url.pathname,'/v1/send');
      assert.equal(req.headers.get('Authorization'),'Bearer '+mcKey);
      const body=await req.json();
      assert.match(body.requestId,/^[0-9a-f-]{36}$/);
      if(body.template==='otp'){
        assert.equal(body.ttlSeconds,600);
        assert.match(body.code,/^\d{6}$/);
        assert.deepEqual(Object.keys(body).sort(),['code','requestId','template','to','ttlSeconds']);
        inbox.set(body.to,body.code);
        messages.push({to:[body.to],text:body.code});
        if(fixture)console.log('TEST OTP',body.to,body.code);
      }else{
        assert.equal(body.template,'feedback');
        assert.deepEqual(Object.keys(body).sort(),['requestId','template','text']);
        messages.push({to:['inbox@example.test'],text:body.text});
      }
      return MFResponse.json({ok:true,id:crypto.randomUUID(),status:'queued'},{status:202});
    }
    if(url.hostname==='native-mail-fixture.test'||url.hostname==='api.brevo.com'){
      assert.ok(useNative||useBrevo);
      const raw=await req.json();
      if(useNative)assert.equal(raw.from,'verify@notify.mc1271.dpdns.org');
      if(useBrevo){assert.equal(url.pathname,'/v3/smtp/email');assert.equal(req.headers.get('api-key'),mcKey);}
      const mail=useNative?{to:[raw.to],text:raw.text}:{to:[raw.to[0].email],text:raw.textContent};
      assert.ok(pilotList.split(',').includes(mail.to[0]));
      if(mail.to[0]==='failed@example.test')return MFResponse.json({error:'reject'},{status:429});
      messages.push(mail);
      const code=/\n(\d{6})\n/.exec(mail.text)?.[1];
      if(code)inbox.set(mail.to[0],code);
      return MFResponse.json({messageId:'mock-'+secret()},{status:useBrevo?201:200});
    }
    if(url.hostname==='api.resend.com'){
      assert.equal(useMcMail||useNative||useBrevo,false);
      const mail=await req.json();
      messages.push(mail);
      const code=/\n(\d{6})\n/.exec(mail.text)?.[1];
      if(code){
        inbox.set(mail.to[0],code);
        if(fixture)console.log('TEST OTP',mail.to[0],code);
      }
      return MFResponse.json({id:secret()});
    }
    if(['oauth2.googleapis.com','login.microsoftonline.com'].includes(url.hostname))
      return MFResponse.json({access_token:'fake'});
    if(url.hostname==='openidconnect.googleapis.com') return MFResponse.json({sub:'fake-google'});
    if(url.hostname==='graph.microsoft.com') return MFResponse.json({id:'fake-microsoft'});
    throw new Error('Blocked unexpected network request');
  }
}));
try{
  const url=(await mf.ready).origin;
  const db=await mf.getD1Database('DB');
  const schema=await readFile('./migrations/0001_orbit.sql','utf8');
  for(const s of schema.split(';')) if(s.trim()) await db.prepare(s.trim()).run();
  const dispatch=(path,body,token,method=body?'POST':'GET')=>fetch(url+'/v1/'+path,{method,headers:{'Content-Type':'application/json',...(token?{Authorization:'Bearer '+token}:{})},body:body?JSON.stringify(body):undefined});
  const call=async(path,data,token,status=200,method)=>{
    const response=await dispatch(path,data,token,method);
    const content=await response.text();
    assert.equal(response.status,status,path);
    return JSON.parse(content);
  };
  assert.equal((await call('health')).email,true);
  if(fixture){
    console.log('READY',url);
    const hold=setInterval(()=>{},60000); await once(process,'SIGTERM'); clearInterval(hold);
  } else {
    await testPass({call,db});
    await tests({call,dispatch,url});
    await testOAuth();
    if(useNative||useBrevo)await testMailGuard(call,db);
  }
}finally {await mf.dispose()}

async function tests({call,dispatch,url}){
  const register=async email=>{
    await call('email/start',{email});
    const code=inbox.get(email);
    assert.match(code,/^\d{6}$/);
    const pair=await Promise.all([1,2].map(()=>dispatch('email/verify',{email,code})));
    assert.deepEqual(pair.map(v=>v.status).sort(),[200,401]);
    return pair.find(v=>v.ok).json();
  };
  const a=await register('one@example.test'), b=await register('two@example.test');
  await call('me',undefined,null,401);
  await call('me',{name:'测试 Pilot',avatar:11},a.token,200,'PUT');
  await call('me',{name:'test',avatar:12},a.token,400,'PUT');
  assert.equal((await call('me',undefined,a.token)).avatar,11);
  await call('save',{revision:0,save:{CreditsG:200}},a.token,200,'PUT');
  await call('save',{revision:0,save:{CreditsG:100}},a.token,409,'PUT');
  assert.equal((await call('save',undefined,a.token)).save.CreditsG,200);
  assert.equal((await call('save',undefined,b.token)).save,null);
  await call('feedback',{message:'hello'},a.token);
  assert.equal(messages.at(-1).to[0],'inbox@example.test');
  await call('report',{target:b.id,reason:'spam'},a.token,200);
  await call('admin/reports',undefined,a.token,401);
  assert.equal((await call('admin/reports',undefined,admin)).reports[0].target,b.id);
  console.log('PASS signup, OTP replay, profile, save conflicts, isolation, feedback, reports');
  await testRace(url,[a,b]);
  const group=await Promise.all(Array.from({length:7},(_,i)=>register('pilot'+i+'@example.test')));
  await splitRace(url,[a,b,...group],call);
  await call('admin/ban',{target:b.id,banned:true},admin);
  await call('me',undefined,b.token,403);
  await call('admin/ban',{target:b.id,banned:false},admin);
  await call('me',undefined,b.token);
  await call('logout',{},b.token);
  await call('me',undefined,b.token,401);
  console.log('PASS ban, unban, logout');
}
async function testRace(url,[a,b]){
  const open=p=>new WebSocket(url.replace('http:','ws:')+'/v1/race?level=3&difficulty=1&region=apac',{headers:{Authorization:'Bearer '+p.token}});
  const timeout=setTimeout(()=>{throw new Error('WS timeout')},20000);
  const x=open(a), y=open(b);
  try{
    const event=(ws,type)=>new Promise((resolve,reject)=>{
      const listen=v=>{const e=JSON.parse(v.toString());if(e.type===type){ws.off('message',listen); resolve(e);}};
      ws.on('message',listen); ws.once('error',reject);
    });
    const [left,right]=await Promise.all([event(x,'start'),event(y,'start')]);
    assert.equal(left.room,right.room);
    assert.equal(left.players.length,2);
    const received=event(y,'state'),pong=event(x,'pong');
    x.send(JSON.stringify({type:'ping',ts:13}));
    x.send(JSON.stringify({type:'state',state:{X:4,Y:0,HP:3,Hits:1,Distance:44,Score:7,Plane:9,Paint:17,Done:false,Win:false}}));
    assert.equal((await received).id,a.id);
    assert.equal((await pong).ts,13);
    console.log('PASS real WebSockets, matchmaking, state, ping');
  } finally {x.close();y.close();clearTimeout(timeout)}
}
async function testOAuth(){
  const run=async(path,data,headers={})=>{
    const answer=await mf.dispatchFetch(origin+path,{method:data?'POST':'GET',headers:{'Content-Type':'application/json',...headers},body:data?JSON.stringify(data):undefined,redirect:'manual'});
    return answer;
  };
  for(const provider of ['google','microsoft']){
    const pending=await (await run('/v1/oauth/start',{provider})).json();
    const next=await run('/v1/oauth/continue'+new URL(pending.url).search,null,{'Sec-Fetch-Site':'same-origin'});
    assert.equal(next.status,302);
    const verifier=next.headers.get('Set-Cookie').split(';')[0];
    const state=new URL(next.headers.get('Location')).searchParams.get('state');
    const denied='/v1/oauth/callback/'+provider+'?error=access_denied&error_description=do_not_reflect&state='+state;
    const before=outboundCalls;
    const wrongProvider=denied.replace('/'+provider+'?',provider==='google'?'/microsoft?':'/google?');
    for(const [path,headers,status] of [
      [denied,{},400],
      [denied,{cookie:'__Host-orbit='+secret()},401],
      [denied.replace(state,secret()),{cookie:verifier},401],
      [denied.replace(state,'bad'),{cookie:verifier},400],
      [wrongProvider,{cookie:verifier},401],
      [denied+'&state='+state,{cookie:verifier},400],
      [denied+'&code=fake',{cookie:verifier},400]
    ]) {
      const refusal=await run(path,null,headers);
      assert.equal(refusal.status,status);
      assert.equal(refusal.headers.get('Set-Cookie'),null);
    }
    const stillWaiting=await run('/v1/oauth/poll',{device:pending.device});
    assert.deepEqual(await stillWaiting.json(),{pending:true});
    const cancelled=await run(denied,null,{cookie:verifier});
    assert.equal(cancelled.status,200);
    assert.match(cancelled.headers.get('Set-Cookie'),/^__Host-orbit=;.*Max-Age=0/);
    const html=await cancelled.text();
    assert.match(html,/已取消登录/);
    assert.match(html,/Sign-in cancelled/);
    assert.doesNotMatch(html,/do_not_reflect/);
    const closed=await run('/v1/oauth/poll',{device:pending.device});
    assert.equal(closed.status,401);
    assert.deepEqual(await closed.json(),{error:'expired'});
    assert.equal((await run(denied,null,{cookie:verifier})).status,401);
    const late='/v1/oauth/callback/'+provider+'?code=fake&state='+state;
    assert.equal((await run(late,null,{cookie:verifier})).status,401);
    assert.equal(outboundCalls,before);
    const start=await run('/v1/oauth/start',{provider});
    assert.equal(start.status,200);
    const {url,device}=await start.json();
    const browser=new URL(url);
    const wait=await run('/v1/oauth/poll',{device});
    assert.deepEqual(await wait.json(),{pending:true});
    const consent=await run(browser.pathname+browser.search);
    assert.equal(consent.status,200);
    const formPolicy=consent.headers.get('Content-Security-Policy').split(';').find(x=>x.trim().startsWith('form-action ')).trim();
    assert.equal(formPolicy,provider==='google' ? "form-action 'self' https://accounts.google.com" : "form-action 'self' https://login.microsoftonline.com https://login.live.com");
    assert.equal((await run('/v1/oauth/continue'+browser.search,null,{'Sec-Fetch-Site':'cross-site'})).status,403);
    const redirect=await run('/v1/oauth/continue'+browser.search,null,{'Sec-Fetch-Site':'same-origin'});
    assert.equal(redirect.status,302);
    const auth=new URL(redirect.headers.get('Location')),cookie=redirect.headers.get('Set-Cookie').split(';')[0];
    assert.equal(auth.origin,provider==='google'?'https://accounts.google.com':'https://login.microsoftonline.com');
    assert.equal(auth.searchParams.get('code_challenge_method'),'S256');
    assert.equal((await run(browser.pathname+browser.search)).status,401);
    const callback='/v1/oauth/callback/'+provider+'?code=fake&state='+auth.searchParams.get('state');
    const bad=await run(callback);
    assert.equal(bad.status,400);
    const good=await run(callback,null,{cookie});
    assert.equal(good.status,200);
    assert.equal((await run(callback,null,{cookie})).status,401);
    const done=await run('/v1/oauth/poll',{device});
    assert.match((await done.json()).token,/^[a-f0-9]{64}$/);
    assert.equal((await run('/v1/oauth/poll',{device})).status,401);
  }
  console.log('PASS mocked Google/Microsoft exchange, PKCE challenge, cookie, bound cancellation, rejection and single-use checks');
}
async function splitRace(url,group,call) {
  const peers=[], started=[], lobbies=[];
  const timer=setTimeout(()=>{throw new Error('Split room timeout')},30000);
  function open(p){
    const ws=new WebSocket(url.replace('http:','ws:')+'/v1/race?level=1&difficulty=0&region=weur',{headers:{Authorization:'Bearer '+p.token}});
    peers.push(ws);
    const wait=type=>new Promise((resolve,reject)=>{
      ws.on('message',raw=>{ const event=JSON.parse(raw.toString()); if(event.type===type)resolve(event) });
      ws.once('error',reject);
    });
    started.push(wait('start'));lobbies.push(wait('lobby'));
  }
  try{
    for(const p of group.slice(0,8)) open(p);
    const events=await Promise.all(started);
    for(const e of events){
      assert.equal(e.players.length,8);
      assert.equal(e.room,events[0].room);
    }
    open(group[8]);
    const next=await lobbies.at(-1);
    assert.notEqual(next.room,events[0].room);
    assert.equal(next.players.length,1);
    const closed=once(peers[0],'close');
    peers[0].send(JSON.stringify({type:'state',state:{X:-50000}}));
    assert.equal((await closed)[0],1008);
    console.log('PASS full 8-player room, automatic overflow room and invalid snapshot rejection');
    const banned=once(peers[8],'close');
    await call('admin/ban',{target:group[8].id,banned:true},admin);
    assert.equal((await banned)[0],1008);
    console.log('PASS existing WebSocket disconnected after moderator ban');
  } finally {for(const ws of peers)ws.close();clearTimeout(timer)}
}

async function testPass({call,db}) {
  assert.equal((await call('health')).orbit,true);
  const first=await call('orbit/register',{});
  assert.deepEqual(Object.keys(first).sort(),['avatar','id','key','name','token']);
  assert.ok(/^[0-9a-f]{64}$/.test(first.key) && first.key!==first.token);
  const row=await db.prepare('SELECT principal FROM pilots WHERE id=?').bind(first.id).first();
  assert.ok(row.principal==='orbit:'+createHash('sha256').update('orbitrush-pass-v1:'+first.key).digest('hex'));
  await call('save',{revision:0,save:{CreditsG:125}},first.token,200,'PUT');
  await call('logout',{},first.token);
  const again=await call('orbit/login',{key:first.key});
  assert.deepEqual(Object.keys(again).sort(),['avatar','id','name','token']);
  assert.equal(again.id,first.id);
  assert.ok(first.token!==again.token);
  assert.equal((await call('save',undefined,again.token)).save.CreditsG,125);
  await call('orbit/login',{key:first.token},null,401);
  await call('orbit/login',{key:'short'},null,401);
  await call('orbit/login',{key:secret()},null,401);
  assert.equal((await db.prepare('SELECT COUNT(*) n FROM pilots').first()).n,1);
  await call('admin/ban',{target:first.id,banned:true},admin);
  await call('orbit/login',{key:first.key},null,403);
  await call('me',undefined,again.token,403);
  await call('admin/ban',{target:first.id,banned:false},admin);
  await call('orbit/login',{key:first.key});
  for(let i=1;i<12;i++) await call('orbit/register',{});
  await call('orbit/register',{},null,429);
  for(let i=6;i<60;i++) await call('orbit/login',{key:secret()},null,401);
  await call('orbit/login',{key:first.key},null,429);
  console.log('PASS Orbit Pass registration, credential storage, restore, invalid key, bans and independent IP limits');
}

async function testMailGuard(call,db) {
  const before=messages.length,oldCalls=outboundCalls;
  await call('email/start',{email:'outside@example.test'},null,403);
  assert.equal(messages.length,before);assert.equal(outboundCalls,oldCalls);
  await db.prepare('DELETE FROM limits').run();
  await call('email/start',{email:'failed@example.test'},null,502);
  const invalidCode=await db.prepare('SELECT count(*) AS n FROM otp').first();
  assert.equal(invalidCode.n,0);
  const queued=await call('email/start',{email:'lockout@example.test'});
  assert.equal(queued.status,'queued');
  await call('email/start',{email:'lockout@example.test'},null,429);
  const code=inbox.get('lockout@example.test');
  const wrong=code==='000000'?'111111':'000000';
  for(let i=0;i<5;i++)await call('email/verify',{email:'lockout@example.test',code:wrong},null,401);
  await call('email/verify',{email:'lockout@example.test',code},null,401);
  await call('email/start',{email:'expired@example.test'});
  await db.prepare('UPDATE otp SET expires=0').run();
  await call('email/verify',{email:'expired@example.test',code:inbox.get('expired@example.test')},null,401);
  await db.prepare('DELETE FROM limits').run();
  const seconds=86400, expires=(Math.floor(Date.now()/1000/seconds)+1)*seconds;
  const key=createHash('sha256').update('mail-global-day|'+expires).digest('hex');
  await db.prepare('INSERT INTO limits(key,hits,expires) VALUES(?,?,?)').bind(key,100,expires).run();
  const previous=outboundCalls;
  await call('email/start',{email:'lockout@example.test'},null,429);
  assert.equal(outboundCalls,previous);
  console.log('PASS pilot recipient scope, failed-delivery OTP rollback, rate limits, 5-attempt lockout, expiry, global daily budget');
}