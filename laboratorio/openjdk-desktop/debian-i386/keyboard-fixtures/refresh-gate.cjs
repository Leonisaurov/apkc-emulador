'use strict';
// Probe-only intervention. Never modifies guest behavior or queues any input.
function makeRefreshGate(send, clock, schedule, cancel, minimumInterval) {
  let last=-Infinity, timer=null, pending, closed=false;
  const flush=()=>{
    timer=null;
    if (closed || pending===undefined) return;
    const command=pending;
    pending=undefined;
    last=clock();
    send(command);
  };
  return {
    probe(command) {
      if (closed) return;
      pending=command;
      if (timer!==null) return;
      const delay=minimumInterval-(clock()-last);
      if (delay<=0) flush();
      else timer=schedule(flush,delay);
    },
    close() {
      closed=true;pending=undefined;
      if(timer!==null) cancel(timer);
      timer=null;
    }
  };
}
module.exports={makeRefreshGate};
