<script setup lang="ts">
import {computed,onMounted,onUnmounted,ref,watch} from 'vue'
import type {FileItem} from '../types'
import {fileSize,stageNames,statusNames} from '../types'
import Icon from './Icon.vue'
const props=defineProps<{files:FileItem[];locked:boolean}>()
defineEmits<{remove:[id:string]}>()
const scroller=ref<HTMLElement>();const top=ref(0);const height=ref(180)
const rowHeight=58
const start=computed(()=>Math.max(0,Math.floor(top.value/rowHeight)-3))
const visible=computed(()=>props.files.slice(start.value,start.value+Math.ceil(height.value/rowHeight)+6))
let observer:ResizeObserver|undefined
onMounted(()=>{observer=new ResizeObserver(e=>{height.value=e[0].contentRect.height});if(scroller.value)observer.observe(scroller.value)})
onUnmounted(()=>observer?.disconnect())
watch(()=>props.files.length,()=>{if(scroller.value && top.value>props.files.length*rowHeight){scroller.value.scrollTop=0;top.value=0}})
</script>
<template>
  <div ref="scroller" class="file-scroll" role="list" aria-label="待转换文件" @scroll="top=($event.target as HTMLElement).scrollTop">
    <div v-if="!files.length" class="empty-state"><div class="empty-icon"><Icon name="music" :size="28"/></div><strong>尚未添加 NCM 文件</strong><p>选择文件或文件夹开始转换</p><span class="format-pill">NCM <span>→</span> MP3</span></div>
    <div v-else :style="{height:`${files.length*rowHeight}px`,position:'relative'}">
      <div :style="{transform:`translateY(${start*rowHeight}px)`}">
        <div v-for="(file,i) in visible" :key="file.id" class="file-row" :class="file.status" role="listitem" :title="[file.path,file.outputPath&&'导出：'+file.outputPath,file.error,file.warning].filter(Boolean).join('\n')">
          <span class="file-number">{{String(start+i+1).padStart(2,'0')}}</span>
          <div class="file-symbol"><Icon :name="file.status==='success'?'check':'music'" :size="17"/></div>
          <div class="file-details"><div class="file-name">{{file.name}}</div><div class="file-meta"><span>{{fileSize(file.size)}}</span><span v-if="file.outputPath" class="output-name">→ {{file.outputPath.split(/[\\/]/).pop()}}</span><span v-else-if="file.status==='running'">{{stageNames[file.stage]}}</span><span v-else-if="file.error" class="file-error">{{file.error}}</span></div></div>
          <div class="file-status"><span v-if="file.status==='running'">{{Math.floor(file.progress)}}%</span><span v-else>{{statusNames[file.status]}}</span><div v-if="file.status==='running'" class="mini-progress"><i :style="{width:`${file.progress}%`}"/></div></div>
          <button class="icon-button remove" :disabled="locked" :aria-label="'移除 '+file.name" @click="$emit('remove',file.id)"><Icon name="close" :size="14"/></button>
        </div>
      </div>
    </div>
  </div>
</template>
