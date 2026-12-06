# NDTOOL 开发说明

## 固定版本

- Go module：`ndtool`，Go 1.26.0 语言基线；本机验证使用 Go 1.26.4。
- Wails / runtime：3.1.0，完全使用 v3 Application、Service、Event、Dialog API。
- Vue：3.5.47；Vite：8.4.1；TypeScript：5.9.3；vue-tsc：3.4.0。
- ncmdump-go：1.7.5，本地 replace 指向 `third_party/ncmdump-go`，上游提交 `a62f5156f0cc2f87661bf9e06f6ca54a004f6276`。
- FFmpeg / FFprobe：8.1.1-full_build-www.gyan.dev，原构建配置及 SHA-256 在 `licenses/`。

依赖变更应明确更新版本锁，并重新跑相关集成测试。不要执行未经检查的 `go get -u` 或自动升级全部 npm 依赖。

## 模块职责

| 目录 | 职责 |
|---|---|
| `backend/app` | Wails 服务、原生对话框、扫描状态、配置与任务入口、退出清理 |
| `backend/ncm` | 真实转换流程和元数据副本降级 |
| `backend/audio` | 隐藏 FFmpeg 进程、进度解析、FFprobe 校验、超时和取消 |
| `backend/task` | Worker Pool、队列锁定、异常隔离、统计、事件与任务日志 |
| `backend/file` | 递归扫描、输出检查、流式复制、临时目录范围检查、原子防覆盖提交 |
| `backend/config` | 配置纠错、相对路径解析、原子保存和不可写回退 |
| `backend/logger` | 每日运行日志与逐任务失败报告 |
| `backend/model` | 服务返回值和事件数据结构 |
| `frontend/src` | Vue 界面、虚拟列表、结果弹窗、样式令牌 |
| `frontend/bindings` | Wails 自动生成绑定，不手改 |
| `third_party/ncmdump-go` | 保留原算法的维护副本，详细变更见 LOCAL_CHANGES.md |

## 数据流与文件安全

每个文件按检查 → 解密 → 格式识别 → 元数据 → 必要时转码 → FFprobe 校验 → 提交处理。只有 FFprobe 检测到 MP3 音频流、MP3 容器及正的有效时长才提交成功。

解密按原 32 KiB 数据块执行并检查 context；AES 输入、密钥、元数据、封面、ID3 和 FLAC 嵌套字段都做有界检查。FLAC 元数据修复仅读取元数据块，后续音频按 64 KiB 复制。不会用 go-flac 的整文件加载路径处理大音频。

原始解密音频和元数据工作副本位于当前输出盘的 `.ndtool-temp/task-任务号-file-文件号-随机值`，带固定 `.owner` 标记。元数据异常时退回未修改的解密音频。清理要求目录为该根目录直接子目录、名称合法、非链接、所有权标记匹配。只清理本程序创建的工作目录；启动时只回收超过 7 天的已标记目录。

Windows 正式输出采用不带 `MOVEFILE_REPLACE_EXISTING` 的 `MoveFileEx`，以同盘原子重命名提交；名称冲突则递增序号。防覆盖由 OS 操作保证，并非先判断文件存在再普通覆盖。多个进程竞争同名也不会覆盖。已提交的文件即使遇到紧随其后的取消仍计为成功。

Worker Pool 默认为 2，可配置 1–4。每个文件独立 context/临时目录，panic 在文件边界恢复并将堆栈写入运行日志。取消会停止新任务分派、终止 FFmpeg、等待子进程退出和清理，将等待任务计为取消。应用关闭时也会取消并等待清理。

## 进度与状态同步

解密进度来自实际字节数，转码进度来自 `-progress pipe:1` 的 `out_time_us` / FFprobe 时长。阶段权重为检查/解密 0–40%、元数据约 41–43%、FLAC 转码 45–92%、校验 94%、提交 98%。这些是整个处理流程的阶段权重，不是伪造的时间动画。

每文件进度至少按 100 ms 节流；阶段和终态变化立即推送。Wails 事件附带 taskId、全局 revision、文件 revision。前端分别比较任务和文件版本，处理乱序事件；只在初始化、扫描结束或用户操作后读取完整快照，不使用周期性状态轮询。窗口中的文件列表只渲染可见行和缓冲行。

## 开发与 UI 验证

正常构建使用 `scripts/build.ps1`。Wails CLI 自身构建在 3.1.0 需要进程环境 `WAILS_EXP_USE_WAKE=1`。自定义脚本生成的根目录 `.syso` 在构建结束后移除，避免与 Wake 自动生成资源重复。

生成自有测试样本：

```powershell
go run -tags ndtool_test ./cmd/fixtures
```

样本和证据保存在 `.qa/`，不在发布目录。自动化界面测试使用测试专用构建：

```powershell
npm install --prefix .qa/browser --save-exact playwright@1.65.2
go build -tags ndtool_qa -o dist/NDTOOL/NDTOOL-QA.exe .
# 先关闭已运行的 NDTOOL，再启动 NDTOOL-QA.exe
node scripts/qa-ui.cjs
```

`ndtool_qa` 仅开启本机 WebView2 CDP 端口 9345，允许测试真实 Go 服务、Wails 事件和 Vue DOM。发布构建使用 `production`，不包含这个调试入口。自动化通过实际服务添加/扫描文件，随后点击真实界面按钮；没有替换转换结果或模拟进度。

发布前关闭测试程序，把 QA EXE 留在开发证据目录；只打包 NDTOOL.exe、原图标、默认配置、tools、空 output/logs、licenses 和使用说明。

## 第三方副本维护

原官方密钥盒算法及音频 XOR 未重新设计。新增 `DumpWithOptions`、`Close`、`FixMetadataTo`，并额外提供 context 版本的元数据修复。旧 API 保留。测试封装使用同一原始 XOR 函数生成自有样本，受 `ndtool_test` 标签限制。

若需要重新生成图标，使用原 `NDTOOL.png` 输出包含 16/32/48/64/128/256 尺寸的 ICO。不要替换品牌图片。`scripts/collect-licenses.py` 为维护者工具，用于更新锁定依赖的许可证副本，运行程序及普通构建均不依赖 Python。
