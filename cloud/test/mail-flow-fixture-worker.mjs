import worker from '../src/worker.mjs';
class Statement {
  constructor(query,args=[]){this.query=query;this.args=args;}
  bind(...args){return new Statement(this.query,args);}
  async run(){return dbRequest([{query:this.query,args:this.args,method:'run'}]).then(v=>v[0]);}
  async first(){return dbRequest([{query:this.query,args:this.args,method:'first'}]).then(v=>v[0]);}
  async all(){return dbRequest([{query:this.query,args:this.args,method:'all'}]).then(v=>v[0]);}
}
const dbRequest=async queries=>{
 const r=await fetch('https://db-fixture.test/query',{method:'POST',body:JSON.stringify(queries)});
 if(!r.ok)throw Error('database fixture error');return r.json();
};
const DB={prepare:q=>new Statement(q),batch:statements=>dbRequest(statements.map(s=>({query:s.query,args:s.args,method:'run'})))};
const EMAIL={send:async data=>{
 const response=await fetch('https://native-mail-fixture.test/send',{method:'POST',body:JSON.stringify(data)});
 if(!response.ok)throw Error('fixture reject');
 return response.json();
}};
export default {fetch:(req,env,ctx)=>worker.fetch(req,{...env,DB,EMAIL},ctx)};
