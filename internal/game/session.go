// Package game 管理一局人机对弈：行棋、评分、悔棋、提示与终局判定。
package game

import (
	"fmt"
	"math/rand"
	"sync"

	"github.com/cheng035/pikafish-trainer/internal/uci"
	"github.com/cheng035/pikafish-trainer/internal/xiangqi"
)

// Eval 红方视角的局面评估。
type Eval struct {
	CPRed    int      `json:"cpRed"`              // 厘兵分，正=红优
	MateRed  int      `json:"mateRed,omitempty"`  // 非 0 表示 N 步杀（正=红杀黑）
	WinRed   int      `json:"winRed"`             // 千分比
	Draw     int      `json:"draw"`
	WinBlack int      `json:"winBlack"`
	BestMove string   `json:"bestMove,omitempty"` // 该局面行棋方的引擎首选
	BestCN   string   `json:"bestCN,omitempty"`
	PV       []string `json:"-"`
	Valid    bool     `json:"valid"` // 终局局面无评估
}

// Ply 一步棋的完整记录。
type Ply struct {
	N           int    `json:"n"` // 第几个半回合，从 1 起
	Side        string `json:"side"`
	MoveUCI     string `json:"moveUci"`
	MoveCN      string `json:"moveCn"`
	Captured    string `json:"captured,omitempty"`
	Check       bool   `json:"check"`
	FenBefore   string `json:"-"`
	FenAfter    string `json:"-"`
	EvalBefore  Eval   `json:"evalBefore"`
	EvalAfter   Eval   `json:"evalAfter"`
	CPLoss      int    `json:"cpLoss"` // 行棋方视角损失（≥0）
	Tag         string `json:"tag"`
	Explanation string `json:"explanation"`
	ByPlayer    bool   `json:"byPlayer"`
}

// Session 一局对弈。同一时刻只有一局（本地单用户工具）。
type Session struct {
	mu         sync.Mutex
	board      *xiangqi.Board
	playerSide byte
	diff       Difficulty
	plies      []Ply
	initEval   Eval
	over       bool
	result     string // 终局描述
	repCount   map[string]int

	playEng    *uci.Engine
	analysisEng *uci.Engine
	analysisMs int
	rng        *rand.Rand
}

// NewSession 创建会话并持有两个引擎实例（陪练引擎按难度弱化，分析引擎全力）。
func NewSession(playEng, analysisEng *uci.Engine, analysisMs int) *Session {
	return &Session{
		playEng:     playEng,
		analysisEng: analysisEng,
		analysisMs:  analysisMs,
		rng:         rand.New(rand.NewSource(rand.Int63())),
	}
}

// analyze 用分析引擎评估局面，转成红方视角。
func (s *Session) analyze(b *xiangqi.Board) (Eval, error) {
	if over, _ := b.GameOver(); over {
		return Eval{}, nil // 终局无需引擎评估
	}
	res, err := s.analysisEng.Search(b.FEN(), uci.Limits{MovetimeMs: s.analysisMs})
	if err != nil {
		return Eval{}, fmt.Errorf("analysis search: %w", err)
	}
	line := res.Lines[0]
	ev := Eval{Valid: true, BestMove: res.BestMove, PV: line.PV}
	if m, err := xiangqi.ParseMove(res.BestMove); err == nil {
		ev.BestCN = b.MoveCN(m)
	}
	stm := b.Turn
	if stm == xiangqi.Red {
		ev.CPRed, ev.MateRed = line.ScoreCP, line.MateIn
		ev.WinRed, ev.Draw, ev.WinBlack = line.WDLWin, line.WDLDraw, line.WDLLoss
	} else {
		ev.CPRed, ev.MateRed = -line.ScoreCP, -line.MateIn
		ev.WinRed, ev.Draw, ev.WinBlack = line.WDLLoss, line.WDLDraw, line.WDLWin
	}
	return ev, nil
}

// New 开始新对局。
func (s *Session) New(diffID int, playerSide byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.diff = DifficultyByID(diffID)
	s.playerSide = playerSide
	b, err := xiangqi.ParseFEN(xiangqi.StartFEN)
	if err != nil {
		return err
	}
	s.board = b
	s.plies = nil
	s.over = false
	s.result = ""
	s.repCount = map[string]int{b.FEN(): 1}
	if err := s.playEng.NewGame(); err != nil {
		return err
	}
	if err := s.playEng.SetOption("MultiPV", s.diff.MultiPV); err != nil {
		return err
	}
	if err := s.analysisEng.NewGame(); err != nil {
		return err
	}
	if s.initEval, err = s.analyze(s.board); err != nil {
		return err
	}
	// 玩家执黑时引擎先行。
	if playerSide == xiangqi.Black {
		if err := s.engineReplyLocked(); err != nil {
			return err
		}
	}
	return nil
}

