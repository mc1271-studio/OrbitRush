import {expect,json,limit,nonce,user} from './shared.mjs';

const capacity=8;
const regions=['auto','apac','weur','enam'];
function hint(region) { return region==='auto'?{}:{locationHint:region}; }
export async function race(env,request,url,pilot,key) {
  expect(request.headers.get('Upgrade')?.toLowerCase()==='websocket',426,'upgrade_required');
  const level=url.searchParams.get('level'), difficulty=url.searchParams.get('difficulty');
  const region=url.searchParams.get('region') || 'auto';
  expect(/^[0-5]$/.test(level) && /^[0-2]$/.test(difficulty) && regions.includes(region));
  await limit(env,'queue:'+pilot.id,25,60);
  const pool=env.POOLS.getByName([region,level,difficulty].join(':'),hint(region));
  // No player-supplied headers or raw bearer credentials are passed to a room.
  return pool.fetch('https://internal/'+region,{headers:{Upgrade:'websocket','X-Orbit-Session':key}});
}

// A pool handles admission only. Each match runs in a different object, so a
// busy region can have many simultaneous matches without sharing a tick loop.
export class MatchPool {
  constructor(ctx,env) {
    this.env=env;
    // An idle matchmaking object may be evicted while a first pilot is still waiting.
    // Persist only the admission pointer. No names, tokens or snapshots go to disk.
    this.store=ctx.storage;
    ctx.blockConcurrencyWhile(async()=>{
      this.current=await this.store.get('current');
      if(!this.current) {
        this.current=nonce(16);
        await this.store.put('current',this.current);
      }
    });
  }
  async fetch(req) {
    const region=new URL(req.url).pathname.slice(1);
    for(let i=0;i<5;i++) {
      const selected=this.current;
      const room=this.env.ROOMS.getByName(selected,hint(region));
      const result=await room.fetch('https://internal/'+selected,{headers:req.headers});
      if(result.status!==409) return result;
      if(this.current===selected) {
        this.current=nonce(16);
        await this.store.put('current',this.current);
      }
    }
    return json({error:'retry'},503);
  }
}

const range=(v,min,max)=>Number.isFinite(v) && v>=min && v<=max;
const integer=(v,max)=>Number.isInteger(v) && range(v,0,max);
export function validState(s) {
  return s && typeof s==='object' && Object.keys(s).length===10 &&
    range(s.X,-50,50) && range(s.Y,-50,50) && range(s.Distance,0,1e7) &&
    integer(s.HP,100) && integer(s.Hits,65535) && integer(s.Score,100000000) &&
    integer(s.Plane,9) && integer(s.Paint,17) && typeof s.Done==='boolean' && typeof s.Win==='boolean';
}
export class RaceRoom {
  constructor(ctx,env) {
    this.env=env; this.players=new Map(); this.startAt=0; this.started=false;
    this.timer=null; this.closed=false;
  }
  async fetch(req) {
    const key=req.headers.get('X-Orbit-Session');
    let pilot;
    try { pilot=await user(this.env,key); } catch { return json({error:'unauthorized'},401); }
    if(this.started||this.closed||this.players.size>=capacity) return json({error:'full'},409);
    if(this.players.has(pilot.id)) return json({error:'duplicate'},422);
    const pair=new WebSocketPair();
    const socket=pair[1];
    socket.accept();
    const now=Date.now();
    const participant={pilot,key,socket,joined:now,last:now,renew:now+15000,bucket:now,count:0,done:false};
    this.players.set(pilot.id,participant);
    socket.addEventListener('close',()=>this.leave(participant));
    socket.addEventListener('error',()=>this.leave(participant,1011));
    socket.addEventListener('message',event=>this.message(participant,event.data));
    if(!this.timer) {
      this.room=new URL(req.url).pathname.slice(1);
      this.timer=setInterval(()=>this.tick(),1000);
    }
    this.announce();
    return new Response(null,{status:101,webSocket:pair[0]});
  }
  send(p,event) {
    try {p.socket.send(JSON.stringify(event));} catch {this.leave(p,1011);}
  }
  emit(event,skip) {
    for(const p of this.players.values()) if(p!==skip) this.send(p,event);
  }
  announce() {
    if(this.started||this.closed) return;
    const now=Date.now();
    if(this.players.size<2) this.startAt=0;
    else if(!this.startAt) this.startAt=now+8000;
    const players=Array.from(this.players.values(),p=>p.pilot);
    if(this.players.size===capacity || (this.startAt && now>=this.startAt)) {
      this.started=true;
      this.emit({type:'start',room:this.room,players});
    } else {
      this.emit({type:'lobby',room:this.room,players,seconds:this.startAt?Math.ceil((this.startAt-now)/1000):-1});
    }
  }
  message(p,raw) {
    if(this.players.get(p.pilot.id)!==p) return;
    const now=Date.now();
    if(now>=p.bucket+1000) {p.bucket=now;p.count=0;}
    if(typeof raw!=='string'||raw.length>1024||++p.count>36) return this.leave(p,1008);
    let data;
    try {data=JSON.parse(raw)} catch {return this.leave(p,1007);}
    p.last=now;
    if(data?.type==='ping' && Number.isSafeInteger(data.ts)) return this.send(p,{type:'pong',ts:data.ts});
    if(data?.type!=='state' || !validState(data.state)) return this.leave(p,1008);
    if(!this.started || p.done) return;
    p.done=data.state.Done;
    this.emit({type:'state',id:p.pilot.id,state:data.state},p);
  }
  leave(p,code=1000) {
    if(this.players.get(p.pilot.id)!==p) return;
    this.players.delete(p.pilot.id);
    try {p.socket.close(code);} catch {}
    if(!this.players.size) {
      clearInterval(this.timer);
      this.timer=null; this.closed=true;
    } else if(this.started) this.emit({type:'left',id:p.pilot.id});
    else this.announce();
  }
  tick() {
    const now=Date.now();
    for(const p of this.players.values()) {
      if(now-p.last>45000 || now-p.joined>15*60*1000 || (!this.started&&now-p.joined>180000)) {
        this.leave(p,1000);
      } else if(now>=p.renew) {
        p.renew=now+15000;
        user(this.env,p.key).then(profile=>{
          if(profile.id!==p.pilot.id) this.leave(p,1008);
          else p.pilot=profile;
        }).catch(()=>this.leave(p,1008));
      }
    }
    this.announce();
  }
}
