// Package uci 封装与 Pikafish 的 UCI 协议通信。
package uci

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MateScore 把"N 步杀"折算成厘兵分值时的基准（足够大即可）。
const MateScore = 100000

// PVInfo 一条 multipv 分析结果。
type PVInfo struct {
	MultiPV int      // 1 起
	Depth   int
	ScoreCP int      // 行棋方视角的厘兵分；杀棋折算为 ±(MateScore-步数)
	MateIn  int      // 非 0 表示 N 步杀（正=行棋方杀对方）
	PV      []string // 主变着法序列（UCI 坐标）
	WDLWin  int      // 千分比胜率（行棋方视角），引擎开启 UCI_ShowWDL 时有值
	WDLDraw int
	WDLLoss int
}

// SearchResult go 命令的完整结果。
type SearchResult struct {
	BestMove string
	Lines    []PVInfo // 按 multipv 序号排列的最终深度结果
}

// Limits 搜索限制；零值字段不生效。
type Limits struct {
	MovetimeMs int
	Depth      int
	Nodes      int
}

// Engine 一个 Pikafish 进程。所有方法串行化，并发安全。
type Engine struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	name   string
}

// New 启动引擎进程。binPath 为引擎二进制路径，工作目录设为其所在目录，
// 使默认 EvalFile（pikafish.nnue）能被找到。
func New(binPath string) (*Engine, error) {
	cmd := exec.Command(binPath)
	cmd.Dir = filepath.Dir(binPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start engine %s: %w", binPath, err)
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	e := &Engine{cmd: cmd, stdin: stdin, stdout: sc}
	if err := e.handshake(); err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	return e, nil
}

func (e *Engine) send(line string) error {
	if _, err := io.WriteString(e.stdin, line+"\n"); err != nil {
		return fmt.Errorf("engine write: %w", err)
	}
	return nil
}

// handshake 执行 uci 握手并等待 uciok。
func (e *Engine) handshake() error {
	if err := e.send("uci"); err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for e.stdout.Scan() {
		line := e.stdout.Text()
		if strings.HasPrefix(line, "id name ") {
			e.name = strings.TrimPrefix(line, "id name ")
		}
		if line == "uciok" {
			return nil
		}
		if time.Now().After(deadline) {
			break
		}
	}
	return fmt.Errorf("engine handshake failed (no uciok)")
}

// Name 引擎自报的名字。
func (e *Engine) Name() string { return e.name }

// SetOption 设置 UCI 选项并同步等待就绪。
func (e *Engine) SetOption(name string, value any) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.send(fmt.Sprintf("setoption name %s value %v", name, value)); err != nil {
		return err
	}
	return e.syncReady()
}

// syncReady 发送 isready 并等待 readyok（调用方须已持锁）。
func (e *Engine) syncReady() error {
	if err := e.send("isready"); err != nil {
		return err
	}
	for e.stdout.Scan() {
		if e.stdout.Text() == "readyok" {
			return nil
		}
	}
	return fmt.Errorf("engine not ready (stream closed)")
}

// NewGame 通知引擎新对局开始。
func (e *Engine) NewGame() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.send("ucinewgame"); err != nil {
		return err
	}
	return e.syncReady()
}

// Search 对给定 FEN 局面执行一次搜索，返回最终各 multipv 线路与最佳着法。
func (e *Engine) Search(fen string, lim Limits) (*SearchResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.send("position fen " + fen); err != nil {
		return nil, err
	}
	goCmd := "go"
	switch {
	case lim.Depth > 0:
		goCmd += fmt.Sprintf(" depth %d", lim.Depth)
	case lim.Nodes > 0:
		goCmd += fmt.Sprintf(" nodes %d", lim.Nodes)
	case lim.MovetimeMs > 0:
		goCmd += fmt.Sprintf(" movetime %d", lim.MovetimeMs)
	default:
		goCmd += " movetime 1000"
	}
	if err := e.send(goCmd); err != nil {
		return nil, err
	}

	res := &SearchResult{}
	latest := map[int]PVInfo{} // multipv -> 最新 info
	for e.stdout.Scan() {
		line := e.stdout.Text()
		if strings.HasPrefix(line, "info ") && strings.Contains(line, " pv ") {
			if pv, ok := parseInfo(line); ok {
				latest[pv.MultiPV] = pv
			}
		}
		if strings.HasPrefix(line, "bestmove") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				res.BestMove = fields[1]
			}
			break
		}
	}
	for i := 1; ; i++ {
		pv, ok := latest[i]
		if !ok {
			break
		}
		res.Lines = append(res.Lines, pv)
	}
	if res.BestMove == "" || res.BestMove == "(none)" {
		return nil, fmt.Errorf("engine returned no bestmove")
	}
	return res, nil
}

// parseInfo 解析一行 info，要求包含 pv 字段。
func parseInfo(line string) (PVInfo, bool) {
	f := strings.Fields(line)
	info := PVInfo{MultiPV: 1}
	for i := 0; i < len(f); i++ {
		switch f[i] {
		case "depth":
			info.Depth = atoi(f, i+1)
		case "multipv":
			info.MultiPV = atoi(f, i+1)
		case "score":
			if i+2 < len(f) {
				v := atoi(f, i+2)
				switch f[i+1] {
				case "cp":
					info.ScoreCP = v
				case "mate":
					info.MateIn = v
					if v > 0 {
						info.ScoreCP = MateScore - v
					} else {
						info.ScoreCP = -MateScore - v
					}
				}
			}
		case "wdl":
			if i+3 < len(f) {
				info.WDLWin = atoi(f, i+1)
				info.WDLDraw = atoi(f, i+2)
				info.WDLLoss = atoi(f, i+3)
			}
		case "pv":
			info.PV = append([]string{}, f[i+1:]...)
			i = len(f)
		}
	}
	if len(info.PV) == 0 {
		return info, false
	}
	return info, true
}

func atoi(f []string, i int) int {
	if i >= len(f) {
		return 0
	}
	n, err := strconv.Atoi(f[i])
	if err != nil {
		return 0
	}
	return n
}

// Close 退出引擎进程。
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.send("quit")
	done := make(chan struct{})
	go func() {
		_ = e.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		_ = e.cmd.Process.Kill()
	}
}
