<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import type {TaskInfo} from '../types'
import Icon from './Icon.vue'
const props=defineProps<{result:TaskInfo}>()
defineEmits<{close:[];openOutput:[];openLog:[]}>()
const failures=computed(()=>props.result.files.filter(f=>f.status==='failed'))
const dialog=ref<HTMLDialogElement>()
onMounted(()=>dialog.value?.showModal())
</script>
<template><dialog ref="dialog" class="result-dialog" @cancel.prevent="$emit('close')"><div class="dialog-head"><div class="result-icon" :class="{warning:result.failed||result.cancelled}"><Icon :name="result.failed||result.cancelled?'info':'check'" :size="25"/></div><button class="icon-button" aria-label="关闭结果" @click="$emit('close')"><Icon name="close"/></button></div><h2>{{result.cancelled?'转换已取消':'批量转换完成'}}</h2><p class="dialog-description">{{result.cancelled?'已保留成功导出的 MP3 文件。':result.failed?'部分文件未能转换，请查看失败详情。':'所有文件均已成功转换为 MP3。'}}</p><div class="result-numbers"><div><b>{{result.success}}</b><span>成功</span></div><div><b>{{result.failed}}</b><span>失败</span></div><div><b>{{result.cancelled}}</b><span>取消</span></div><div><b>{{result.elapsed.toFixed(1)}}<small>秒</small></b><span>总耗时</span></div></div><div v-if="failures.length" class="failure-list"><strong>失败文件</strong><p v-for="file in failures.slice(0,5)" :key="file.id" :title="file.error">{{file.name}}</p><p v-if="failures.length>5" class="muted">另有 {{failures.length-5}} 个失败文件</p></div><p v-if="result.logError" class="notice-text">{{result.logError}}</p><div class="dialog-actions"><button v-if="result.logPath" class="button subtle" @click="$emit('openLog')"><Icon name="log"/>查看日志</button><button class="button glass-button" @click="$emit('openOutput')">打开导出目录</button><button class="button primary" autofocus @click="$emit('close')">确定</button></div></dialog></template>
