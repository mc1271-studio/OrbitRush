import {Miniflare,convertV4MiniflareOptions,Response as MFResponse} from 'miniflare';
import {WebSocket} from 'ws';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {randomBytes,createHash} from 'node:crypto';
import {once} from 'node:events';
const fixture=process.argv.includes('--fixture');
const secret=()=>randomBytes(32).toString('hex'), admin=secret();
const origin='https://mock.orbit.test', inbox=new Map(),messages=[];
let outboundCalls=0;
const mf=new Miniflare(convertV4MiniflareOptions({
  host:'127.0.0.1',port:fixture?18771:0,modules:['worker','shared','auth','race'].map(name=>({type:'ESModule',path:'src/'+name+'.mjs'})),
  compatibilityDate:'2026-06-01',d1Databases:{DB:'orbit-test'},
  durableObjects:{ROOMS:{className:'RaceRoom',useSQLite:true},POOLS:{className:'MatchPool',useSQLite:true}},
  bindings:{
    PUBLIC_ORIGIN:origin,ADMIN_KEY:admin,OTP_SECRET:secret(),
    GOOGLE_CLIENT_ID:'mock',GOOGLE_CLIENT_SECRET:secret(),MICROSOFT_CLIENT_ID:'mock',MICROSOFT_CLIENT_SECRET:secret(),
    RESEND_API_KEY:secret(),MAIL_FROM:'help@example.test',FEEDBACK_TO:'inbox@example.test'
  },
  async outboundService(req){
    outboundCalls++;
    const url=new URL(req.url);
    if(url.hostname==='api.resend.com'){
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
    const redirect=await run('/v1/oauth/continue'+browser.search,null,{'Sec-Fetch-Site':'same-origin'});
    assert.equal(redirect.status,302);
    const auth=new URL(redirect.headers.get('Location')),cookie=redirect.headers.get('Set-Cookie').split(';')[0];
    assert.equal(auth.searchParams.get('code_challenge_method'),'S256');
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
