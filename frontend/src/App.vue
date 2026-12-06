<script setup lang="ts">
import {computed,onMounted,onUnmounted,ref} from 'vue'
import {Events,Window} from '@wailsio/runtime'
import * as Service from '../bindings/ndtool/backend/app/appservice'
import type {AppInfo,Config,FileItem,ProgressEvent,ScanInfo,Summary,TaskInfo} from './types'
import {stageNames} from './types'
import Icon from './components/Icon.vue'
import FileList from './components/FileList.vue'
import ResultDialog from './components/ResultDialog.vue'
import logo from './assets/NDTOOL.png'

const emptyTask=():TaskInfo=>({taskId:'',revision:0,total:0,completed:0,success:0,failed:0,cancelled:0,overall:0,running:false,cancelling:false,elapsed:0,logPath:'',logError:'',files:[]})
const task=ref<TaskInfo>(emptyTask())
const config=ref<Config>({outputDir:'',workerCount:2,mp3Bitrate:'320k',scanSubdirectories:true,preserveDirectoryStructure:true,networkAccess:false,overwriteExisting:false})
const info=ref<AppInfo>({name:'NDTOOL',version:'1.0.0',ready:false,checking:true,error:'',warnings:[]})
const scan=ref<ScanInfo>({id:'',running:false,found:0,added:0,skipped:0,cancelled:false,error:''})
const result=ref<TaskInfo|null>(null)
const notice=ref('');const busy=ref(false);const settings=ref(false);const about=ref(false)
const locked=computed(()=>task.value.running||scan.value.running||busy.value)
const active=computed(()=>task.value.files.filter(f=>f.status==='running'))
const progress=computed(()=>Math.floor(task.value.overall))
const readyCount=computed(()=>task.value.files.filter(f=>f.status==='pending'||f.status==='failed'||f.status==='cancelled').length)
const index=new Map<string,number>();const unsubscribes:Array<()=>void>=[]
function setTask(next:TaskInfo){
  if(next.revision<task.value.revision){
    // A progress event can beat the StartConversion response. Merge the older
    // snapshot per file so waiting rows still reset for the new batch.
    if(next.taskId!==task.value.taskId)return
    for(const file of next.files){const i=index.get(file.id);if(i!==undefined && file.revision>task.value.files[i].revision)task.value.files[i]=file}
    return
  }
  task.value=next;index.clear();next.files.forEach((f,i)=>index.set(f.id,i))
}
function summary(next:Summary){if(next.revision>=task.value.revision)Object.assign(task.value,{...next,files:task.value.files})}
function onProgress(event:ProgressEvent){
  if(event.taskId!==task.value.taskId && event.revision<task.value.revision)return
  const i=index.get(event.file.id)
  if(i!==undefined && event.file.revision>task.value.files[i].revision)task.value.files[i]=event.file
  const {file,...status}=event;summary(status)
}
async function perform(action:()=>Promise<unknown>){if(busy.value)return;busy.value=true;notice.value='';try{await action()}catch(e){notice.value=e instanceof Error?e.message:String(e)}finally{busy.value=false}}
async function refresh(){setTask(await Service.GetTaskStatus())}
async function start(){await perform(async()=>{result.value=null;setTask(await Service.StartConversion())})}
async function cancel(){await perform(async()=>{await Service.CancelConversion();await refresh()})}
async function selectFiles(){await perform(async()=>setTask(await Service.SelectFiles()))}
async function selectFolder(){await perform(async()=>{await Service.SelectFolder();scan.value=await Service.GetScanStatus();if(!scan.value.running)await refresh()})}
async function saveSettings(){await perform(async()=>{try{config.value=await Service.SaveConfig(config.value)}catch(e){config.value=await Service.GetConfig();throw e}})}
async function finishScan(next:ScanInfo){scan.value=next;await refresh();notice.value=next.error||(next.cancelled?`扫描已取消，已添加 ${next.added} 个文件。`:`扫描完成，发现 ${next.found} 个 NCM 文件，新增 ${next.added} 个${next.skipped?`，跳过 ${next.skipped} 个不可访问文件或链接`:''}。`)}
onMounted(async()=>{
  for(const name of ['conversion:progress','conversion:file-started','conversion:file-completed'])unsubscribes.push(Events.On(name,e=>onProgress(e.data as ProgressEvent)))
  unsubscribes.push(Events.On('conversion:cancelling',e=>summary(e.data as Summary)))
  for(const name of ['conversion:completed','conversion:cancelled'])unsubscribes.push(Events.On(name,e=>{const next=e.data as TaskInfo;if(next.revision>=task.value.revision){setTask(next);result.value=next}}))
  unsubscribes.push(Events.On('scan:progress',e=>{scan.value=e.data as ScanInfo}))
  for(const name of ['scan:completed','scan:cancelled'])unsubscribes.push(Events.On(name,e=>{void finishScan(e.data as ScanInfo).catch(err=>notice.value=String(err))}))
  unsubscribes.push(Events.On('app:ready',e=>{info.value=e.data as AppInfo}))
  await perform(async()=>{const [appInfo,c,status,scanStatus]=await Promise.all([Service.GetAppInfo(),Service.GetConfig(),Service.GetTaskStatus(),Service.GetScanStatus()]);info.value=appInfo;config.value=c;setTask(status);scan.value=scanStatus;if(appInfo.warnings.length)notice.value=appInfo.warnings.join('；')})
})
onUnmounted(()=>unsubscribes.forEach(fn=>fn()))
function openOutput(){void perform(()=>Service.OpenOutputDir())}
function openLog(){void perform(()=>Service.OpenFailureLog())}
</script>

