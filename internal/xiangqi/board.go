// Package xiangqi 实现中国象棋的棋盘表示、走法生成与合法性判断。
//
// 坐标系与 UCI 约定一致：file a-i（0-8，红方左起）、rank 0-9（0 为红方底线）。
// 棋子用单字节表示，大写为红方（R N B A K C P），小写为黑方。
package xiangqi

import (
	"fmt"
	"strings"
)

// StartFEN 中国象棋初始局面。
const StartFEN = "rnbakabnr/9/1c5c1/p1p1p1p1p/9/9/P1P1P1P1P/1C5C1/9/RNBAKABNR w - - 0 1"

// Red / Black 行棋方标识，与 FEN 的 w/b 对应。
const (
	Red   byte = 'w'
	Black byte = 'b'
)

// Board 棋盘状态：90 格一维数组 + 行棋方。
type Board struct {
	Sq   [90]byte // 0 表示空
	Turn byte     // Red or Black
}

// Move 一步棋：起点与终点格子下标。
type Move struct {
	From, To int
}

func fileOf(sq int) int { return sq % 9 }
func rankOf(sq int) int { return sq / 9 }
func square(f, r int) int { return r*9 + f }

func isRed(p byte) bool   { return p >= 'A' && p <= 'Z' }
func isBlack(p byte) bool { return p >= 'a' && p <= 'z' }

func colorOf(p byte) byte {
	if isRed(p) {
		return Red
	}
	return Black
}

func upper(p byte) byte {
	if p >= 'a' && p <= 'z' {
		return p - 32
	}
	return p
}

// inPalace 判断格子是否在 side 方的九宫内。
func inPalace(sq int, side byte) bool {
	f, r := fileOf(sq), rankOf(sq)
	if f < 3 || f > 5 {
		return false
	}
	if side == Red {
		return r <= 2
	}
	return r >= 7
}

// ownHalf 判断格子是否在 side 方的本方半区（未过河）。
func ownHalf(sq int, side byte) bool {
	if side == Red {
		return rankOf(sq) <= 4
	}
	return rankOf(sq) >= 5
}

// ParseFEN 解析 FEN 字符串。
func ParseFEN(fen string) (*Board, error) {
	parts := strings.Fields(fen)
	if len(parts) < 2 {
		return nil, fmt.Errorf("invalid fen: %q", fen)
	}
	b := &Board{}
	rows := strings.Split(parts[0], "/")
	if len(rows) != 10 {
		return nil, fmt.Errorf("invalid fen board: %q", parts[0])
	}
	// FEN 第一行是黑方底线（rank 9），依次向下。
	for i, row := range rows {
		r := 9 - i
		f := 0
		for _, ch := range row {
			if ch >= '1' && ch <= '9' {
				f += int(ch - '0')
				continue
			}
			if f > 8 {
				return nil, fmt.Errorf("fen row overflow: %q", row)
			}
			b.Sq[square(f, r)] = byte(ch)
			f++
		}
		if f != 9 {
			return nil, fmt.Errorf("fen row width %d: %q", f, row)
		}
	}
	switch parts[1] {
	case "w":
		b.Turn = Red
	case "b":
		b.Turn = Black
	default:
		return nil, fmt.Errorf("invalid side to move: %q", parts[1])
	}
	return b, nil
}

// FEN 输出当前局面的 FEN（半回合计数固定为 0 0，引擎不依赖）。
func (b *Board) FEN() string {
	var sb strings.Builder
	for r := 9; r >= 0; r-- {
		empty := 0
		for f := 0; f <= 8; f++ {
			p := b.Sq[square(f, r)]
			if p == 0 {
				empty++
				continue
			}
			if empty > 0 {
				sb.WriteByte(byte('0' + empty))
				empty = 0
			}
			sb.WriteByte(p)
		}
		if empty > 0 {
			sb.WriteByte(byte('0' + empty))
		}
		if r > 0 {
			sb.WriteByte('/')
		}
	}
	sb.WriteByte(' ')
	sb.WriteByte(b.Turn)
	sb.WriteString(" - - 0 1")
	return sb.String()
}

// ParseMove 解析 UCI 坐标着法，如 "h2e2"。
func ParseMove(s string) (Move, error) {
	if len(s) != 4 {
		return Move{}, fmt.Errorf("invalid move: %q", s)
	}
	f1, r1 := int(s[0]-'a'), int(s[1]-'0')
	f2, r2 := int(s[2]-'a'), int(s[3]-'0')
	if f1 < 0 || f1 > 8 || f2 < 0 || f2 > 8 || r1 < 0 || r1 > 9 || r2 < 0 || r2 > 9 {
		return Move{}, fmt.Errorf("move out of range: %q", s)
	}
	return Move{From: square(f1, r1), To: square(f2, r2)}, nil
}

