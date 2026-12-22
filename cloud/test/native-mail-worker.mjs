import worker from '../src/worker.mjs';
export {MatchPool,RaceRoom} from '../src/worker.mjs';
export default {
  async fetch(req,env,ctx){
    const EMAIL={send:async data=>{
      const response=await fetch('https://native-mail-fixture.test/send',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});
      if(!response.ok)throw Error('fixture reject');
      return response.json();
    }};
    return worker.fetch(req,{...env,EMAIL},ctx);
  },
  scheduled:worker.scheduled
};
