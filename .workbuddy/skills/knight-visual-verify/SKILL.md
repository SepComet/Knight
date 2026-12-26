---
name: knight-visual-verify
description: 使用 knight-dev MCP 操控 Knight 客户端（打游戏、联调或回归测试）并做视觉验证时使用。默认走「自动打局 + 最后统一验证」：scripts/auto_play.py 在本地闭环高频决策一整局并自动抓屏留证，打完后再跑 scripts/visual_check.py 统一体检（黑屏/近似纯色/与上一帧几乎相同）并生成缩略图拼板 contact_sheet.png。手动单步调试时才用 scripts/shot.py 每决策一屏。用于验证 UI/贴图/特效/渲染效果或排查画面异常。
agent_created: true
---

# Knight 视觉验证（自动打局 + 最后统一验证）

## 何时使用

- 用 `knight-dev` MCP（`clients_launch` / `client_state` / `client_act`）操控 Knight 客户端打游戏、走查联机流程或回归测试时。
- 需要自动打一局并留下全程画面作为视觉证据、事后验证 UI / 贴图 / 特效 / 渲染效果时。
- 用户说「打一局」「验证视觉效果」「看看画面对不对」之类。

## 核心规则

1. **默认「自动打局 + 最后验证」，不要边打边等 LLM 决策**：战斗节奏快、LLM 每步往返慢，若每个决策都等模型看屏再出手，玩家会站桩被围殴致死。用 `scripts/auto_play.py` 在本地闭环（读 `/state` → 算瞄准/走位/进门 → 发 `/action`）一次打完整局，**抓屏留证由脚本自动做**，结束后再统一 `visual_check.py` 体检。
2. 手动单步调试（排查某个具体交互）时才走「每决策一屏」：每次 `client_act` 前跑 `scripts/shot.py` 抓一屏写 manifest；纯状态查询不用拍。
3. 截图统一落在 `.tmp/visual-verify/<run-id>/`（被 .gitignore 忽略，不进 git）。

## 工作流

### A. 自动打局（推荐，用于「打一局 / 视觉验证」）

```bash
# 1. 确认实例存活（没有就 clients_launch 起 2 个）
python .workbuddy/skills/knight-visual-verify/scripts/auto_play.py \
    --run-dir .tmp/visual-verify/run_<时间戳> --max-sec 150
```

- 脚本直接对 DevAgent HTTP（19100/19101）做本地高频闭环，不经 MCP/LLM 往返：大厅自动化（建房/刷新/加入/准备/开局）→ 战斗自动瞄准最近敌人 + 切向走位 + CD 好放技能 → 清房后双人导航进未访问房间的门 trigger。
- **关键机制**（踩坑固化）：
  - 切房需全员存活玩家进入门 trigger 矩形（`room.go:935 allAlivePlayersInRect`）；起始房北门 trigger 世界坐标 x∈[8,10], y∈[13,14]。
  - `aim_deg` 经 `DegToRad` 再取负得世界角度：`worldDeg = -aim_deg`，所以瞄准世界方向 (dx,dy) 用 `aim_deg = -degrees(atan2(dy,dx))`；`move_y = -world_y`。
  - 大厅按钮优先级：密码弹窗的 `ConfirmButton` 要先于 `CreateRoomButton` 判断（弹窗打开时后者仍可见）；p1/p2 各自独立推进，别让一方分支把另一方「饿死」；房间列表「暂无房间」时 p2 要点 `RefreshButton`。
  - HTTP 用每请求独立短连接 + 节流（约 5Hz），**别用 keep-alive 复用**（Godot 切场景后复用连接会挂起），也别无 sleep 高频短连接（会耗尽 Windows 临时端口报 WinError 10048）。
- 每决策点脚本自动抓屏写 `manifest.jsonl`（同 shot.py 格式），打完后统一走「C. 统一体检 + 拼板目检」。

### B. 手动单步（排查特定交互时）

#### B1. 准备

- `mcp__knight-dev__clients_list` 确认实例存活，没有就 `clients_launch` 启动。
- 选定 run 目录：`.tmp/visual-verify/run_<yyyymmdd-HHMMSS>`（shot.py 不传 `--run-dir` 时自动生成；想固定目录就传 `--run-dir`）。

#### B2. 每个决策循环（先拍、后动）

```bash
python .workbuddy/skills/knight-visual-verify/scripts/shot.py --id p1 --label <英文slug> --action "<接下来要执行的动作>" --note "<可选中文备注>"
```

