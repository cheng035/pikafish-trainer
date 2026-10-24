package game

import (
	"fmt"
	"strings"

	"github.com/cheng035/pikafish-trainer/internal/xiangqi"
)

// evalText 把红方视角评估转成人话。
func evalText(e Eval) string {
	if !e.Valid {
		return "终局"
	}
	if e.MateRed > 0 {
		return fmt.Sprintf("红方 %d 步必杀", e.MateRed)
	}
	if e.MateRed < 0 {
		return fmt.Sprintf("黑方 %d 步必杀", -e.MateRed)
	}
	cp := e.CPRed
	abs := cp
	if abs < 0 {
		abs = -abs
	}
	side := "红"
	if cp < 0 {
		side = "黑"
	}
	switch {
	case abs < 30:
		return "均势"
	case abs < 100:
		return fmt.Sprintf("%s方略优（%+.1f）", side, float64(cp)/100)
	case abs < 300:
		return fmt.Sprintf("%s方占优（%+.1f）", side, float64(cp)/100)
	case abs < 800:
		return fmt.Sprintf("%s方大优（%+.1f）", side, float64(cp)/100)
	default:
		return fmt.Sprintf("%s方胜势（%+.1f）", side, float64(cp)/100)
	}
}

// explainPly 基于引擎分析与简单战术模式生成中文解释（纯规则，零成本）。
// before/after 分别是走子前后的棋盘。
func explainPly(before, after *xiangqi.Board, m xiangqi.Move, ply *Ply) string {
	var parts []string
	side := xiangqi.Red
	if ply.Side == "黑" {
		side = xiangqi.Black
	}
	enemy := xiangqi.Black
	if side == xiangqi.Black {
		enemy = xiangqi.Red
	}
	moved := after.PieceAt(m.To)
	movedName := xiangqi.PieceName(moved)

	// 1. 整体结论
	switch ply.Tag {
	case "最佳":
		parts = append(parts, "与引擎首选一致，当前局面下的最强应着。")
	case "优秀", "好棋":
		parts = append(parts, "好棋，基本保持了局面价值。")
	case "一般":
		parts = append(parts, fmt.Sprintf("可行但不精确，损失约 %.1f 个兵的价值。", float64(ply.CPLoss)/100))
	case "失误":
		parts = append(parts, fmt.Sprintf("失误，亏损约 %.1f 个兵的价值。", float64(ply.CPLoss)/100))
	case "错着":
		parts = append(parts, fmt.Sprintf("严重亏损约 %.1f 个兵的价值。", float64(ply.CPLoss)/100))
	case "漏着":
		parts = append(parts, fmt.Sprintf("致命失误，局面价值暴跌约 %.1f 个兵。", float64(ply.CPLoss)/100))
	}

	// 2. 吃子/将军的事实
	if ply.Captured != "" {
		parts = append(parts, fmt.Sprintf("吃掉对方的%s。", ply.Captured))
	}
	if ply.Check {
		parts = append(parts, "将军！")
	}

	// 3. 杀棋相关
	be, ae := ply.EvalBefore, ply.EvalAfter
	myMateBefore := be.Valid && ((side == xiangqi.Red && be.MateRed > 0) || (side == xiangqi.Black && be.MateRed < 0))
	myMateAfter := ae.Valid && ((side == xiangqi.Red && ae.MateRed > 0) || (side == xiangqi.Black && ae.MateRed < 0))
	oppMateAfter := ae.Valid && ((side == xiangqi.Red && ae.MateRed < 0) || (side == xiangqi.Black && ae.MateRed > 0))
	if myMateBefore && !myMateAfter {
		parts = append(parts, fmt.Sprintf("错失杀棋！走 %s 本有必杀。", be.BestCN))
	} else if oppMateAfter {
		n := ae.MateRed
		if n < 0 {
			n = -n
		}
		parts = append(parts, fmt.Sprintf("此着后对方有 %d 步必杀，局面已不可收拾。", n))
	}

	// 4. 送子检测：落点被更便宜的子攻击，或无根被吃。
	if ply.Tag != "最佳" && ply.Tag != "优秀" {
		attacker, av := after.CheapestAttacker(m.To, enemy)
		if attacker != 0 {
			defenders := after.AttackersTo(m.To, side)
			mv := xiangqi.PieceValue(moved, m.To)
			if len(defenders) == 0 && ply.CPLoss > 120 {
				parts = append(parts, fmt.Sprintf("%s走到了无保护的位置，可能被对方%s白吃。",
					movedName, xiangqi.PieceName(attacker)))
			} else if av < mv && ply.CPLoss > 120 {
				parts = append(parts, fmt.Sprintf("%s暴露在对方%s的攻击下，交换会亏子。",
					movedName, xiangqi.PieceName(attacker)))
			}
		}
	}

	// 5. 对比引擎首选
	if be.Valid && ply.MoveUCI != be.BestMove && be.BestCN != "" && ply.CPLoss > 50 {
		hint := fmt.Sprintf("引擎推荐 %s", be.BestCN)
		if bm, err := xiangqi.ParseMove(be.BestMove); err == nil {
			if tgt := before.PieceAt(bm.To); tgt != 0 {
				hint += fmt.Sprintf("（可吃对方%s）", xiangqi.PieceName(tgt))
			}
		}
		parts = append(parts, hint+"。")
	}

	// 6. 评估变化
	if be.Valid && ae.Valid {
		parts = append(parts, fmt.Sprintf("局面：%s → %s。", evalText(be), evalText(ae)))
	}
	return strings.Join(parts, "")
}