<template>
  <div class="app-shell">
    <header class="titlebar"><div class="brand"><img :src="logo" alt="NDTOOL 图标" draggable="false"/><div><h1>NDTOOL</h1><p>音频格式转换工具</p></div></div><div class="window-actions"><button class="icon-button" title="关于 NDTOOL" aria-label="关于 NDTOOL" @click="about=!about"><Icon name="info" :size="16"/></button><span class="window-divider"/><button class="icon-button" title="最小化" aria-label="最小化" @click="Window.Minimise()"><Icon name="min" :size="16"/></button><button class="icon-button" title="最大化 / 还原" aria-label="最大化或还原" @click="Window.ToggleMaximise()"><Icon name="max" :size="13"/></button><button class="icon-button window-close" title="关闭" aria-label="关闭应用" @click="Window.Close()"><Icon name="close" :size="17"/></button></div></header>
    <main>
      <section class="import-panel glass-panel" aria-label="文件与导出设置">
        <div class="import-actions"><button class="button glass-button" :disabled="locked" @click="selectFiles"><Icon name="file"/>选择文件</button><button class="button glass-button" :disabled="locked" @click="selectFolder"><Icon name="folder"/>选择文件夹</button><div class="action-spacer"/><button class="button glass-button" :disabled="locked" @click="perform(async()=>config=await Service.SelectOutputDir())"><Icon name="export"/>导出目录</button><button class="icon-button settings-toggle" :class="{selected:settings}" :disabled="locked" aria-label="扫描设置" title="扫描设置" @click="settings=!settings"><Icon name="settings"/></button></div>
        <div class="output-row"><span>导出至</span><button class="output-path" :title="config.outputDir" @click="openOutput">{{config.outputDir||'正在读取导出目录…'}}</button><button class="icon-button" aria-label="打开导出目录" title="打开导出目录" @click="openOutput"><Icon name="arrow" :size="15"/></button></div>
        <div v-if="settings" class="settings-row"><label><input v-model="config.scanSubdirectories" type="checkbox" :disabled="locked" @change="saveSettings"/>扫描子文件夹</label><label><input v-model="config.preserveDirectoryStructure" type="checkbox" :disabled="locked" @change="saveSettings"/>保留文件夹结构</label></div>
      </section>
      <div v-if="info.error" class="notice error" role="alert"><Icon name="info" :size="15"/><span>{{info.error}}</span><button @click="perform(async()=>info=await Service.RetryTools())">重新检查</button></div>
      <div v-else-if="notice" class="notice" role="status"><span>{{notice}}</span><button class="icon-button" aria-label="关闭提示" @click="notice=''"><Icon name="close" :size="13"/></button></div>
      <section class="queue-section" aria-label="转换队列"><div class="section-heading"><h2>待转换文件</h2><span v-if="scan.running" class="scanning"><i/>已发现 {{scan.found}} 个 <button @click="perform(()=>Service.CancelScan())">取消扫描</button></span><span v-else class="queue-count">共 {{task.files.length}} 个文件</span></div><div class="glass-panel list-panel"><FileList :files="task.files" :locked="locked" @remove="id=>perform(async()=>setTask(await Service.RemoveFile(id)))"/></div></section>
      <section class="progress-section" aria-label="总体转换进度"><div class="progress-heading"><span>{{task.running?(task.cancelling?'正在取消，请稍候…':'正在转换'):task.taskId?(task.cancelled?'转换已取消':'转换已结束'):'准备就绪'}}</span><span v-if="task.taskId" class="progress-count">{{task.completed}} / {{task.total}}<b>{{progress}}<small>%</small></b></span><span v-else class="muted">{{readyCount?`${readyCount} 个文件等待转换`:'添加文件后即可开始'}}</span></div><div class="progress-track" role="progressbar" :aria-valuenow="progress" aria-valuemin="0" aria-valuemax="100" aria-label="总体进度"><i :style="{width:`${task.overall}%`}"/></div><div class="activity-line"><span v-if="active.length" :title="active.map(f=>f.name+' · '+stageNames[f.stage]).join('\n')">{{active[0].name}}<span class="activity-stage">· {{stageNames[active[0].stage]}}{{active.length>1?` · 另有 ${active.length-1} 个任务`:''}}</span></span><span v-else-if="task.taskId">成功 {{task.success}}<span class="dot-separator">·</span>失败 {{task.failed}}<span v-if="task.cancelled"><span class="dot-separator">·</span>取消 {{task.cancelled}}</span></span><span v-else>保留原音质 MP3 · 无损音频转为 320 kbps MP3</span></div></section>
      <footer class="bottom-actions"><button class="button subtle clear-button" :disabled="locked||!task.files.length" @click="perform(async()=>setTask(await Service.ClearTask()))"><Icon name="trash" :size="16"/>清空列表</button><span class="local-hint"><Icon name="shield" :size="13"/>仅在本地处理</span><button v-if="task.running" class="button cancel-button" :disabled="task.cancelling||busy" @click="cancel"><Icon name="stop" :size="17"/>{{task.cancelling?'正在取消…':'取消转换'}}</button><button v-else class="button primary start-button" :disabled="locked||!task.files.length||!info.ready" @click="start"><Icon name="play" :size="16"/>{{info.checking?'检查环境…':'开始转换'}}</button></footer>
    </main>
    <div v-if="about" class="about-popover glass-panel" role="status"><strong>NDTOOL {{info.version}}</strong><p>NCM → MP3 批量转换工具</p><p>本地转换 · 保留原文件 · 自动处理重名</p><button class="button subtle" @click="about=false">知道了</button></div>
    <ResultDialog v-if="result" :result="result" @close="result=null" @open-output="openOutput" @open-log="openLog"/>
  </div>
</template>
