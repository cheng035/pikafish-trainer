package xiangqi

import "fmt"

var redPieceNames = map[byte]string{
	'R': "车", 'N': "马", 'B': "相", 'A': "仕", 'K': "帅", 'C': "炮", 'P': "兵",
}

var blackPieceNames = map[byte]string{
	'r': "车", 'n': "马", 'b': "象", 'a': "士", 'k': "将", 'c': "炮", 'p': "卒",
}

var cnDigits = []string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九"}

// PieceName 返回棋子的中文名。
func PieceName(p byte) string {
	if isRed(p) {
		return redPieceNames[p]
	}
	return blackPieceNames[p]
}

// colNumber 某方视角下 file 对应的纵线序号（1-9，各自从本方右侧数起）。
func colNumber(f int, side byte) int {
	if side == Red {
		return 9 - f
	}
	return f + 1
}

func colText(n int, side byte) string {
	if side == Red {
		return cnDigits[n]
	}
	return fmt.Sprintf("%d", n)
}

// MoveCN 把一步棋转成中文纵线记法（如 炮二平五 / 马8进7）。
// 必须在走子前的局面 b 上调用。无法规范表达的罕见情形退化为坐标记法。
func (b *Board) MoveCN(m Move) string {
	p := b.Sq[m.From]
	if p == 0 {
		return m.UCI()
	}
	side := colorOf(p)
	name := PieceName(p)
	f1, r1 := fileOf(m.From), rankOf(m.From)
	f2, r2 := fileOf(m.To), rankOf(m.To)

	// 同线多子时的前/中/后前缀（将帅仕相不会出现歧义，不处理）。
	prefix := ""
	u := upper(p)
	if u == 'R' || u == 'N' || u == 'C' || u == 'P' {
		var sameFile []int // 同纵线上同种己方子的 rank 列表
		for sq, q := range b.Sq {
			if q == p && fileOf(sq) == f1 {
				sameFile = append(sameFile, rankOf(sq))
			}
		}
		if len(sameFile) >= 2 {
			// 按距离对方底线由近到远排序出"前"到"后"。
			pos := 0
			for _, r := range sameFile {
				closer := r > r1
				if side == Black {
					closer = r < r1
				}
				if closer {
					pos++
				}
			}
			switch {
			case len(sameFile) == 2 && pos == 0:
				prefix = "前"
			case len(sameFile) == 2:
				prefix = "后"
			case len(sameFile) == 3 && pos == 0:
				prefix = "前"
			case len(sameFile) == 3 && pos == 1:
				prefix = "中"
			case len(sameFile) == 3:
				prefix = "后"
			default:
				return m.UCI() // 四子及以上同线，退化为坐标
			}
		}
	}

	fromCol := colText(colNumber(f1, side), side)
	toCol := colText(colNumber(f2, side), side)
	head := name + fromCol
	if prefix != "" {
		head = prefix + name
	}

	// 方向：进=朝对方底线，退=朝本方底线，平=横走。
	dr := r2 - r1
	if side == Black {
		dr = -dr
	}
	switch {
	case dr == 0:
		return head + "平" + toCol
	case f1 == f2: // 直线进退：报步数
		steps := dr
		dir := "进"
		if steps < 0 {
			dir = "退"
			steps = -steps
		}
		return head + dir + colText(steps, side)
	default: // 斜线进退（马相仕）：报目标纵线
		dir := "进"
		if dr < 0 {
			dir = "退"
		}
		return head + dir + toCol
	}
}
