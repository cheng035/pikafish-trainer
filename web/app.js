// 皮卡鱼训练器前端：SVG 棋盘渲染 + 交互 + 状态同步。
(() => {
  const PAD = 40, CELL = 60, R = 26;
  const NAMES = {
    R: "车", N: "马", B: "相", A: "仕", K: "帅", C: "炮", P: "兵",
    r: "车", n: "马", b: "象", a: "士", k: "将", c: "炮", p: "卒",
  };

  const $ = (id) => document.getElementById(id);
  const svg = $("board");

  let state = null;       // 服务端 State
  let selected = null;    // 选中的格子下标
  let flipped = false;    // 玩家执黑时翻转棋盘
  let hint = null;        // {move}
  let selectedPly = 0;    // 着法记录里选中的半回合号
  let llmOn = false;

  // 格子下标 -> 屏幕坐标（棋子落在交叉点上；玩家执黑时翻转棋盘）
  const xyOf = (sq) => {
    const f = sq % 9, r = Math.floor(sq / 9);
    const col = flipped ? 8 - f : f;
    const row = flipped ? r : 9 - r;
    return [PAD + col * CELL, PAD + row * CELL];
  };

  const el = (tag, attrs = {}) => {
    const e = document.createElementNS("http://www.w3.org/2000/svg", tag);
    for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
    return e;
  };

  // ---------- 棋盘静态底图 ----------
  function drawGrid() {
    const g = el("g");
    const line = (x1, y1, x2, y2, w = 1.5) =>
      g.appendChild(el("line", { x1, y1, x2, y2, stroke: "#6b4a2a", "stroke-width": w }));
    // 横线 10 条
    for (let r = 0; r < 10; r++) {
      const y = PAD + r * CELL;
      line(PAD, y, PAD + 8 * CELL, y, r === 0 || r === 9 ? 2.5 : 1.5);
    }
    // 竖线：两边全长，中间断于楚河
    for (let f = 0; f < 9; f++) {
      const x = PAD + f * CELL;
      if (f === 0 || f === 8) {
        line(x, PAD, x, PAD + 9 * CELL, 2.5);
      } else {
        line(x, PAD, x, PAD + 4 * CELL);
        line(x, PAD + 5 * CELL, x, PAD + 9 * CELL);
      }
    }
    // 九宫斜线（上黑下红，屏幕坐标固定）
    line(PAD + 3 * CELL, PAD, PAD + 5 * CELL, PAD + 2 * CELL);
    line(PAD + 5 * CELL, PAD, PAD + 3 * CELL, PAD + 2 * CELL);
    line(PAD + 3 * CELL, PAD + 7 * CELL, PAD + 5 * CELL, PAD + 9 * CELL);
    line(PAD + 5 * CELL, PAD + 7 * CELL, PAD + 3 * CELL, PAD + 9 * CELL);
    // 楚河汉界
    const t1 = el("text", { x: PAD + 2 * CELL, y: PAD + 4.5 * CELL + 10,
      "font-size": 28, fill: "#6b4a2a", "font-family": "Kaiti SC, KaiTi, serif" });
    t1.textContent = "楚 河";
    const t2 = el("text", { x: PAD + 5.2 * CELL, y: PAD + 4.5 * CELL + 10,
      "font-size": 28, fill: "#6b4a2a", "font-family": "Kaiti SC, KaiTi, serif" });
    t2.textContent = "汉 界";
    g.appendChild(t1); g.appendChild(t2);
    // 炮位/兵位的十字标记
    const marks = [];
    for (const f of [1, 7]) marks.push([f, 2], [f, 7]);
    for (const f of [0, 2, 4, 6, 8]) marks.push([f, 3], [f, 6]);
    for (const [f, r] of marks) {
      const x = PAD + f * CELL, y = PAD + r * CELL, d = 6, o = 3;
      for (const [sx, sy] of [[-1, -1], [1, -1], [-1, 1], [1, 1]]) {
        if ((f === 0 && sx < 0) || (f === 8 && sx > 0)) continue;
        line(x + sx * o, y + sy * o, x + sx * (o + d), y + sy * o, 1);
        line(x + sx * o, y + sy * o, x + sx * o, y + sy * (o + d), 1);
      }
    }
    // 箭头 marker（提示用）
    const defs = el("defs");
    const marker = el("marker", { id: "arrowhead", markerWidth: 6, markerHeight: 6,
      refX: 4, refY: 3, orient: "auto" });
    const path = el("path", { d: "M0,0 L6,3 L0,6 Z", fill: "#2ecc71" });
    marker.appendChild(path); defs.appendChild(marker);
    g.appendChild(defs);
    return g;
  }

  // ---------- 渲染 ----------
  function render() {
    svg.innerHTML = "";
    svg.appendChild(drawGrid());
    if (!state || !state.started) return;

    const g = el("g");
    // 上一步高亮
    const last = state.plies[state.plies.length - 1];
    if (last) {
      for (const sq of [sqOf(last.moveUci.slice(0, 2)), sqOf(last.moveUci.slice(2, 4))]) {
        const [x, y] = xyOf(sq);
        g.appendChild(el("rect", { x: x - R - 3, y: y - R - 3, width: 2 * (R + 3), height: 2 * (R + 3),
          rx: 8, class: "last-move" }));
      }
    }
    // 棋子
    for (let sq = 0; sq < 90; sq++) {
      const p = state.board[sq];
      if (p === ".") continue;
      const [x, y] = xyOf(sq);
      const isRed = p === p.toUpperCase();
      const grp = el("g", { class: `piece ${isRed ? "red" : "black"}${sq === selected ? " selected" : ""}` });
      grp.appendChild(el("circle", { cx: x, cy: y, r: R }));
      const t = el("text", { x, y: y + 1 });
      t.textContent = NAMES[p];
      grp.appendChild(t);
      grp.addEventListener("click", () => onSquareClick(sq));
      g.appendChild(grp);
    }
    // 选中子的合法落点
    if (selected !== null && state.legalMoves) {
      const from = uciOf(selected);
      for (const mv of state.legalMoves) {
        if (!mv.startsWith(from)) continue;
        const to = sqOf(mv.slice(2, 4));
        const [x, y] = xyOf(to);
        const isCapture = state.board[to] !== ".";
        const dot = isCapture
          ? el("circle", { cx: x, cy: y, r: R + 2, class: "move-ring" })
          : el("circle", { cx: x, cy: y, r: 9, class: "move-dot" });
        dot.addEventListener("click", () => doMove(mv));
        g.appendChild(dot);
      }
    }
    // 提示箭头
    if (hint) {
      const [x1, y1] = xyOf(sqOf(hint.slice(0, 2)));
      const [x2, y2] = xyOf(sqOf(hint.slice(2, 4)));
      g.appendChild(el("line", { x1, y1, x2, y2, class: "hint-arrow" }));
    }
    svg.appendChild(g);

    renderPanel();
  }

  function sqOf(s) { return (s.charCodeAt(1) - 48) * 9 + (s.charCodeAt(0) - 97); }
  function uciOf(sq) { return String.fromCharCode(97 + sq % 9) + Math.floor(sq / 9); }

  function renderPanel() {
    const ev = state.eval || {};
    if (ev.valid) {
      $("win-red").textContent = (ev.winRed / 10).toFixed(1) + "%";
      $("win-draw").textContent = (ev.draw / 10).toFixed(1) + "%";
      $("win-black").textContent = (ev.winBlack / 10).toFixed(1) + "%";
      const cp = ev.cpRed;
      $("score-cp").textContent = (cp >= 0 ? "+" : "") + (cp / 100).toFixed(2);
      $("score-text").textContent = ev.mateRed
        ? (ev.mateRed > 0 ? `红方 ${ev.mateRed} 步必杀` : `黑方 ${-ev.mateRed} 步必杀`)
        : (Math.abs(cp) < 30 ? "均势" : (cp > 0 ? "红方占优" : "黑方占优"));
      // 优势条（上黑下红）：按期望得分 = 胜率 + 和率/2 映射，比纯胜率直观
      const redPct = (ev.winRed + ev.draw / 2) / 10;
      $("eval-black").style.height = (100 - redPct) + "%";
      $("eval-draw").style.height = "0";
      $("eval-red").style.height = redPct + "%";
    }
    // 着法记录
    const list = $("movelist");
    list.innerHTML = "";
    for (const ply of state.plies) {
      const row = document.createElement("div");
      row.className = "row" + (ply.byPlayer ? "" : " by-engine") + (ply.n === selectedPly ? " selected" : "");
      const loss = ply.byPlayer ? `−${(ply.cpLoss / 100).toFixed(2)}` : "";
      const evalAfter = ply.evalAfter.valid ? ((ply.evalAfter.cpRed >= 0 ? "+" : "") + (ply.evalAfter.cpRed / 100).toFixed(1)) : "终局";
      row.innerHTML = `<span>${ply.n}.</span><span>${ply.side}</span><span>${ply.moveCn}${ply.check ? " ✚" : ""}${ply.captured ? " ×" + ply.captured : ""}</span>` +
        `<span class="badge ${ply.tag}">${ply.tag}</span><span>${evalAfter}</span>`;
      row.title = loss ? `本步损失 ${loss}` : "";
      row.addEventListener("click", () => selectPly(ply.n));
      list.appendChild(row);
    }
    list.scrollTop = list.scrollHeight;
    if (state.plies.length && selectedPly === 0) selectPly(state.plies.length);

    // 终局
    const go = $("gameover");
    if (state.over) {
      go.textContent = state.result;
      go.classList.remove("hidden");
    } else {
      go.classList.add("hidden");
    }
  }

  function selectPly(n) {
    selectedPly = n;
    const ply = state.plies[n - 1];
    if (!ply) return;
    $("explain-box").innerHTML = `<b>第 ${ply.n} 手 ${ply.side}方 ${ply.moveCn}</b>` +
      `<span class="badge ${ply.tag}" style="margin-left:8px">${ply.tag}</span><br>${ply.explanation}`;
    document.querySelectorAll(".movelist .row").forEach((r, i) =>
      r.classList.toggle("selected", i === n - 1));
    const llmBox = $("llm-box");
    if (llmOn) {
      llmBox.classList.remove("hidden");
      llmBox.innerHTML = `<button class="llm-btn" id="btn-llm">🤖 让大模型详解这一步</button>`;
      $("btn-llm").addEventListener("click", () => llmExplain(n));
    } else {
      llmBox.classList.add("hidden");
    }
  }

  async function llmExplain(n) {
    const box = $("llm-box");
    box.innerHTML = "🤖 大模型思考中…（本地推理，可能要十几秒）";
    try {
      const res = await api("/api/llm/explain", { ply: n });
      box.innerHTML = `<b>🤖 AI 教练：</b><br>${res.explanation}`;
    } catch (e) {
      box.innerHTML = `❌ ${e.message}`;
    }
  }

  // ---------- 交互 ----------
  function onSquareClick(sq) {
    if (!state || !state.started || state.over) return;
    const p = state.board[sq];
    const myRed = state.playerSide === "红";
    const mine = p !== "." && ((p === p.toUpperCase()) === myRed);
    if (mine) {
      selected = (selected === sq) ? null : sq;
      render();
      return;
    }
    if (selected !== null) {
      const mv = uciOf(selected) + uciOf(sq);
      if ((state.legalMoves || []).includes(mv)) doMove(mv);
    }
  }

  async function api(path, body) {
    const res = await fetch(path, body === undefined
      ? {}
      : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || res.statusText);
    return data;
  }

  function busy(on) {
    $("thinking").classList.toggle("hidden", !on);
    for (const id of ["btn-new", "btn-undo", "btn-hint"]) $(id).disabled = on;
  }

  async function doMove(mv) {
    selected = null;
    hint = null;
    $("hint-box").classList.add("hidden");
    busy(true);
    try {
      state = await api("/api/game/move", { move: mv });
      selectedPly = 0; // 自动跳到最新一步
    } catch (e) {
      alert(e.message);
    } finally {
      busy(false);
      render();
    }
  }

  async function newGame() {
    busy(true);
    hint = null;
    selected = null;
    selectedPly = 0;
    $("hint-box").classList.add("hidden");
    $("explain-box").textContent = "对局开始。走一步棋，这里会告诉你每步棋的好坏。";
    try {
      flipped = $("side").value === "black";
      state = await api("/api/game/new", {
        difficulty: parseInt($("difficulty").value, 10),
        side: $("side").value,
      });
    } catch (e) {
      alert(e.message);
    } finally {
      busy(false);
      render();
    }
  }

  async function undo() {
    busy(true);
    hint = null;
    selected = null;
    try {
      state = await api("/api/game/undo", {});
      selectedPly = state.plies.length;
    } catch (e) {
      alert(e.message);
    } finally {
      busy(false);
      render();
    }
  }

  async function getHint() {
    busy(true);
    try {
      const res = await api("/api/game/hint");
      hint = res.move;
      const box = $("hint-box");
      box.textContent = `💡 提示：${res.moveCn}（引擎首选）`;
      box.classList.remove("hidden");
    } catch (e) {
      alert(e.message);
    } finally {
      busy(false);
      render();
    }
  }

  // ---------- 初始化 ----------
  async function init() {
    const diffs = await api("/api/difficulties");
    const sel = $("difficulty");
    for (const d of diffs) {
      const opt = document.createElement("option");
      opt.value = d.id;
      opt.textContent = `${d.id} · ${d.name}`;
      opt.title = d.desc;
      sel.appendChild(opt);
    }
    sel.value = "3";

    try {
      const llm = await api("/api/llm/status");
      if (llm.configured) {
        $("llm-toggle-wrap").classList.remove("hidden");
        $("llm-toggle").checked = llm.available;
        llmOn = llm.available;
        if (!llm.available) {
          $("llm-toggle-wrap").title = "Ollama 服务不可达，请确认已启动";
        }
      }
    } catch { /* LLM 状态获取失败不影响使用 */ }
    $("llm-toggle").addEventListener("change", (e) => { llmOn = e.target.checked; render(); });

    $("btn-new").addEventListener("click", newGame);
    $("btn-undo").addEventListener("click", undo);
    $("btn-hint").addEventListener("click", getHint);

    state = await api("/api/game/state");
    if (state.started) flipped = state.playerSide === "黑";
    render();
  }

  init().catch((e) => alert("初始化失败：" + e.message));
})();
