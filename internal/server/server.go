// Package server 提供本地 HTTP API 与内嵌前端页面。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"time"

	"github.com/cheng035/pikafish-trainer/internal/game"
	"github.com/cheng035/pikafish-trainer/internal/llm"
	"github.com/cheng035/pikafish-trainer/internal/xiangqi"
)

// Server 聚合会话与可选的 LLM 解释器。
type Server struct {
	session *game.Session
	ollama  *llm.Ollama // nil 表示未配置
	webFS   fs.FS
}

// New 创建服务。
func New(session *game.Session, ollama *llm.Ollama, webFS fs.FS) *Server {
	return &Server{session: session, ollama: ollama, webFS: webFS}
}

// Handler 返回完整路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(s.webFS)))
	mux.HandleFunc("POST /api/game/new", s.handleNew)
	mux.HandleFunc("POST /api/game/move", s.handleMove)
	mux.HandleFunc("POST /api/game/undo", s.handleUndo)
	mux.HandleFunc("GET /api/game/hint", s.handleHint)
	mux.HandleFunc("GET /api/game/state", s.handleState)
	mux.HandleFunc("GET /api/difficulties", s.handleDifficulties)
	mux.HandleFunc("GET /api/llm/status", s.handleLLMStatus)
	mux.HandleFunc("POST /api/llm/explain", s.handleLLMExplain)
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// 响应已部分写出，只能记录。
		fmt.Println("write json:", err)
	}
}

func writeErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (s *Server) handleNew(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Difficulty int    `json:"difficulty"`
		Side       string `json:"side"` // "red" | "black"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	side := xiangqi.Red
	if req.Side == "black" {
		side = xiangqi.Black
	}
	if err := s.session.New(req.Difficulty, side); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, s.session.State())
}

func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Move string `json:"move"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.session.PlayerMove(req.Move); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.session.State())
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	if err := s.session.Undo(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.session.State())
}

func (s *Server) handleHint(w http.ResponseWriter, r *http.Request) {
	ev, err := s.session.Hint()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{
		"move":   ev.BestMove,
		"moveCn": ev.BestCN,
		"eval":   ev,
	})
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.session.State())
}

func (s *Server) handleDifficulties(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, game.Difficulties)
}

func (s *Server) handleLLMStatus(w http.ResponseWriter, r *http.Request) {
	if s.ollama == nil {
		writeJSON(w, map[string]any{"configured": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	writeJSON(w, map[string]any{
		"configured": true,
		"available":  s.ollama.Available(ctx),
		"model":      s.ollama.Model,
	})
}

func (s *Server) handleLLMExplain(w http.ResponseWriter, r *http.Request) {
	if s.ollama == nil {
		writeErr(w, http.StatusBadRequest,
			fmt.Errorf("未配置 Ollama：启动时加 -ollama 参数开启"))
		return
	}
	var req struct {
		Ply int `json:"ply"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	p, err := s.session.PlyAt(req.Ply)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	prompt := buildPrompt(p)
	text, err := s.ollama.ExplainMove(r.Context(), prompt)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]string{"explanation": text})
}

// buildPrompt 把一步棋的引擎分析拼成给大模型的上下文。
func buildPrompt(p *game.Ply) string {
	return fmt.Sprintf(
		"%s方走了「%s」。引擎评注：%s。厘兵损失：%d（100=一个兵的价值）。"+
			"走子前引擎首选是「%s」。走子前局面评估（红方视角百分兵）：%d；走子后：%d。"+
			"规则版解释供参考：%s",
		p.Side, p.MoveCN, p.Tag, p.CPLoss,
		p.EvalBefore.BestCN, p.EvalBefore.CPRed, p.EvalAfter.CPRed,
		p.Explanation)
}
