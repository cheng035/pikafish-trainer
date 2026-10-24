package xiangqi

import "testing"

// TestPerftStartpos 用社区公认的初始局面 perft 值校验走法生成完整性。
func TestPerftStartpos(t *testing.T) {
	b, err := ParseFEN(StartFEN)
	if err != nil {
		t.Fatalf("parse start fen: %v", err)
	}
	want := []int64{1, 44, 1920, 79666, 3290240}
	for d := 1; d <= 4; d++ {
		if got := b.Perft(d); got != want[d] {
			t.Fatalf("perft(%d) = %d, want %d", d, got, want[d])
		}
	}
}

func TestFENRoundTrip(t *testing.T) {
	b, err := ParseFEN(StartFEN)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := b.FEN(); got != StartFEN {
		t.Fatalf("fen round trip:\n got %s\nwant %s", got, StartFEN)
	}
}

func TestMoveCN(t *testing.T) {
	b, _ := ParseFEN(StartFEN)
	cases := []struct{ uci, cn string }{
		{"h2e2", "炮二平五"}, // 红炮从 h 线平到 e 线
		{"b2e2", "炮八平五"},
		{"b0c2", "马八进七"},
		{"a0a1", "车九进一"},
		{"e3e4", "兵五进一"},
	}
	for _, c := range cases {
		m, err := ParseMove(c.uci)
		if err != nil {
			t.Fatalf("parse %s: %v", c.uci, err)
		}
		if got := b.MoveCN(m); got != c.cn {
			t.Errorf("MoveCN(%s) = %s, want %s", c.uci, got, c.cn)
		}
	}
	// 黑方着法用阿拉伯数字
	b2 := b.Clone()
	m, _ := ParseMove("h2e2")
	b2.Apply(m)
	// 中炮对屏风马：黑应 马8进7（h9g7），黑方用阿拉伯数字、从黑方右侧数起
	bm, _ := ParseMove("h9g7")
	if got := b2.MoveCN(bm); got != "马8进7" {
		t.Errorf("black MoveCN = %s, want 马8进7", got)
	}
}

func TestCheckmate(t *testing.T) {
	// 构造将死：黑将 e9 被红车 e8 将军；吃车则与 e0 红帅照面（非法）；
	// d9 被 d0 车控制、f9 被 f0 车控制 → 黑无合法着法。
	fen := "4k4/4R4/9/9/9/9/9/9/9/3RKR3 b - - 0 1"
	b, err := ParseFEN(fen)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !b.InCheck(Black) {
		t.Fatal("black should be in check")
	}
	over, winner := b.GameOver()
	if !over || winner != Red {
		t.Fatalf("expect red wins by mate, got over=%v winner=%c", over, winner)
	}
}
