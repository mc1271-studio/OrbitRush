import {bearer,bodyOf,digest,expect,feedbackAvailable,hasMail,HttpError,json,limit,mail,mailBudget,now,orbitAuth,publicInfo,sha256,stmt,text,user} from './shared.mjs';
import {configured,emailAuth,oauth} from './auth.mjs';
import {race} from './race.mjs';
export {MatchPool,RaceRoom} from './race.mjs';

async function admin(env,req,path,data) {
  const token=bearer(req);
  expect(env.ADMIN_KEY?.length>=32 && crypto.subtle.timingSafeEqual(await sha256(token),await sha256(env.ADMIN_KEY)),401,'unauthorized');
  if(req.method==='GET' && path==='/v1/admin/reports') {
    const before=Number(new URL(req.url).searchParams.get('before') || Number.MAX_SAFE_INTEGER);
    expect(Number.isSafeInteger(before) && before>0);
    const rows=await stmt(env,'SELECT r.id,r.reporter,r.target,r.reason,r.created,p.name,p.banned FROM reports r JOIN pilots p ON p.id=r.target WHERE r.id<? ORDER BY r.id DESC LIMIT 100',before).all();
    return json({reports:rows.results.map(v=>({...v,banned:!!v.banned}))});
  }
  if(req.method==='POST' && path==='/v1/admin/ban') {
    const {target,banned}=data;
    expect(typeof banned==='boolean' && typeof target==='string' && /^[0-9a-f]{32}$/.test(target));
    const changes=[
      stmt(env,'UPDATE pilots SET banned=? WHERE id=? RETURNING id',+banned,target),
      stmt(env,'INSERT INTO moderation(target,banned,created) SELECT id,?,? FROM pilots WHERE id=?',+banned,now(),target)
    ];
    // Keep sessions associated with the blocked pilot so all endpoints report 403,
    // including the recurring checks of already connected peers.
    const [result]=await env.DB.batch(changes);
    expect(result.results.length===1,404,'pilot_not_found');
    return json({ok:true,target,banned});
  }
  throw new HttpError(404,'unknown');
}

async function handle(req,env) {
  const url=new URL(req.url),path=url.pathname,method=req.method;
  const ip=req.headers.get('CF-Connecting-IP')||'local';
  expect(req.headers.get('Origin')===null || req.headers.get('Origin')===url.origin,403,'origin');
  if(method==='GET' && path==='/v1/health') {
    return json({ok:true,orbit:true,email:hasMail(env) && !!(env.OTP_SECRET?.length>=32),
      google:configured(env,'google',url.origin),microsoft:configured(env,'microsoft',url.origin),
      feedback:feedbackAvailable(env)});
  }
  const data=(method==='PUT'||method==='POST')?await bodyOf(req):{};
  if(method==='POST' && (path==='/v1/orbit/register'||path==='/v1/orbit/login')) return orbitAuth(env,ip,path,data);
  if(path.startsWith('/v1/admin/')) return admin(env,req,path,data);
  if(method==='POST' && (path==='/v1/email/start'||path==='/v1/email/verify')) return emailAuth(env,ip,path,data);
  if(path.startsWith('/v1/oauth/')) return oauth(env,ip,req,url,data);
  const key=await digest(bearer(req));
  if(method==='POST' && path==='/v1/logout') {
    await stmt(env,'DELETE FROM sessions WHERE digest=?',key).run();
    return json({ok:true});
  }
  const pilot=await user(env,key);
  if(method==='GET' && path==='/v1/race') return race(env,req,url,pilot,key);
  if(method==='GET' && path==='/v1/me') return json(pilot);
  if(method==='PUT' && path==='/v1/me') {
    const name=text(data.name,24).normalize('NFC'),avatar=data.avatar;
    expect(/^[\p{L}\p{M}\p{N} _.'’·-]+$/u.test(name) && /[\p{L}\p{N}]/u.test(name) && [...name].length<=24);
    expect(Number.isInteger(avatar)&&avatar>=0&&avatar<12);
    await limit(env,'profile:'+pilot.id,20,60);
    const row=await stmt(env,'UPDATE pilots SET name=?,avatar=? WHERE id=? AND banned=0 RETURNING id,name,avatar',name,avatar,pilot.id).first();
    expect(row,403,'banned');
    return json(publicInfo(row));
  }
  if(method==='GET' && path==='/v1/save') {
    const row=await stmt(env,'SELECT revision,save FROM pilots WHERE id=?',pilot.id).first();
    return json({revision:row.revision,save:row.save?JSON.parse(row.save):null});
  }
  if(method==='PUT' && path==='/v1/save') {
    expect(Number.isSafeInteger(data.revision)&&data.revision>=0);
    expect(data.save && typeof data.save==='object' && !Array.isArray(data.save));
    const snapshot=JSON.stringify(data.save);
    expect(new TextEncoder().encode(snapshot).length<=49152,413,'too_large');
    await limit(env,'save:'+pilot.id,120,60);
    const row=await stmt(env,'UPDATE pilots SET save=?,revision=revision+1 WHERE id=? AND revision=? AND banned=0 RETURNING revision',snapshot,pilot.id,data.revision).first();
    expect(row,409,'revision');
    return json(row);
  }
  if(method==='POST' && path==='/v1/feedback') {
    expect(feedbackAvailable(env),503,'email_unavailable');
    const message=text(data.message,2000);
    await limit(env,'feedback:'+pilot.id,3,3600);
    await limit(env,'feedback-ip:'+ip,20,3600);
    await mailBudget(env,'feedback');
    await mail(env,env.FEEDBACK_TO,'[Orbit Rush 1.2] Player feedback',
      'Player ID: '+pilot.id+'\nDisplay name: '+pilot.name+'\n\n'+message,{template:'feedback',text:'Player ID: '+pilot.id+'\nDisplay name: '+pilot.name+'\n\n'+message});
    return json({ok:true,status:'queued'});
  }
  if(method==='POST' && path==='/v1/report') {
    const target=data.target, reason=text(data.reason,500);
    expect(typeof target==='string' && /^[0-9a-f]{32}$/.test(target) && target!==pilot.id);
    await limit(env,'report:'+pilot.id,10,3600);
    const row=await stmt(env,'INSERT INTO reports(reporter,target,reason,created) SELECT ?,id,?,? FROM pilots WHERE id=? RETURNING id',pilot.id,reason,now(),target).first();
    expect(row,404,'pilot_not_found');
    return json({ok:true,id:row.id},200);
  }
  throw new HttpError(404,'unknown');
}

export default {
  async fetch(req,env) {
    try {return await handle(req,env)}
    catch(e) {
      if(e instanceof HttpError) return json({error:e.message},e.status);
      // Avoid emitting credentials, OAuth codes or user text in logs.
      return json({error:'temporary_failure'},503);
    }
  },
  async scheduled(event,env) {
    await env.DB.batch(['devices','otp','sessions','limits'].map(table=>stmt(env,'DELETE FROM '+table+' WHERE expires<=?',now())));
  }
};
