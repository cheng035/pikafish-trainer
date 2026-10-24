package xiangqi

// PieceValue 简化子力价值（厘兵），用于解释层的粗略交换判断。
func PieceValue(p byte, sq int) int {
	switch upper(p) {
	case 'R':
		return 900
	case 'N', 'C':
		return 450
	case 'B', 'A':
		return 200
	case 'P':
		if !ownHalf(sq, colorOf(p)) {
			return 200 // 过河兵
		}
		return 100
	case 'K':
		return 10000
	}
	return 0
}

// AttackersTo 返回 side 方所有能走到 sq 的棋子（伪合法，不滤送将），
// 用于解释层判断"送子/有根/无根"。若 sq 上是 side 方自己的子，
// 会临时替换为对方子以便生成吃子着法（即统计"保护者"）。
func (b *Board) AttackersTo(sq int, side byte) []byte {
	nb := b.Clone()
	occ := nb.Sq[sq]
	if occ == 0 || colorOf(occ) == side {
		// 放一个对方假子，让吃子着法能生成（炮需要目标子才算吃）。
		if side == Red {
			nb.Sq[sq] = 'p'
		} else {
			nb.Sq[sq] = 'P'
		}
	}
	var out []byte
	for _, m := range nb.pseudoMoves(side) {
		if m.To == sq {
			out = append(out, nb.Sq[m.From])
		}
	}
	return out
}

// CheapestAttacker 返回 side 方攻击 sq 的最低价值子力，没有则返回 0。
func (b *Board) CheapestAttacker(sq int, side byte) (byte, int) {
	var best byte
	bestV := 0
	for _, p := range b.AttackersTo(sq, side) {
		v := PieceValue(p, sq)
		if best == 0 || v < bestV {
			best, bestV = p, v
		}
	}
	return best, bestV
}
