export interface FileItem { id:string;path:string;name:string;size:number;relativeDir:string;status:string;stage:string;progress:number;error:string;outputPath:string;warning:string;revision:number }
export interface Summary {taskId:string;revision:number;total:number;completed:number;success:number;failed:number;cancelled:number;overall:number;running:boolean;cancelling:boolean;elapsed:number;logPath:string;logError:string}
export interface TaskInfo extends Summary {files:FileItem[]}
export interface ProgressEvent extends Summary {file:FileItem}
export interface ScanInfo {id:string;running:boolean;found:number;added:number;skipped:number;cancelled:boolean;error:string}
export interface Config {outputDir:string;workerCount:number;mp3Bitrate:string;scanSubdirectories:boolean;preserveDirectoryStructure:boolean;networkAccess:boolean;overwriteExisting:boolean}
export interface AppInfo {name:string;version:string;ready:boolean;checking:boolean;error:string;warnings:string[]}
export const stageNames:Record<string,string>={pending:'等待转换',checking:'检查文件',decrypting:'NCM 解密',identifying:'识别音频格式',metadata:'处理音频信息',transcoding:'MP3 转码',validating:'校验 MP3',finalizing:'写入文件',completed:'已完成',cancelled:'已取消'}
export const statusNames:Record<string,string>={pending:'等待转换',running:'正在转换',success:'转换成功',failed:'转换失败',cancelled:'已取消'}
export function fileSize(n:number) {if(n<1024)return `${n} B`;if(n<1024**2)return `${(n/1024).toFixed(1)} KB`;if(n<1024**3)return `${(n/1024**2).toFixed(1)} MB`;return `${(n/1024**3).toFixed(2)} GB`}
