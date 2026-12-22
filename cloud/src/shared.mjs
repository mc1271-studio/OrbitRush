export class HttpError extends Error {
  constructor(status, code) { super(code); this.status = status; }
}
export function expect(ok, status = 400, code = 'invalid') {
  if (!ok) throw new HttpError(status, code);
}
export const now = () => Math.floor(Date.now()/1000);
export const stmt = (env, query, ...args) => env.DB.prepare(query).bind(...args);
export const json = (data, status = 200) => Response.json(data, {
  status, headers:{'Cache-Control':'no-store', 'X-Content-Type-Options':'nosniff'}
});
const encoder = new TextEncoder();
const hex = b => Array.from(new Uint8Array(b), c=>c.toString(16).padStart(2,'0')).join('');
export const nonce = (bytes=32) => hex(crypto.getRandomValues(new Uint8Array(bytes)));
export const sha256 = value => crypto.subtle.digest('SHA-256', encoder.encode(value));
export const digest = async value => hex(await sha256(value));
export const proof = async (env, input) => {
  expect(env.OTP_SECRET?.length >= 32, 503, 'email_unavailable');
  const key = await crypto.subtle.importKey('raw',encoder.encode(env.OTP_SECRET),{name:'HMAC',hash:'SHA-256'},false,['sign']);
  return hex(await crypto.subtle.sign('HMAC',key,encoder.encode(input)));
};
export async function bodyOf(request) {
  expect(request.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase()==='application/json',415,'json_required');
  expect(request.body);
  const chunks=[]; let total=0;
  for await (const part of request.body) {
    total+=part.length; expect(total <= 65536,413,'too_large');
    chunks.push(part);
  }
  try {
    const data=JSON.parse(await new Blob(chunks).text());
    if (data && typeof data==='object' && !Array.isArray(data)) return data;
  } catch {}
  throw new HttpError(400,'invalid_json');
}
export function text(value, limit) {
  expect(typeof value==='string' && value.trim() && [...value].length<=limit && !/[\x00-\x08\x0B\x0C\x0E-\x1F\x7F\u202a-\u202e\u2066-\u2069]/u.test(value));
  return value.trim();
}
// Fixed-window limits apply globally, including requests routed through different edges.
export async function limit(env,key,count,seconds) {
  const expires=(Math.floor(now()/seconds)+1)*seconds;
  const row=await stmt(env,'INSERT INTO limits(key,hits,expires) VALUES(?,1,?) ON CONFLICT(key) DO UPDATE SET hits=hits+1 RETURNING hits',await digest(key+'|'+expires),expires).first();
  expect(row.hits<=count,429,'slow_down');
}
export function bearer(req) {
  const match=/^Bearer (\S{1,512})$/i.exec(req.headers.get('Authorization') || '');
  expect(match,401,'unauthorized');
  return match[1];
}
export function publicInfo(row) {
  return {id:row.id,name:row.name,avatar:row.avatar};
}
export async function user(env, tokenDigest) {
  const row=await stmt(env,'SELECT p.id,p.name,p.avatar,p.banned FROM sessions s JOIN pilots p ON p.id=s.pilot WHERE s.digest=? AND s.expires>?',tokenDigest,now()).first();
  expect(row,401,'unauthorized');
  expect(!row.banned,403,'banned');
  return publicInfo(row);
}
export async function logIn(env, principal) {
  const id=nonce(16);
  const row=await stmt(env,'INSERT INTO pilots(id,principal,name,created) VALUES(?,?,?,?) ON CONFLICT(principal) DO UPDATE SET principal=excluded.principal RETURNING id,name,avatar,banned',id,principal,'Pilot '+id.slice(0,6),now()).first();
  return issueSession(env,row);
}
async function issueSession(env,row,key) {
  expect(row,401,'unauthorized');
  expect(!row.banned,403,'banned');
  const token=nonce();
  await stmt(env,'INSERT INTO sessions(digest,pilot,expires) VALUES(?,?,?)',await digest(token),row.id,now()+30*86400).run();
  return json({...publicInfo(row),token,...(key?{key}:{})});
}

