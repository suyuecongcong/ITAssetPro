import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import vm from 'node:vm';

const source = await readFile(new URL('../web/static/js/app-new-purchase.js', import.meta.url), 'utf8').catch(()=>'');
function setup(files = [{name:'申请.xlsx',size:100}]) {
 const elements=new Map();
 const make=(id)=>({id,value:'',files:[],disabled:false,innerHTML:'',textContent:'',handlers:{},classList:{add(){},remove(){},toggle(){}},addEventListener(type,fn){this.handlers[type]=fn;}});
 for(const id of ['create-new-purchase-btn','newPurchaseModal','newPurchaseClose','newPurchaseCancel','newPurchaseSubmit','newPurchaseDescription','newPurchaseFiles','newPurchaseError','newPurchaseTemplates','newPurchaseTemplateFile','newPurchaseTemplateUpload','newPurchaseTemplateManager','newPurchaseDepartment','newPurchaseDepartmentWrap']) elements.set(id,make(id));
 elements.get('newPurchaseDescription').value='采购笔记本'; elements.get('newPurchaseFiles').files=files;
 const calls=[];
 const ctx=vm.createContext({document:{getElementById:id=>elements.get(id)},getCurrentRoles:()=>['employee'],FormData:class{append(){}},fetchJSON:async(url,opts)=>{calls.push({url,opts});return {data:{code:0,data:{id:'9007199254740993',workflow_id:'WF1'}}};},window:{location:{}},escapeHTML:s=>s,console});
 vm.runInContext(source,ctx);
 return {elements,calls,ctx};
}
test('new purchase uploads application then submits without asset ID', async()=>{
 const {elements,calls,ctx}=setup();
 assert.equal(typeof elements.get('newPurchaseSubmit').handlers.click,'function','new purchase submit is bound');
 await elements.get('newPurchaseSubmit').handlers.click();
 assert.deepEqual(calls.map(c=>c.url),['/api/new-purchases/attachments','/api/new-purchases']);
 const data=JSON.parse(calls[1].opts.body);
 assert.deepEqual(data.attachment_ids,['9007199254740993']);
 assert.equal(data.description,'采购笔记本');
 assert.equal('asset_id' in data,false);
 assert.equal(ctx.window.location.href,'/workflow/pending');
});
test('new purchase requires attachment and rejects oversized files before upload', async()=>{
 for(const files of [[],[{name:'large.xlsx',size:11*1024*1024}]]) {
  const {elements,calls}=setup(files);
  assert.equal(typeof elements.get('newPurchaseSubmit').handlers.click,'function');
  await elements.get('newPurchaseSubmit').handlers.click();
  assert.equal(calls.length,0);
  assert.ok(elements.get('newPurchaseError').textContent);
 }
});

test('opening new purchase accepts existing department endpoint response', async()=>{
 const {elements,ctx}=setup();
 ctx.fetchJSON=async url=> url==='/api/user/departments' ? {ok:true,data:{data:[{id:12,name:'研发部'},{id:13,name:'财务部'}]}} : {ok:true,data:{code:0,data:[]}};
 await elements.get('create-new-purchase-btn').handlers.click();
 assert.equal(elements.get('newPurchaseError').textContent,'');
 assert.match(elements.get('newPurchaseDepartment').innerHTML,/研发部/);
});

test('application file selection stays locked while uploading', async()=>{
 const {elements,ctx}=setup();
 let resolveUpload;
 ctx.fetchJSON=async url=> url==='/api/new-purchases/attachments' ? await new Promise(resolve=>{resolveUpload=resolve;}) : {data:{code:0,data:{workflow_id:'WF1'}}};
 const pending=elements.get('newPurchaseSubmit').handlers.click();
 assert.equal(elements.get('newPurchaseFiles').disabled,true);
 resolveUpload({data:{code:0,data:{id:'123'}}});
 await pending;
 assert.equal(elements.get('newPurchaseFiles').disabled,false);
});