// UCI 输出着法的 UCI 坐标表示。
func (m Move) UCI() string {
	return fmt.Sprintf("%c%d%c%d",
		'a'+fileOf(m.From), rankOf(m.From),
		'a'+fileOf(m.To), rankOf(m.To))
}

// Clone 深拷贝棋盘（数组值拷贝）。
func (b *Board) Clone() *Board {
	nb := *b
	return &nb
}

// Apply 执行一步棋并切换行棋方，返回被吃子（0 表示无）。
// 不做合法性校验，调用方需先用 LegalMoves 过滤。
func (b *Board) Apply(m Move) byte {
	captured := b.Sq[m.To]
	b.Sq[m.To] = b.Sq[m.From]
	b.Sq[m.From] = 0
	if b.Turn == Red {
		b.Turn = Black
	} else {
		b.Turn = Red
	}
	return captured
}

// kingSquare 找 side 方将帅位置，找不到返回 -1。
func (b *Board) kingSquare(side byte) int {
	k := byte('K')
	if side == Black {
		k = 'k'
	}
	for sq, p := range b.Sq {
		if p == k {
			return sq
		}
	}
	return -1
}

var orthDirs = [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}

// 马的 8 个落点及对应的蹩腿偏移（相对起点）。
var horseJumps = [8][4]int{
	// {df, dr, legDf, legDr}
	{1, 2, 0, 1}, {-1, 2, 0, 1}, {1, -2, 0, -1}, {-1, -2, 0, -1},
	{2, 1, 1, 0}, {2, -1, 1, 0}, {-2, 1, -1, 0}, {-2, -1, -1, 0},
}

// attacked 判断 side 方的 sq 格是否被对方攻击（仅用于将帅安全检测，
// 已含双王照面；士象不可能攻击九宫内的将，故不检查）。
func (b *Board) attacked(sq int, side byte) bool {
	f0, r0 := fileOf(sq), rankOf(sq)
	enemy := Black
	if side == Black {
		enemy = Red
	}
	// 车 / 炮 / 对脸将：沿四个正方向扫描。
	for _, d := range orthDirs {
		screens := 0
		f, r := f0+d[0], r0+d[1]
		for f >= 0 && f <= 8 && r >= 0 && r <= 9 {
			p := b.Sq[square(f, r)]
			if p != 0 {
				if colorOf(p) == enemy {
					u := upper(p)
					if screens == 0 && (u == 'R' || u == 'K') {
						return true // 车，或双王照面
					}
					if screens == 1 && u == 'C' {
						return true // 隔一子的炮
					}
				}
				screens++
				if screens > 1 {
					break
				}
			}
			f += d[0]
			r += d[1]
		}
	}
	// 马：枚举可能的马位，蹩腿相对马的位置判断。
	for _, j := range horseJumps {
		hf, hr := f0-j[0], r0-j[1]
		if hf < 0 || hf > 8 || hr < 0 || hr > 9 {
			continue
		}
		h := square(hf, hr)
		p := b.Sq[h]
		if p == 0 || colorOf(p) != enemy || upper(p) != 'N' {
			continue
		}
		leg := square(hf+j[2], hr+j[3])
		if b.Sq[leg] == 0 {
			return true
		}
	}
	// 兵卒：对方小兵从正前方或（过河后）侧翼攻击。
	forward := 1 // 红兵向 rank 增大方向走
	pawn := byte('P')
	if enemy == Black {
		forward = -1
		pawn = 'p'
	}
	// 正前方来的兵：位于 sq 后方一格（从兵的视角是前进一步到 sq）。
	if r := r0 - forward; r >= 0 && r <= 9 {
		if b.Sq[square(f0, r)] == pawn {
			return true
		}
	}
	// 侧翼兵（必须已过河才能横走）。
	for _, df := range []int{-1, 1} {
		f := f0 + df
		if f < 0 || f > 8 {
			continue
		}
		s := square(f, r0)
		if b.Sq[s] == pawn && !ownHalf(s, enemy) {
			return true
		}
	}
	return false
}

// InCheck 判断 side 方是否被将军（或双王照面视作非法态）。
func (b *Board) InCheck(side byte) bool {
	k := b.kingSquare(side)
	if k < 0 {
		return true // 将帅被吃，视为被将死态
	}
	return b.attacked(k, side)
}

