package model

type FileItem struct {
	ID          string  `json:"id"`
	Path        string  `json:"path"`
	Name        string  `json:"name"`
	Size        int64   `json:"size"`
	RelativeDir string  `json:"relativeDir"`
	Status      string  `json:"status"`
	Stage       string  `json:"stage"`
	Progress    float64 `json:"progress"`
	Error       string  `json:"error"`
	OutputPath  string  `json:"outputPath"`
	Warning     string  `json:"warning"`
	Revision    uint64  `json:"revision"`
}

type Summary struct {
	TaskID     string  `json:"taskId"`
	Revision   uint64  `json:"revision"`
	Total      int     `json:"total"`
	Completed  int     `json:"completed"`
	Success    int     `json:"success"`
	Failed     int     `json:"failed"`
	Cancelled  int     `json:"cancelled"`
	Overall    float64 `json:"overall"`
	Running    bool    `json:"running"`
	Cancelling bool    `json:"cancelling"`
	Elapsed    float64 `json:"elapsed"`
	LogPath    string  `json:"logPath"`
	LogError   string  `json:"logError"`
}

type TaskInfo struct {
	Summary
	Files []FileItem `json:"files"`
}

type ProgressEvent struct {
	Summary
	File FileItem `json:"file"`
}

type ScanInfo struct {
	ID        string `json:"id"`
	Running   bool   `json:"running"`
	Found     int    `json:"found"`
	Added     int    `json:"added"`
	Skipped   int    `json:"skipped"`
	Cancelled bool   `json:"cancelled"`
	Error     string `json:"error"`
}

type Emit func(string, any)

func StageName(stage string) string {
	names := map[string]string{"checking": "检查文件", "decrypting": "NCM 解密", "identifying": "识别音频格式", "metadata": "处理音频信息", "transcoding": "MP3 转码", "validating": "校验 MP3", "finalizing": "写入文件", "completed": "已完成", "cancelled": "已取消"}
	if name, ok := names[stage]; ok {
		return name
	}
	return "等待转换"
}
