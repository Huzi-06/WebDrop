export class SignalingClient extends EventTarget {
  constructor(url) { super(); this.url=url; this.socket=null; this.queue=[]; this.retry=0; this.closed=false; }
  connect() { this.closed=false; const ws=new WebSocket(this.url); this.socket=ws; ws.onopen=()=>{this.retry=0;this.dispatchEvent(new Event('open'));for(const m of this.queue.splice(0))ws.send(m);this.heartbeat=setInterval(()=>this.send('heartbeat'),30000)}; ws.onmessage=e=>{try{const m=JSON.parse(e.data);if(m.version===1&&typeof m.type==='string')this.dispatchEvent(new CustomEvent(m.type,{detail:m}))}catch{}};ws.onclose=()=>{clearInterval(this.heartbeat);this.dispatchEvent(new Event('close'));if(!this.closed)setTimeout(()=>this.connect(),Math.min(1000*2**this.retry++,10000))};ws.onerror=()=>{}; }
  send(type,payload={},sessionId='') {const m=JSON.stringify({version:1,type,requestId:crypto.randomUUID(),sessionId,payload});if(this.socket?.readyState===WebSocket.OPEN)this.socket.send(m);else this.queue.push(m)}
  close(){this.closed=true;this.socket?.close()}
}