- label 用英文/拼音 slug（如 `lobby_login`、`room_create`、`battle_move`），文件名自动编号为 `NNN_label.png`。
- shot.py 内部先 `GET /state` 取状态摘要，再 `POST /screenshot` 落盘，再向 `manifest.jsonl` 追加 `{step,ts,instance,label,action,note,shot,width,height,state}`；与 MCP 的 `client_state` / `client_screenshot` 同一后端，一步成对记录「画面 + 状态」。
- shot.py 打印的 `state` 摘要（scene / procedure / network / active_modal / room / battle / ui_buttons）可直接作为决策依据。
- 然后正常调用 `mcp__knight-dev__client_act` 执行动作。
- 动作完成且画面应有变化时，可按需再拍一张 `--label after_<动作>` 留证。

### C. 统一体检 + 拼板目检（A / B 打完后都走这一步）

```bash
"C:/Users/September/AppData/Local/Python/pythoncore-3.10-64/python.exe" .workbuddy/skills/knight-visual-verify/scripts/visual_check.py --run-dir .tmp/visual-verify/<run-id>
```

- 必须用带 Pillow 的解释器（默认 `python` 3.13 没装 Pillow）；在仓库根目录 `D:/Godot/Knight` 下运行。
- 产出：`report.md`（每步指标表）、`contact_sheet.png`（3 列缩略图拼板，每格标注 `#step label [标记]`）。
- 用 ViewImage 看 `contact_sheet.png` 做整体目检，只对带标记或可疑的步骤打开原图 `shots/NNN_*.png` 细看。
- 汇报时给出：run 目录、步数、有标记的步骤清单、结论。

## 指标与标记解读

| 指标 | 含义 | 判读 |
| --- | --- | --- |
| mean_luma | 平均亮度 0~255 | sRGB 修复后主菜单≈27、联机大厅≈16、战斗场景更高；<6 视为黑屏 |
| dark_ratio | 亮度<8 的像素占比 | >0.98 视为黑屏 / 渲染失败 |
| unique_colors | 128×72 缩略图颜色数 | ≤4 视为近似纯色（多半缺贴图 / 空白） |
| diff_prev | 与上一帧 192×108 灰度平均绝对差 | <0.2 标「与上一帧几乎相同」：等待中的静止画面属正常，刚做完动作还一样才可疑 |

- 标记只是线索，不下最终结论：黑屏 / 近似纯色大概率是贴图或渲染问题，需打开原图确认（若是启动后大面积缺贴图，用 Godot `--headless --path Knight-Client --import` 重导入资源）。
- 「与上一帧几乎相同」不一定是错误（比如静观菜单），如实写进结论即可。

## 方案说明（为什么这么做）

- **自动打局 + 过程留证（默认必做）**：战斗节奏快、LLM 逐步往返会拖慢到打不过，所以由 `auto_play.py` 本地闭环高频决策打完整局，期间每个决策点自动抓屏写 manifest（不暂停等 LLM），既保住「画面 + 状态」证据链、又不牺牲操作速度。
- **最后统一看图**：体检和目检放在整局结束之后，把黑屏、纯色、静止帧、帧间 diff 交给脚本算，再用拼板一次过完，只对可疑帧放大原图——不介入打的过程。
- **手动每决策一屏（备选）**：仅排查某个具体交互时，才用 `shot.py` 由我逐步看屏决策。
- 更严格的视觉回归可再加：与 golden baseline 同步骤对比 diff 比例、Godot Movie Maker 逐帧录像；当前 skill 覆盖「自动打局留证 + 自动筛查 + 拼板目检」。

## 附带脚本

- `scripts/auto_play.py`：**自动打一局**（本地闭环高频决策 + 自动抓屏留证），默认入口。
- `scripts/shot.py`：单决策点抓屏（状态摘要 + 截图 + manifest），手动单步时用。
- `scripts/visual_check.py`：整 run 体检 + `report.md` + `contact_sheet.png`，打完后统一跑。

## 判读注意

- 截图颜色空间已修复：`DevAgentComponent.cs` 的 `CaptureScreenshotOnMainThread` 在 `hdr_2d=true` 下会先把线性 HDR viewport 纹理 `Convert(Rgba8)` 再 `LinearToSrgb()`，截图亮度与屏幕一致（主菜单 mean_luma≈27、联机大厅≈15.7），深色 UI 不再被误判黑屏。若发现截图又变暗，先确认客户端是否已重新编译。
- 若真出现「黑屏」标记（mean_luma<6 或 dark_ratio>0.98），大概率是切场景瞬间或真缺贴图，打开原图确认；大面积缺贴图用 Godot `--headless --path Knight-Client --import` 重导入。
