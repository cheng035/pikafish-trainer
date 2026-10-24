package game

import "github.com/cheng035/pikafish-trainer/internal/uci"

// Difficulty 一档对弈难度。引擎本体没有 Skill Level 选项，
// 通过限制搜索深度/时间 + 在 MultiPV 候选中按分差窗口随机选着来调节棋力。
type Difficulty struct {
	ID       int        `json:"id"`
	Name     string     `json:"name"`
	Desc     string     `json:"desc"`
	Limits   uci.Limits `json:"-"`
	MultiPV  int        `json:"-"` // 候选着法数量
	WindowCP int        `json:"-"` // 允许比最佳着差多少厘兵
}

// Difficulties 预设难度，从弱到强。
var Difficulties = []Difficulty{
	{ID: 1, Name: "新手", Desc: "浅搜索，随机性大，适合刚学会走子",
		Limits: uci.Limits{Depth: 1}, MultiPV: 12, WindowCP: 800},
	{ID: 2, Name: "入门", Desc: "会抓明显的子，偶尔犯错",
		Limits: uci.Limits{Depth: 3}, MultiPV: 8, WindowCP: 300},
	{ID: 3, Name: "业余", Desc: "基本功扎实，有战术组合",
		Limits: uci.Limits{Depth: 6}, MultiPV: 6, WindowCP: 150},
	{ID: 4, Name: "进阶", Desc: "少有明显失误，接近棋协中段水平",
		Limits: uci.Limits{MovetimeMs: 400}, MultiPV: 4, WindowCP: 80},
	{ID: 5, Name: "高手", Desc: "每步约 1.2 秒思考，偶选次优着",
		Limits: uci.Limits{MovetimeMs: 1200}, MultiPV: 2, WindowCP: 30},
	{ID: 6, Name: "大师（满血）", Desc: "皮卡鱼全力搜索，每步 3 秒，仅供虐",
		Limits: uci.Limits{MovetimeMs: 3000}, MultiPV: 1, WindowCP: 0},
}

// DifficultyByID 按 ID 查找难度，找不到返回中间档。
func DifficultyByID(id int) Difficulty {
	for _, d := range Difficulties {
		if d.ID == id {
			return d
		}
	}
	return Difficulties[2]
}
