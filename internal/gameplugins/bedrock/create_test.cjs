// Execute the shipped iframe script, not a reimplementation. No network or packages.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const html=fs.readFileSync(process.argv[2],'utf8'),script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
assert.doesNotMatch(html,/id="port"|Server port|server-portv6|server-udp-ports/);
class Element {
 constructor(id){this.id=id;this.value='';this.hidden=false;this.checked=false;this.disabled=false;this.textContent='';this.handlers={};this.options=[];this.required=false;}
 addEventListener(name,fn){(this.handlers[name]??=[]).push(fn);}
 replaceChildren(...options){this.options=options;this.value=options[0]?.value||'';}
 checkValidity(){return this.elements.filter(element=>element.required&&!element.disabled).every(element=>!!element.value);}
}
const elements=Object.fromEntries([...html.matchAll(/id="([^"]+)"/g)].map(match=>[match[1],new Element(match[1])]));
for(const [id,value]of Object.entries({name:'Fixture',serverName:'Dedicated Server',levelName:'Bedrock level',maxPlayers:'10',transport:'nethernet'}))elements[id].value=value;
elements.name.required=elements.version.required=true;elements.form.elements=Object.values(elements);
const sent=[],parent={},listeners={},timers=[],port={postMessage:message=>sent.push(message),start(){}};
vm.runInNewContext(script,{document:{getElementById:id=>elements[id],createElement:()=>new Element('option')},parent,window:{addEventListener:(name,fn)=>listeners[name]=fn},setTimeout:(fn,delay)=>{timers.push({fn,delay});return timers.length;}});
const tick=()=>new Promise(resolve=>setImmediate(resolve));
function requests(){return sent.filter(message=>message.type==='naviserver:rpc');}
function latestDraft(){return sent.filter(message=>message.type==='naviserver:draft').at(-1);}
async function respond(request,versions,error){port.onmessage({data:{id:request.id,...(error?{error}:{result:{versions}})}});await tick();}
async function event(id,name='change'){for(const handler of elements[id].handlers[name]||[])handler({target:elements[id]});await tick();}
async function retry(){const index=timers.findIndex(timer=>timer.delay<30000);assert.notEqual(index,-1,'an automatic retry should be scheduled');const [timer]=timers.splice(index,1);timer.fn();await tick();}
(async()=>{
 assert.match(html,/Include previews \(experimental\)/);
 assert.doesNotMatch(html,/Retry provider options/);
 listeners.message({source:parent,data:{type:'naviserver:init'},ports:[port]});
 assert.equal(sent.find(message=>message.type==='naviserver:ready').type,'naviserver:ready');
 assert.equal(requests()[0].params.includeSnapshots,false);
 assert.match(elements.status.textContent,/Loading Bedrock versions/);
 await respond(requests().at(-1),['1.26.52.3','1.26.52.2']);
 assert.equal(latestDraft().valid,true);
 assert.equal(latestDraft().data.version,'1.26.52.3');
 assert.equal(latestDraft().data.configuration.includeSnapshots,false);
 assert.equal(latestDraft().data.configuration.transport,'nethernet');
 for(const key of ['port','server-port','server-portv6','server-udp-ports'])assert.equal(Object.prototype.hasOwnProperty.call(latestDraft().data.configuration,key),false);
 elements.transport.value='raknet';await event('transport');
 assert.equal(latestDraft().data.configuration.transport,'raknet');

 // A selected version remains valid only if it is in the latest successful option response.
 elements.version.value='1.26.52.2';await event('version');
 assert.equal(latestDraft().valid,true);assert.equal(latestDraft().data.version,'1.26.52.2');
 const beforeVersionChange=requests().length;
 elements.snapshots.checked=true;await event('snapshots');
 const previewRequest=requests().at(-1);
 assert.equal(previewRequest.params.includeSnapshots,true);
 assert.equal(latestDraft().valid,false);
 assert.match(elements.status.textContent,/Loading Bedrock versions/);
 await respond(previewRequest,['1.27.0.0-preview','1.26.52.2']);
 assert.equal(latestDraft().valid,true);assert.equal(latestDraft().data.version,'1.26.52.2');
 assert.equal(latestDraft().data.configuration.includeSnapshots,true);
 assert.equal(requests().length,beforeVersionChange+1,'changing the version must not refetch metadata');

 // Empty catalogs and final provider errors invalidate the draft without a manual retry control.
 elements.snapshots.checked=false;await event('snapshots');
 const emptyRequest=requests().at(-1);await respond(emptyRequest,[]);
 assert.equal(latestDraft().valid,false);assert.match(elements.status.textContent,/No compatible Bedrock versions/);
 elements.snapshots.checked=true;await event('snapshots');
 await respond(requests().at(-1),null,'Provider offline');
 assert.match(elements.status.textContent,/retrying automatically \(1\/2\)/);
 const beforeRetry=requests().length;await retry();assert.equal(requests().length,beforeRetry+1);assert.equal(requests().at(-1).params.includeSnapshots,true);
 await respond(requests().at(-1),null,'Provider offline');
 assert.match(elements.status.textContent,/retrying automatically \(2\/2\)/);
 await retry();const finalAttempt=requests().at(-1);
 await respond(finalAttempt,null,'Provider offline');
 assert.equal(latestDraft().valid,false);
 assert.equal(elements.version.options.length,0);
 assert.equal(elements.status.textContent,'Provider offline');
 assert.equal(html.includes('id="retry"'),false);

 // A later request wins when earlier metadata arrives out of order.
 elements.snapshots.checked=false;await event('snapshots');const older=requests().at(-1);
 elements.snapshots.checked=true;await event('snapshots');const newer=requests().at(-1);
 await respond(newer,['1.28.0.0-preview']);await respond(older,['1.26.52.3']);
 assert.equal(latestDraft().valid,true);assert.equal(elements.version.value,'1.28.0.0-preview');
 elements.snapshots.checked=false;await event('snapshots');
 const autoRetriesBefore=timers.filter(timer=>timer.delay<30000).length;
 await respond(requests().at(-1),null,'BDS requires Ubuntu 22.04+');
 assert.equal(latestDraft().valid,false);assert.equal(timers.filter(timer=>timer.delay<30000).length,autoRetriesBefore,'permanent host errors must not be retried');
 port.onmessage({data:{type:'naviserver:busy',busy:true}});assert.equal(elements.name.disabled,true);
 console.log('PASS Bedrock iframe loading, preview choice, bounded retries, stale responses and busy state');
})().catch(error=>{console.error(error);process.exitCode=1;});
