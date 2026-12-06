# NDTOOL 本地维护记录

基线：官方 v1.7.5，提交 a62f5156f0cc2f87661bf9e06f6ca54a004f6276。
来源：https://git.taurusxin.com/taurusxin/ncmdump-go
原始 MIT 许可证及版权保存在 LICENSE。原算法的 buildKeyBox 和逐字节音频 XOR 逻辑保留。

- 增加 DumpWithOptions、Close、FixMetadataTo，原 Dump/FixMetadata API 继续可用。
- 对固定字段使用完整读取，限制密钥/元数据/封面长度，校验 AES 块与填充，关闭所有句柄。
- 解密按原 32 KiB 块处理；支持 context、进度、短写检查及失败清理。
- 严格识别 MP3/FLAC；无效元数据、缺失或损坏图片降级为警告。
- 元数据修复使用指定工作副本；FLAC 仅有界读取元数据，音频帧流式复制。
- 网络封面默认关闭；本项目产品运行中不调用联网分支。
- 在根项目的集成测试中验证真实 FFmpeg/FFprobe 输出、MP3 音频流不变及错误隔离。
