# 🐟 皮卡鱼训练器（Pikafish Trainer）

基于 [Pikafish](https://github.com/official-pikafish/Pikafish)（皮卡鱼）引擎的中国象棋**本地训练工具**。
纯本地算力运行，不依赖任何在线服务。

![screenshot](docs/screenshot.png)

## 功能

- **人机对战**：浏览器棋盘点击走子，引擎自动应着
- **实时评分**：每步棋后显示红/黑胜率、局面评分（厘兵值）与优势条
- **着法评注**：每一步自动标注 `最佳 / 优秀 / 好棋 / 一般 / 失误 / 错着 / 漏着`，并给出中文解释（损失多少、引擎推荐什么、是否送子/漏吃/错失杀棋）
- **无限悔棋**：随时回退，不限次数
- **无限提示**：随时请求引擎首选着法，棋盘上画箭头
- **六档难度**：从「新手」到「大师（满血皮卡鱼）」，通过限制搜索深度/时间 + MultiPV 随机选着实现
- **AI 详解（可选）**：接本地 [Ollama](https://ollama.com) 大模型，用自然语言详解某步棋；不开启则使用内置规则版解释，完全免费

## 快速开始

需要 Go 1.22+、curl 和 7z 解压工具（macOS `brew install sevenzip`）。

```bash
# 1. 下载皮卡鱼引擎 + NNUE 权重（约 50MB，来自官方 Release）
./scripts/get-engine.sh

# 2. 构建并运行
go build -o pikafish-trainer .
./pikafish-trainer
```

启动后自动打开浏览器 `http://127.0.0.1:8630`，选难度、点「新对局」即可。

## 启动参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `-port` | 8630 | 监听端口 |
| `-engine` | 自动查找 | 引擎二进制路径 |
| `-analysis-ms` | 700 | 每步分析耗时（毫秒），调大评分更准但等待更久 |
| `-threads` | 2 | 分析引擎线程数 |
| `-ollama` | 关 | 开启 Ollama 大模型解释增强 |
| `-ollama-url` | `http://localhost:11434` | Ollama 服务地址 |
| `-ollama-model` | `qwen2.5:7b` | Ollama 模型名 |
| `-no-browser` | 关 | 启动后不自动打开浏览器 |

### 开启 AI 详解（可选，免费）

```bash
# 安装 Ollama 并拉一个中文友好的模型
ollama pull qwen2.5:7b

# 带 -ollama 启动
./pikafish-trainer -ollama
```

着法记录里点任意一步 → 「🤖 让大模型详解这一步」。Ollama 不可用时自动回退规则版解释，不影响使用。

## 评分怎么看

- **局面评分**：红方视角厘兵值，`+1.00 ≈ 红方多一个兵的价值`；正数红优、负数黑优
- **每步损失**：走子前后局面价值之差。和引擎首选一致为「最佳」，损失超过约 2.5 个兵为「错着」以上
- **优势条**：按期望得分（胜率 + 和率/2）填充，红下黑上

## 实现说明

- Go 标准库实现，零第三方依赖；走法生成经 perft 验证（startpos 深度 4 = 3,290,240 节点）
- 两个引擎进程分工：陪练引擎按难度弱化（深度/时间限制 + MultiPV 分差窗口随机选着），分析引擎全力评分
- 简化规则：三次重复局面判和，未实现长将/长捉细则
- 引擎与权重不入库，由 `scripts/get-engine.sh` 从官方 Release 下载

## 许可证

GPL-3.0（与 Pikafish 引擎一致）。Pikafish 引擎与 NNUE 权重版权归其原作者所有。
