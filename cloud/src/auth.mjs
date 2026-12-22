import {allowedMail,digest,expect,hasMail,json,limit,logIn,mail,mailBudget,nonce,now,proof,sha256,stmt} from './shared.mjs';

export async function emailAuth(env,ip,path,data) {
  expect(hasMail(env) && env.OTP_SECRET?.length>=32,503,'email_unavailable');
  expect(typeof data.email==='string');
  const email=data.email.trim().toLowerCase();
  expect(email.length<=254 && /^[a-z0-9._%+\-]{1,64}@[a-z0-9.\-]+\.[a-z]{2,63}$/.test(email));
  expect(allowedMail(env,email),403,'email_unavailable');
  const principal=await digest('email:'+email);
  if(path==='/v1/email/start') {
    await limit(env,'mail-ip:'+ip,10,600);
    await limit(env,'mail:'+principal,1,60);
    await limit(env,'quota:'+principal,12,86400);
    await mailBudget(env,'otp');
    const value=new Uint32Array(1);
    do {crypto.getRandomValues(value)} while(value[0]>=4294000000);
    const code=String(value[0]%1000000).padStart(6,'0');
    const marker=await proof(env,principal+':'+code);
    await stmt(env,'INSERT OR REPLACE INTO otp(principal,proof,expires,attempts) VALUES(?,?,?,0)',principal,marker,now()+600).run();
    try {
      await mail(env,email,'Orbit Rush / 星环疾航 · Sign in',
        'Orbit Rush • MC1271 STUDIO\n\n'+code+'\n\n登录或注册验证码，10 分钟内有效。请勿与他人分享。若非本人操作，请忽略。\nThis one-time code expires in 10 minutes. Never share it. Ignore this email if you did not request it.',{template:'otp',to:email,code,ttlSeconds:600});
    } catch(e) {
      await stmt(env,'DELETE FROM otp WHERE principal=? AND proof=?',principal,marker).run();
      throw e;
    }
    return json({ok:true,status:'queued'});
  }
  await limit(env,'verify:'+ip,40,600);
  expect(typeof data.code==='string' && /^\d{6}$/.test(data.code));
  const marker=await proof(env,principal+':'+data.code);
  // One transaction. A correct code is consumed once, also under concurrent requests.
  const [,hit]=await env.DB.batch([
    stmt(env,'UPDATE otp SET attempts=attempts+1 WHERE principal=? AND attempts<5 AND proof!=?',principal,marker),
    stmt(env,'DELETE FROM otp WHERE principal=? AND proof=? AND expires>? AND attempts<5 RETURNING principal',principal,marker,now())
  ]);
  expect(hit.results.length===1,401,'invalid_code');
  return logIn(env,principal);
}

const services={
  google:{
    authorize:'https://accounts.google.com/o/oauth2/v2/auth',
    token:'https://oauth2.googleapis.com/token',
    identity:'https://openidconnect.googleapis.com/v1/userinfo',scope:'openid profile',field:'sub'
  },
  microsoft:{
    authorize:'https://login.microsoftonline.com/common/oauth2/v2.0/authorize',
    token:'https://login.microsoftonline.com/common/oauth2/v2.0/token',
    identity:'https://graph.microsoft.com/v1.0/me?$select=id',scope:'openid profile User.Read',field:'id'
  }
};
export function configured(env,provider,origin) {
  return Object.hasOwn(services,provider) && origin===env.PUBLIC_ORIGIN && origin.startsWith('https://')
    && !!(env[provider.toUpperCase()+'_CLIENT_ID'] && env[provider.toUpperCase()+'_CLIENT_SECRET']);
}
function options(env,provider,origin) {
  expect(configured(env,provider,origin),503,'provider_unavailable');
  return {...services[provider],client_id:env[provider.toUpperCase()+'_CLIENT_ID'],
          client_secret:env[provider.toUpperCase()+'_CLIENT_SECRET'],
          redirect_uri:origin+'/v1/oauth/callback/'+provider};
}
const tokenOK=s=>typeof s==='string' && /^[a-f0-9]{64}$/.test(s);
const cookieName='__Host-orbit';
const cookie=value=>cookieName+'='+value+'; Secure; HttpOnly; Path=/; SameSite=Lax; Max-Age='+(value?'600':'0');
const headers={'Referrer-Policy':'no-referrer','Cache-Control':'no-store','X-Content-Type-Options':'nosniff',
 'Content-Security-Policy':"default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"};
