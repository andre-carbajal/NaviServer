// Execute the shipped iframe script, not a reimplementation. No network or packages.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const html=fs.readFileSync(process.argv[2],'utf8');
const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
assert.doesNotMatch(html,/id="port"|Game port/);
class Element {
 constructor(id){this.id=id;this.value='';this.hidden=false;this.checked=false;this.disabled=false;this.handlers={};this.options=[];}
 addEventListener(name,fn){(this.handlers[name]??=[]).push(fn);}
 replaceChildren(...options){this.options=options;this.value=options[0]?.value||'';}
 checkValidity(){return true;}
}
const ids=[...html.matchAll(/id="([^"]+)"/g)].map(m=>m[1]);
const elements=Object.fromEntries(ids.map(id=>[id,new Element(id)]));
for(const [id,value]of Object.entries({loader:'vanilla',name:'Fixture',ram:'2048'}))elements[id].value=value;
for(const [id,label]of [['build','buildLabel'],['loaderVersion','loaderVersionLabel']])elements[id].parentElement=elements[label];
elements.form.elements=Object.values(elements);
const sent=[],parent={},listeners={};
const port={postMessage:message=>sent.push(message),start(){}};
const sandbox={document:{getElementById:id=>elements[id],createElement:()=>new Element('option')},parent,window:{addEventListener:(name,fn)=>listeners[name]=fn},setTimeout:()=>0,console};
vm.runInNewContext(script,sandbox);
const tick=()=>new Promise(resolve=>setImmediate(resolve));
function requests(){return sent.filter(m=>m.type==='naviserver:rpc');}
function latestDraft(){return sent.filter(m=>m.type==='naviserver:draft').at(-1);}
async function respond(request,metadata,error){port.onmessage({data:{id:request.id,...(error?{error}:{result:{loaders:['vanilla','paper','fabric','forge','neoforge'],metadata}})}});await tick();}
async function event(id,name='change'){for(const fn of elements[id].handlers[name]||[])fn({target:elements[id]});await tick();}
async function settle(loader){
 const meta={minecraftVersions:['1.21.1'],buildVersions:loader==='paper'?['123']:[],loaderVersions:['fabric','forge','neoforge'].includes(loader)?['0.16']:[],installerVersions:loader==='fabric'?['1.0']:[]};
 await respond(requests().at(-1),meta);
 await respond(requests().at(-1),meta);
}
(async()=>{
 listeners.message({source:parent,data:{type:'naviserver:init'},ports:[port]});
 await settle('vanilla');
 for(const loader of ['vanilla','paper','fabric','forge','neoforge']){
  elements.loader.value=loader;await event('loader');await settle(loader);
  for(const iconLoader of ['vanilla','paper','fabric','forge','neoforge']){
   assert.equal(elements['icon-'+iconLoader].hidden,iconLoader!==loader,loader+' icon '+iconLoader);
  }
  assert.equal(elements.snapshotLabel.hidden,loader!=='vanilla',loader+' snapshots');
  assert.equal(elements.unstableLabel.hidden,!['paper','fabric','forge','neoforge'].includes(loader),loader+' unstable');
  assert.equal(elements.buildLabel.hidden,loader!=='paper',loader+' build');
  assert.equal(elements.loaderVersionLabel.hidden,!['fabric','forge','neoforge'].includes(loader),loader+' loader version');
  assert.equal(latestDraft().valid,true,loader+' valid');
  assert.equal(latestDraft().data.configuration.loader,loader);
  assert.equal(Object.prototype.hasOwnProperty.call(latestDraft().data.configuration,'port'),false);
  assert.equal(Object.prototype.hasOwnProperty.call(latestDraft().data,'importPath'),false);
  assert.equal(elements.status.textContent,'');
 }
 // Request A finishes after a later selection B. Its options must not overwrite B.
 elements.loader.value='paper';await event('loader');const a=requests().at(-1);
 elements.loader.value='fabric';await event('loader');const b=requests().at(-1);
 await respond(b,{minecraftVersions:['1.21.1'],loaderVersions:['0.16']});
 const followup=requests().at(-1);
 await respond(followup,{minecraftVersions:['1.21.1'],loaderVersions:['0.16']});
 await respond(a,{minecraftVersions:['obsolete'],buildVersions:['obsolete']});
 assert.equal(elements.version.value,'1.21.1');
 assert.equal(latestDraft().data.configuration.loader,'fabric');
 assert.equal(elements.buildLabel.hidden,true);
 // An options failure never leaves a ready draft; retry schedules a fresh request.
 elements.loader.value='forge';await event('loader');
 await respond(requests().at(-1),null,'Provider offline');
 assert.equal(latestDraft().valid,false);
 assert.equal(elements.retry.hidden,false);
 assert.equal(elements.status.textContent,'Provider offline');
 const before=requests().length;await event('retry','click');
 assert.equal(requests().length,before+1);
 port.onmessage({data:{type:'naviserver:busy',busy:true}});
 assert.equal(elements.name.disabled,true);
 console.log('PASS iframe five loaders, stale replies, failure/retry and busy');
})().catch(error=>{console.error(error);process.exitCode=1;});