// lastEval 当前局面的最近一次评估。
func (s *Session) lastEval() Eval {
	if len(s.plies) == 0 {
		return s.initEval
	}
	return s.plies[len(s.plies)-1].EvalAfter
}

// cpLossFor 行棋方视角的厘兵损失（负值按 0 计，容忍搜索深度噪声）。
func cpLossFor(side byte, before, after Eval) int {
	if !before.Valid || !after.Valid {
		return 0
	}
	loss := before.CPRed - after.CPRed
	if side == xiangqi.Black {
		loss = -loss
	}
	if loss < 0 {
		return 0
	}
	return loss
}

// tagFor 按损失分档的着法评注标签。
func tagFor(moveUCI string, before Eval, loss int) string {
	if before.Valid && moveUCI == before.BestMove {
		return "最佳"
	}
	switch {
	case loss <= 20:
		return "优秀"
	case loss <= 50:
		return "好棋"
	case loss <= 120:
		return "一般"
	case loss <= 250:
		return "失误"
	case loss <= 600:
		return "错着"
	default:
		return "漏着"
	}
}

// recordPly 执行着法并完成分析、评注。调用方须持锁。
func (s *Session) recordPly(m xiangqi.Move, byPlayer bool) (*Ply, error) {
	before := s.lastEval()
	fenBefore := s.board.FEN()
	moveCN := s.board.MoveCN(m)
	side := s.board.Turn
	boardBefore := s.board.Clone()

	captured := s.board.Apply(m)
	fenAfter := s.board.FEN()
	s.repCount[fenAfter]++

	after, err := s.analyze(s.board)
	if err != nil {
		return nil, err
	}
	loss := cpLossFor(side, before, after)
	ply := Ply{
		N:          len(s.plies) + 1,
		Side:       sideName(side),
		MoveUCI:    m.UCI(),
		MoveCN:     moveCN,
		Check:      s.board.InCheck(s.board.Turn),
		FenBefore:  fenBefore,
		FenAfter:   fenAfter,
		EvalBefore: before,
		EvalAfter:  after,
		CPLoss:     loss,
		Tag:        tagFor(m.UCI(), before, loss),
		ByPlayer:   byPlayer,
	}
	if captured != 0 {
		ply.Captured = xiangqi.PieceName(captured)
	}
	ply.Explanation = explainPly(boardBefore, s.board, m, &ply)
	s.plies = append(s.plies, ply)

	// 终局判定：将死/困毙，或三次重复局面按和棋处理（简化规则）。
	if over, winner := s.board.GameOver(); over {
		s.over = true
		if winner == s.playerSide {
			s.result = "你赢了！" + sideName(winner) + "方胜（对方被将死/困毙）"
		} else {
			s.result = sideName(winner) + "方胜，你被将死/困毙了"
		}
	} else if s.repCount[fenAfter] >= 3 {
		s.over = true
		s.result = "三次重复局面，和棋（简化规则，未判长将/长捉）"
	}
	return &s.plies[len(s.plies)-1], nil
}

// pickEngineMove 按难度从 MultiPV 候选里挑一步（分差窗口内加权随机）。
func (s *Session) pickEngineMove() (xiangqi.Move, error) {
	res, err := s.playEng.Search(s.board.FEN(), s.diff.Limits)
	if err != nil {
		return xiangqi.Move{}, fmt.Errorf("play search: %w", err)
	}
	type cand struct {
		move   string
		weight int
	}
	best := res.Lines[0].ScoreCP
	var cands []cand
	for _, l := range res.Lines {
		if l.MateIn < 0 && res.Lines[0].MateIn >= 0 {
			continue // 不主动挑会被杀的着法（除非全都要被杀）
		}
		d := best - l.ScoreCP
		if d > s.diff.WindowCP {
			continue
		}
		cands = append(cands, cand{l.PV[0], s.diff.WindowCP - d + 20})
	}
	chosen := res.BestMove
	if len(cands) > 1 {
		total := 0
		for _, c := range cands {
			total += c.weight
		}
		r := s.rng.Intn(total)
		for _, c := range cands {
			if r < c.weight {
				chosen = c.move
				break
			}
			r -= c.weight
		}
	}
	m, err := xiangqi.ParseMove(chosen)
	if err != nil {
		return xiangqi.Move{}, err
	}
	if !s.board.IsLegal(m) {
		// 引擎着法理应合法，兜底回退到首选。
		m, err = xiangqi.ParseMove(res.BestMove)
		if err != nil || !s.board.IsLegal(m) {
			return xiangqi.Move{}, fmt.Errorf("engine move illegal: %s", chosen)
		}
	}
	return m, nil
}