// pseudoMoves 生成 side 方的伪合法走法（不含送将过滤）。
func (b *Board) pseudoMoves(side byte) []Move {
	moves := make([]Move, 0, 64)
	add := func(from, to int) {
		t := b.Sq[to]
		if t != 0 && colorOf(t) == side {
			return
		}
		moves = append(moves, Move{From: from, To: to})
	}
	for from, p := range b.Sq {
		if p == 0 || colorOf(p) != side {
			continue
		}
		f0, r0 := fileOf(from), rankOf(from)
		switch upper(p) {
		case 'R': // 车
			for _, d := range orthDirs {
				f, r := f0+d[0], r0+d[1]
				for f >= 0 && f <= 8 && r >= 0 && r <= 9 {
					to := square(f, r)
					add(from, to)
					if b.Sq[to] != 0 {
						break
					}
					f += d[0]
					r += d[1]
				}
			}
		case 'C': // 炮：平移走空格，隔一子吃
			for _, d := range orthDirs {
				f, r := f0+d[0], r0+d[1]
				jumped := false
				for f >= 0 && f <= 8 && r >= 0 && r <= 9 {
					to := square(f, r)
					t := b.Sq[to]
					if !jumped {
						if t == 0 {
							add(from, to)
						} else {
							jumped = true
						}
					} else if t != 0 {
						add(from, to) // add 内部已排除己方子
						break
					}
					f += d[0]
					r += d[1]
				}
			}
		case 'N': // 马
			for _, j := range horseJumps {
				f, r := f0+j[0], r0+j[1]
				if f < 0 || f > 8 || r < 0 || r > 9 {
					continue
				}
				if b.Sq[square(f0+j[2], r0+j[3])] != 0 {
					continue // 蹩马腿
				}
				add(from, square(f, r))
			}
		case 'B': // 相/象：田字，不过河，塞象眼
			for _, d := range [4][2]int{{2, 2}, {2, -2}, {-2, 2}, {-2, -2}} {
				f, r := f0+d[0], r0+d[1]
				if f < 0 || f > 8 || r < 0 || r > 9 {
					continue
				}
				to := square(f, r)
				if !ownHalf(to, side) {
					continue
				}
				if b.Sq[square(f0+d[0]/2, r0+d[1]/2)] != 0 {
					continue // 塞象眼
				}
				add(from, to)
			}
		case 'A': // 仕/士：九宫斜走
			for _, d := range [4][2]int{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
				f, r := f0+d[0], r0+d[1]
				if f < 0 || f > 8 || r < 0 || r > 9 {
					continue
				}
				to := square(f, r)
				if !inPalace(to, side) {
					continue
				}
				add(from, to)
			}
		case 'K': // 将/帅：九宫直走（照面规则在合法性过滤时处理）
			for _, d := range orthDirs {
				f, r := f0+d[0], r0+d[1]
				if f < 0 || f > 8 || r < 0 || r > 9 {
					continue
				}
				to := square(f, r)
				if !inPalace(to, side) {
					continue
				}
				add(from, to)
			}
		case 'P': // 兵/卒
			forward := 1
			if side == Black {
				forward = -1
			}
			if r := r0 + forward; r >= 0 && r <= 9 {
				add(from, square(f0, r))
			}
			if !ownHalf(from, side) { // 过河后可横走
				for _, df := range []int{-1, 1} {
					f := f0 + df
					if f >= 0 && f <= 8 {
						add(from, square(f, r0))
					}
				}
			}
		}
	}
	return moves
}

// LegalMoves 生成行棋方的全部合法走法（过滤送将与双王照面）。
func (b *Board) LegalMoves() []Move {
	side := b.Turn
	pseudo := b.pseudoMoves(side)
	legal := make([]Move, 0, len(pseudo))
	for _, m := range pseudo {
		nb := b.Clone()
		nb.Apply(m)
		if !nb.InCheck(side) {
			legal = append(legal, m)
		}
	}
	return legal
}

// IsLegal 判断某步棋是否合法。
func (b *Board) IsLegal(m Move) bool {
	for _, lm := range b.LegalMoves() {
		if lm == m {
			return true
		}
	}
	return false
}

// GameOver 判断局面是否结束。无合法着法即负（将死或困毙均为负）。
// 返回 (结束, 胜方)；未结束时胜方为 0。
func (b *Board) GameOver() (bool, byte) {
	if len(b.LegalMoves()) > 0 {
		return false, 0
	}
	if b.Turn == Red {
		return true, Black
	}
	return true, Red
}

// PieceAt 返回格子上的棋子字节（0 为空）。
func (b *Board) PieceAt(sq int) byte { return b.Sq[sq] }

// Perft 走法生成测试用的节点计数。
func (b *Board) Perft(depth int) int64 {
	if depth == 0 {
		return 1
	}
	var n int64
	for _, m := range b.LegalMoves() {
		nb := b.Clone()
		nb.Apply(m)
		n += nb.Perft(depth - 1)
	}
	return n
}
