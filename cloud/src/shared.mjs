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
export const hasMail = env => !!(env.RESEND_API_KEY && env.MAIL_FROM);
export async function mail(env,to,subject,message) {
  expect(hasMail(env) && to,503,'email_unavailable');
  const response = await fetch('https://api.resend.com/emails',{
    method:'POST',redirect:'manual',signal:AbortSignal.timeout(8000),
    headers:{Authorization:'Bearer '+env.RESEND_API_KEY,'Content-Type':'application/json'},
    body:JSON.stringify({from:env.MAIL_FROM,to:[to],subject,text:message})
  });
  expect(response.ok,502,'delivery_failed');
}
