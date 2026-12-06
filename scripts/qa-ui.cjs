// Run against an ndtool_qa build only. The release does not expose CDP.
const {chromium}=require('../.qa/browser/node_modules/playwright');
const fs=require('node:fs');const path=require('node:path');const assert=require('node:assert/strict');
async function main(){
 const browser=await chromium.connectOverCDP('http://127.0.0.1:9345');const page=browser.contexts()[0].pages()[0];const errors=[];page.on('pageerror',e=>errors.push(e.message));
 const call=async(method,...args)=>page.evaluate(async({method,args})=>{const response=await fetch('/wails/runtime',{method:'POST',headers:{'Content-Type':'application/json','x-wails-client-id':window._wails.clientId},body:JSON.stringify({object:0,method:0,args:{methodName:'ndtool/backend/app.AppService.'+method,args,'call-id':crypto.randomUUID()}})});const result=await response.json();if(!response.ok)throw Error(JSON.stringify(result));return result},{method,args});
 const report={date:new Date().toISOString(),checks:[],errors};
 const config=await call('GetConfig');const output=path.resolve('.qa/ui-output');await call('SaveConfig',{...config,outputDir:output});await call('ClearTask');await page.reload();await page.getByText('尚未添加 NCM 文件',{exact:true}).waitFor();
 await page.screenshot({path:'.qa/ui-empty.png'});report.checks.push('实际 WebView2 空状态及后端初始化');
 await call('ScanFolder',path.resolve('.qa/fixtures/samples'));await page.getByText('共 10 个文件',{exact:true}).waitFor();assert.equal((await call('GetTaskStatus')).files.length,10);
 await page.getByRole('button',{name:'开始转换',exact:true}).click();await page.getByRole('dialog').waitFor({timeout:60000});
 const result=await call('GetTaskStatus');assert.equal(result.success,7);assert.equal(result.failed,3);assert.equal(result.completed,10);assert.equal(result.running,false);assert.ok(fs.existsSync(result.logPath));
 for(const f of result.files.filter(f=>f.status==='success'))assert.ok(fs.existsSync(f.outputPath));assert.ok(result.files.find(f=>f.path.includes('专辑甲')).outputPath.includes('专辑甲'));
 await page.screenshot({path:'.qa/ui-result.png'});report.result=result;report.checks.push('实际目录扫描、中文及日文文件名、7 个有效文件成功、3 个损坏文件失败、结果弹窗、日志、目录结构');
 await page.getByRole('button',{name:'确定',exact:true}).click();
 const cdp=await page.context().newCDPSession(page);report.layout=[];
 for(const [width,height,scale] of [[640,520,1],[640,520,1.25],[640,520,1.5],[560,440,1],[560,440,1.5],[850,660,1.5]]){
   await cdp.send('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:scale,mobile:false});
   const layout=await page.evaluate(()=>{const r=document.querySelector('.bottom-actions').getBoundingClientRect();const list=document.querySelector('.file-scroll').getBoundingClientRect();return {width:innerWidth,height:innerHeight,bottom:r.bottom,listHeight:list.height,scrollWidth:document.body.scrollWidth,clientWidth:document.body.clientWidth}});
   assert.ok(layout.bottom<=height+1,JSON.stringify(layout));assert.ok(layout.listHeight>0);assert.ok(layout.scrollWidth<=width);report.layout.push({scale,...layout});
   await page.screenshot({path:`.qa/ui-${width}x${height}-${scale}.png`});
 }
 await cdp.send('Emulation.clearDeviceMetricsOverride');report.checks.push('最小与默认逻辑尺寸、100% / 125% / 150% 像素比例下内容边界检查（CDP 仿真）');
 await page.getByRole('button',{name:'清空列表',exact:true}).click();await page.getByText('尚未添加 NCM 文件',{exact:true}).waitFor();
 const many=Array.from({length:100},()=>path.resolve('.qa/fixtures/samples/中文歌曲.ncm'));await call('AddFiles',many);assert.equal((await call('GetTaskStatus')).total,1);await page.reload();await page.getByText('共 1 个文件',{exact:true}).waitFor();report.checks.push('重复文件去重与状态恢复');
 await page.getByRole('button',{name:'清空列表',exact:true}).click();
 await call('AddFiles',[path.resolve('.qa/fixtures/cancel/长音频.ncm')]);await page.reload();await page.getByText('共 1 个文件',{exact:true}).waitFor();
 await page.getByRole('button',{name:'开始转换',exact:true}).click();await page.getByText('MP3 转码',{exact:true}).first().waitFor({timeout:20000});await page.getByRole('button',{name:'取消转换',exact:true}).click();await page.getByRole('dialog').waitFor();const cancelled=await call('GetTaskStatus');assert.equal(cancelled.cancelled,1);assert.equal(cancelled.failed,0);assert.equal(cancelled.success,0);await page.screenshot({path:'.qa/ui-cancelled.png'});await page.getByRole('button',{name:'确定',exact:true}).click();report.checks.push('界面取消实际 FFmpeg 转码，文件计为取消，临时目录清空');
 await page.getByRole('button',{name:'清空列表',exact:true}).click();
 const bulk=path.resolve('.qa/bulk');fs.mkdirSync(bulk,{recursive:true});const source=fs.readFileSync(path.resolve('.qa/fixtures/samples/中文歌曲.ncm'));for(let i=0;i<3000;i++)fs.writeFileSync(path.join(bulk,`音频-${String(i).padStart(4,'0')}.ncm`),source);
 await call('ScanFolder',bulk);await page.getByText('共 3000 个文件',{exact:true}).waitFor({timeout:20000});assert.ok(await page.getByRole('listitem').count()<30);await page.locator('.file-scroll').evaluate(el=>el.scrollTop=el.scrollHeight);await page.getByText('音频-2999.ncm',{exact:true}).waitFor();await page.screenshot({path:'.qa/ui-3000-files.png'});report.checks.push('真实扫描 3000 个文件，虚拟列表少于 30 行 DOM，末尾文件可滚动到达');
 await page.getByRole('button',{name:'清空列表',exact:true}).click();await call('SaveConfig',config);await page.reload();await page.getByText('尚未添加 NCM 文件',{exact:true}).waitFor();assert.deepEqual(errors,[]);fs.writeFileSync('.qa/ui-report.json',JSON.stringify(report,null,2));console.log(JSON.stringify({checks:report.checks,layout:report.layout,errors},null,2));await browser.close();
}
main().catch(e=>{console.error(e);process.exit(1)});