func (s *Session) engineReplyLocked() error {
	m, err := s.pickEngineMove()
	if err != nil {
		return err
	}
	_, err = s.recordPly(m, false)
	return err
}

// PlayerMove 处理玩家着法：校验 → 落子评注 → 引擎应着评注。
func (s *Session) PlayerMove(moveUCI string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board == nil {
		return fmt.Errorf("对局未开始")
	}
	if s.over {
		return fmt.Errorf("对局已结束")
	}
	if s.board.Turn != s.playerSide {
		return fmt.Errorf("还没轮到你走棋")
	}
	m, err := xiangqi.ParseMove(moveUCI)
	if err != nil {
		return err
	}
	if !s.board.IsLegal(m) {
		return fmt.Errorf("不合法的着法：%s", moveUCI)
	}
	if _, err := s.recordPly(m, true); err != nil {
		return err
	}
	if s.over {
		return nil
	}
	return s.engineReplyLocked()
}

// Undo 悔棋：回退到上一次轮到玩家走棋的局面。可无限次调用。
func (s *Session) Undo() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board == nil || len(s.plies) == 0 {
		return fmt.Errorf("没有可悔的棋")
	}
	// 从后往前弹：至少弹掉一手玩家棋，并保证弹完后轮到玩家。
	popped := 0
	for len(s.plies) > 0 {
		last := s.plies[len(s.plies)-1]
		s.repCount[last.FenAfter]--
		s.plies = s.plies[:len(s.plies)-1]
		popped++
		if last.ByPlayer {
			break
		}
	}
	_ = popped
	fen := xiangqi.StartFEN
	if len(s.plies) > 0 {
		fen = s.plies[len(s.plies)-1].FenAfter
	}
	b, err := xiangqi.ParseFEN(fen)
	if err != nil {
		return err
	}
	s.board = b
	s.over = false
	s.result = ""
	return nil
}

// Hint 请求提示：分析引擎全力搜索当前局面，返回首选着法。
func (s *Session) Hint() (*Eval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board == nil || s.over {
		return nil, fmt.Errorf("当前没有可提示的局面")
	}
	ev, err := s.analyze(s.board)
	if err != nil {
		return nil, err
	}
	return &ev, nil
}

func sideName(side byte) string {
	if side == xiangqi.Red {
		return "红"
	}
	return "黑"
}

// State 导出给前端的完整状态。
type State struct {
	Started    bool     `json:"started"`
	Board      string   `json:"board"` // 90 字符，index = rank*9+file，'.' 为空
	Turn       string   `json:"turn"`
	PlayerSide string   `json:"playerSide"`
	Difficulty int      `json:"difficulty"`
	LegalMoves []string `json:"legalMoves"`
	Plies      []Ply    `json:"plies"`
	Eval       Eval     `json:"eval"` // 当前局面评估
	Over       bool     `json:"over"`
	Result     string   `json:"result,omitempty"`
	ThinkingMs int      `json:"thinkingMs"` // 分析每步耗时（参考）
}

// State 返回当前会话快照。
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := State{ThinkingMs: s.analysisMs}
	if s.board == nil {
		return st
	}
	st.Started = true
	buf := make([]byte, 90)
	for i, p := range s.board.Sq {
		if p == 0 {
			buf[i] = '.'
		} else {
			buf[i] = p
		}
	}
	st.Board = string(buf)
	st.Turn = sideName(s.board.Turn)
	st.PlayerSide = sideName(s.playerSide)
	st.Difficulty = s.diff.ID
	// 开局时 s.plies 为 nil，会被序列化成 null，前端直接读 .length 会崩；统一给空切片
	st.Plies = append([]Ply{}, s.plies...)
	st.Eval = s.lastEval()
	st.Over = s.over
	st.Result = s.result
	if !s.over && s.board.Turn == s.playerSide {
		for _, m := range s.board.LegalMoves() {
			st.LegalMoves = append(st.LegalMoves, m.UCI())
		}
	}
	return st
}

// PlyAt 取第 n 个半回合记录（1 起），供 LLM 解释接口用。
func (s *Session) PlyAt(n int) (*Ply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n < 1 || n > len(s.plies) {
		return nil, fmt.Errorf("无此着法记录：%d", n)
	}
	p := s.plies[n-1]
	return &p, nil
}