// A pass is a high-entropy permanent bearer credential, separate from the
// short-lived session. Only its namespaced digest is retained in D1.
export async function orbitAuth(env,ip,path,data) {
  const register=path==='/v1/orbit/register';
  await limit(env,(register?'orbit-register:':'orbit-login:')+ip,register?12:60,3600);
  if(register) expect(Object.keys(data).length===0);
  const key=register?nonce(32):data.key;
  expect(typeof key==='string' && /^[0-9a-f]{64}$/.test(key),401,'unauthorized');
  const principal='orbit:'+await digest('orbitrush-pass-v1:'+key);
  if(register) {
    const id=nonce(16);
    const row=await stmt(env,'INSERT INTO pilots(id,principal,name,created) VALUES(?,?,?,?) RETURNING id,name,avatar,banned',id,principal,'Pilot '+id.slice(0,6),now()).first();
    return issueSession(env,row,key);
  }
  const row=await stmt(env,'SELECT id,name,avatar,banned FROM pilots WHERE principal=?',principal).first();
  return issueSession(env,row);
}
const mailProvider = env => env.MAIL_PROVIDER || 'resend';
const validEmail = value => typeof value==='string' && value===value.trim() && value.length<=254 && /^[a-z0-9._%+\-]{1,64}@[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?\.[a-z]{2,63}$/i.test(value) && !value.includes('..');
export const nativeFrom='verify@notify.mc1271.dpdns.org';
function pilotList(env) {
  const raw=env.MAIL_PILOT_ALLOWLIST;
  if(typeof raw!=='string'||raw.length>5200)return [];
  const list=raw.split(',').map(v=>v.trim().toLowerCase()).filter(Boolean);
  return list.length<=20&&list.every(validEmail)?[...new Set(list)]:[];
}
function scopeOK(env) {
  const mode=env.MAIL_MODE||'pilot';
  return mode==='pilot'?pilotList(env).length>0:mode==='public'&&env.MAIL_PUBLIC_ENABLED==='yes';
}
export const hasMail = env => {
  switch(mailProvider(env)) {
    case 'mc1271': return typeof env.MC1271_MAIL_KEY==='string' && env.MC1271_MAIL_KEY.length>=32;
    case 'resend': return Boolean(env.RESEND_API_KEY&&env.MAIL_FROM);
    case 'cloudflare': return typeof env.EMAIL?.send==='function' && scopeOK(env);
    case 'brevo': return typeof env.BREVO_API_KEY==='string'&&env.BREVO_API_KEY.length>=16&&validEmail(env.MAIL_FROM)&&scopeOK(env);
    default: return false;
  }
};
export function allowedMail(env,to) {
  if(!hasMail(env)||!validEmail(to))return false;
  if(!['cloudflare','brevo'].includes(mailProvider(env)))return true;
  return env.MAIL_MODE==='public'?env.MAIL_PUBLIC_ENABLED==='yes':pilotList(env).includes(to.toLowerCase());
}
export const feedbackAvailable=env=>allowedMail(env,env.FEEDBACK_TO);
export async function mailBudget(env,template) {
  await limit(env,'mail-global-minute',20,60);
  await limit(env,'mail-global-day',100,86400);
  if(template==='feedback') await limit(env,'mail-global-feedback-day',20,86400);
}
function renderMail(env,to,template) {
  expect(template && ['otp','feedback'].includes(template.template),500,'mail_template');
  if(template.template==='otp') {
    expect(Object.keys(template).sort().join(',')==='code,template,to,ttlSeconds' && template.to===to && validEmail(to) &&
      typeof template.code==='string'&&template.code.length===6&&/^\d{6}$/.test(template.code)&&template.ttlSeconds===600,500,'mail_template');
    return {subject:'Orbit Rush / 星环疾航 · Sign in',
      text:'Orbit Rush • MC1271 STUDIO\n\n'+template.code+'\n\n登录或注册验证码，10 分钟内有效。请勿与他人分享。若非本人操作，请忽略。\nThis one-time code expires in 10 minutes. Never share it. Ignore this email if you did not request it.'};
  }
  expect(Object.keys(template).sort().join(',')==='template,text' && validEmail(env.FEEDBACK_TO) && to===env.FEEDBACK_TO &&
    typeof template.text==='string' && template.text.trim() && [...template.text].length<=2200 && !/[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]/u.test(template.text),500,'mail_template');
  return {subject:'[Orbit Rush 1.2] Player feedback',text:template.text};
}
export async function mail(env,to,subject,message,template) {
  expect(hasMail(env),503,'email_unavailable');
  const rendered=renderMail(env,to,template);
  expect(allowedMail(env,to),403,'email_unavailable');
  const provider=mailProvider(env);
  try {
    if(provider==='cloudflare'){
      const response=await env.EMAIL.send({from:nativeFrom,to,subject:rendered.subject,text:rendered.text});
      expect(typeof response?.messageId==='string' && response.messageId.length>0,502,'delivery_failed');
      return {status:'queued'};
    }
    if(provider==='mc1271'){
      const payload={...template,requestId:crypto.randomUUID()};
      const response=await fetch('https://mail-api.mc1271.dpdns.org/v1/send',{
        method:'POST',redirect:'manual',signal:AbortSignal.timeout(8000),
        headers:{Authorization:'Bearer '+env.MC1271_MAIL_KEY,'Content-Type':'application/json'},
        body:JSON.stringify(payload)
      });
      expect(response.status===202,502,'delivery_failed');
      const accepted=await response.json();
      expect(accepted?.ok===true && typeof accepted.id==='string' && accepted.id.length>0,502,'delivery_failed');
      return {status:'queued'};
    }
    if(provider==='brevo'){
      const response=await fetch('https://api.brevo.com/v3/smtp/email',{
        method:'POST',redirect:'manual',signal:AbortSignal.timeout(8000),
        headers:{'api-key':env.BREVO_API_KEY,'Content-Type':'application/json','Accept':'application/json'},
        body:JSON.stringify({sender:{name:'MC1271 Studio',email:env.MAIL_FROM},to:[{email:to}],subject:rendered.subject,textContent:rendered.text})
      });
      expect(response.status===201,502,'delivery_failed');
      const accepted=await response.json();
      expect(typeof accepted?.messageId==='string'&&accepted.messageId.length>0,502,'delivery_failed');
      return {status:'queued'};
    }
    const response=await fetch('https://api.resend.com/emails',{
      method:'POST',redirect:'manual',signal:AbortSignal.timeout(8000),
      headers:{Authorization:'Bearer '+env.RESEND_API_KEY,'Content-Type':'application/json'},
      body:JSON.stringify({from:env.MAIL_FROM,to:[to],subject:rendered.subject,text:rendered.text})
    });
    expect(response.ok,502,'delivery_failed');
    const accepted=await response.json();
    expect(typeof accepted?.id==='string'&&accepted.id.length>0,502,'delivery_failed');
    return {status:'queued'};
  } catch { throw new HttpError(502,'delivery_failed'); }
}