const formOrigin = Object.freeze({
  google: 'https://accounts.google.com',
  microsoft: 'https://login.microsoftonline.com https://login.live.com'
});
function authFormHeaders(provider) {
  expect(Object.hasOwn(formOrigin,provider),400,'invalid');
  return {'Content-Security-Policy':headers['Content-Security-Policy'].replace("form-action 'self'","form-action 'self' "+formOrigin[provider])};
}
function page(inner,extra={}) {
  return new Response('<!doctype html><html lang="zh-Hans"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Orbit Rush · MC1271 STUDIO</title><style>body{background:radial-gradient(ellipse at top left,#20356c,#050d1f 75%);color:#eff8ff;min-height:95vh;display:grid;place-items:center;font:17px/1.7 system-ui,sans-serif}main{width:min(85vw,460px);padding:28px;border:1px solid #37537a;border-radius:20px;background:#091633}small{color:#52e6ff;letter-spacing:3px}button{background:#59e6ff;color:#071a2a;border:0;border-radius:9px;padding:15px 24px;font-weight:bold;font-size:16px;cursor:pointer}</style><main><small>MC1271 STUDIO &nbsp; / &nbsp; ORBIT RUSH</small>'+inner+'</main></html>',{headers:{...headers,'Content-Type':'text/html; charset=utf-8',...extra}});
}
export async function oauth(env,ip,request,url,data) {
  const {origin,pathname:path,searchParams:q}=url;
  if(path==='/v1/oauth/start' && request.method==='POST') {
    const {provider}=data;
    expect(provider==='google'||provider==='microsoft');
    options(env,provider,origin);
    await limit(env,'oauth:'+ip,20,600);
    const device=nonce(),ticket=nonce();
    await stmt(env,'INSERT INTO devices(digest,provider,ticket,expires) VALUES(?,?,?,?)',await digest(device),provider,await digest(ticket),now()+600).run();
    return json({device,url:origin+'/v1/oauth/browser?ticket='+ticket});
  }
  if(path==='/v1/oauth/poll' && request.method==='POST') {
    expect(tokenOK(data.device));
    const key=await digest(data.device);
    const row=await stmt(env,'SELECT principal FROM devices WHERE digest=? AND expires>?',key,now()).first();
    expect(row,401,'expired');
    if(!row.principal) return json({pending:true});
    const result=await stmt(env,'DELETE FROM devices WHERE digest=? AND expires>? RETURNING principal',key,now()).first();
    expect(result?.principal,401,'expired');
    return logIn(env,result.principal);
  }
  expect(request.method==='GET' && origin===env.PUBLIC_ORIGIN,404,'unknown');
  if(path==='/v1/oauth/browser') {
    const ticket=q.get('ticket');
    expect(tokenOK(ticket));
    const key=await digest(ticket);
    const row=await stmt(env,'SELECT provider FROM devices WHERE ticket=? AND expires>?',key,now()).first();
    expect(row,401,'expired');
    return page('<h1>在游戏中登录</h1><p>仅当你刚刚在本机打开星环疾航并选择了登录，才继续操作。不要使用别人发送的登录链接。</p><p>Continue only if you started sign-in in Orbit Rush on this computer. Never follow a link sent by someone else.</p><form action="/v1/oauth/continue" method="get"><input type="hidden" name="ticket" value="'+ticket+'"><button>Continue with '+(row.provider==='google'?'Google':'Microsoft')+' →</button></form>',authFormHeaders(row.provider));
  }
  if(path==='/v1/oauth/continue') {
    expect(request.headers.get('Sec-Fetch-Site')==='same-origin',403,'use_browser');
    const ticket=q.get('ticket');
    expect(tokenOK(ticket));
    const state=nonce(), verifier=nonce();
    const row=await stmt(env,'UPDATE devices SET ticket=NULL,state=?,cookie=? WHERE ticket=? AND expires>? RETURNING provider',await digest(state),await digest(verifier),await digest(ticket),now()).first();
    expect(row,401,'expired');
    const {authorize,client_id,redirect_uri,scope}=options(env,row.provider,origin);
    const code_challenge=btoa(String.fromCharCode(...new Uint8Array(await sha256(verifier)))).replaceAll('+','-').replaceAll('/','_').replaceAll('=','');
    const query=new URLSearchParams({client_id,redirect_uri,scope,state,response_type:'code',code_challenge,code_challenge_method:'S256',prompt:'select_account'});
    return new Response(null,{status:302,headers:{...headers,'Location':authorize+'?'+query,'Set-Cookie':cookie(verifier)}});
  }
  const provider=/^\/v1\/oauth\/callback\/(google|microsoft)$/.exec(path)?.[1];
  expect(provider,404,'unknown');
  const opts=options(env,provider,origin);
  const verifier=(request.headers.get('Cookie')||'').split(/;\s*/).find(v=>v.startsWith(cookieName+'='))?.split('=')[1];
  const state=q.get('state'), code=q.get('code');
  expect(tokenOK(verifier) && tokenOK(state) && q.getAll('state').length===1,400,'oauth_cancelled');
  if(q.has('error')) {
    // Consume only the pending device bound to this provider, state and browser.
    // A denied callback must never reach an upstream token exchange or allow a later login.
    expect(!q.has('code') && q.getAll('error').length===1 && q.get('error'),400,'oauth_cancelled');
    const removed=await stmt(env,'DELETE FROM devices WHERE state=? AND cookie=? AND provider=? AND expires>? AND principal IS NULL RETURNING digest',await digest(state),await digest(verifier),provider,now()).first();
    expect(removed,401,'expired');
    return page('<h1>已取消登录</h1><p>未登录游戏。你可以关闭此页，返回星环疾航重试或以游客身份游玩。</p><p lang="en">Sign-in cancelled. You can close this page and return to Orbit Rush to try again or play as a guest.</p>',{'Set-Cookie':cookie('')});
  }
  expect(code && code.length<=8192 && q.getAll('code').length===1,400,'oauth_cancelled');
  const row=await stmt(env,'UPDATE devices SET state=NULL,cookie=NULL WHERE state=? AND cookie=? AND provider=? AND expires>? RETURNING digest',await digest(state),await digest(verifier),provider,now()).first();
  expect(row,401,'expired');
  const tokenResp=await fetch(opts.token,{method:'POST',redirect:'manual',signal:AbortSignal.timeout(10000),body:new URLSearchParams({
    client_id:opts.client_id,client_secret:opts.client_secret,redirect_uri:opts.redirect_uri,grant_type:'authorization_code',code,code_verifier:verifier
  })});
  expect(tokenResp.ok,502,'provider_exchange');
  const token=await tokenResp.json();
  expect(token.access_token,502,'provider_exchange');
  // Resolve the stable subject at the provider. Never accept an unverified identity supplied by a client.
  const info=await fetch(opts.identity,{redirect:'manual',signal:AbortSignal.timeout(10000),headers:{Authorization:'Bearer '+token.access_token}});
  expect(info.ok,502,'provider_profile');
  const sub=(await info.json())[opts.field];
  expect(typeof sub==='string' && sub.length>0 && sub.length<=255,502,'provider_profile');
  const principal=await digest(provider+':'+sub);
  const done=await stmt(env,'UPDATE devices SET principal=? WHERE digest=? AND expires>? RETURNING digest',principal,row.digest,now()).first();
  expect(done,401,'expired');
  return page('<h1>已完成授权</h1><p>请回到星环疾航。可以关闭此页。</p><p>Return to Orbit Rush. You can close this page now.</p>',{'Set-Cookie':cookie('')});
}
