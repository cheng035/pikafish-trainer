// pikafish-trainer：基于皮卡鱼引擎的中国象棋本地训练工具。
//
// 启动后在浏览器打开 http://127.0.0.1:<port> 即可人机对弈，
// 每步棋实时评分、支持无限悔棋与提示、多档难度，可选 Ollama 解释增强。
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/cheng035/pikafish-trainer/internal/game"
	"github.com/cheng035/pikafish-trainer/internal/llm"
	"github.com/cheng035/pikafish-trainer/internal/server"
	"github.com/cheng035/pikafish-trainer/internal/uci"
)

//go:embed web
var webFiles embed.FS

func main() {
	var (
		enginePath  = flag.String("engine", "", "皮卡鱼引擎二进制路径（默认自动在 ./engine 与可执行文件旁查找）")
		port        = flag.Int("port", 8630, "监听端口")
		analysisMs  = flag.Int("analysis-ms", 700, "每步分析耗时（毫秒），越大评分越准但等待越久")
		threads     = flag.Int("threads", 2, "分析引擎线程数")
		ollamaOn    = flag.Bool("ollama", false, "开启 Ollama 大模型解释增强（可选）")
		ollamaURL   = flag.String("ollama-url", "http://localhost:11434", "Ollama 服务地址")
		ollamaModel = flag.String("ollama-model", "qwen2.5:7b", "Ollama 模型名")
		noBrowser   = flag.Bool("no-browser", false, "启动后不自动打开浏览器")
	)
	flag.Parse()

	bin, err := findEngine(*enginePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误：", err)
		fmt.Fprintln(os.Stderr, "请先运行 scripts/get-engine.sh 下载引擎，或用 -engine 指定路径。")
		os.Exit(1)
	}

	playEng, err := uci.New(bin)
	if err != nil {
		fatal("启动陪练引擎失败", err)
	}
	defer playEng.Close()
	analysisEng, err := uci.New(bin)
	if err != nil {
		fatal("启动分析引擎失败", err)
	}
	defer analysisEng.Close()

	// 分析引擎全力配置：多线程 + 大 Hash + 输出胜率。
	for name, v := range map[string]any{
		"Threads": *threads, "Hash": 256, "UCI_ShowWDL": true,
	} {
		if err := analysisEng.SetOption(name, v); err != nil {
			fatal("配置分析引擎失败", err)
		}
	}
	if err := playEng.SetOption("Hash", 128); err != nil {
		fatal("配置陪练引擎失败", err)
	}

	var ollama *llm.Ollama
	if *ollamaOn {
		ollama = llm.NewOllama(*ollamaURL, *ollamaModel)
	}

	session := game.NewSession(playEng, analysisEng, *analysisMs)
	webFS, err := fs.Sub(webFiles, "web")
	if err != nil {
		fatal("加载内嵌页面失败", err)
	}
	srv := server.New(session, ollama, webFS)

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	url := "http://" + addr
	fmt.Printf("皮卡鱼训练器已启动：%s\n引擎：%s（%s）\n", url, playEng.Name(), bin)
	if ollama != nil {
		fmt.Printf("Ollama 解释增强：开（%s / %s）\n", *ollamaURL, *ollamaModel)
	} else {
		fmt.Println("Ollama 解释增强：关（启动加 -ollama 开启）")
	}
	if !*noBrowser {
		go openBrowser(url)
	}
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		fatal("HTTP 服务退出", err)
	}
}

func fatal(msg string, err error) {
	fmt.Fprintf(os.Stderr, "错误：%s：%v\n", msg, err)
	os.Exit(1)
}

// findEngine 依次尝试：显式参数 → ./engine/pikafish → 可执行文件同级 engine/。
func findEngine(explicit string) (string, error) {
	var candidates []string
	if explicit != "" {
		candidates = append(candidates, explicit)
	} else {
		candidates = append(candidates, filepath.Join("engine", "pikafish"))
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), "engine", "pikafish"))
		}
	}
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if st, err := os.Stat(abs); err == nil && !st.IsDir() {
			return abs, nil
		}
	}
	return "", fmt.Errorf("找不到皮卡鱼引擎（尝试过：%v）", candidates)
}

// openBrowser 等服务起来后用系统默认浏览器打开页面（失败无所谓）。
func openBrowser(url string) {
	time.Sleep(300 * time.Millisecond)
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", url).Start()
	case "linux":
		_ = exec.Command("xdg-open", url).Start()
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
}
