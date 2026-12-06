# UI 视觉设计规范

## 1. 设计目标与核心原则

针对客户端早期原型中“三套画风混搭、无意义套娃实线框、按钮主次不分、说明书式纯文本堆砌”的问题，全游戏 UI 统一遵循以下四条铁律：

1. **统一材质母体（暗铁石板 + 暖金琥珀）**：容器与底板采用冷色调黑曜石/暗铁石刻像素材质，核心交互焦点采用暖金琥珀锻造块，与地牢冷色环境及篝火暖光保持同一世界观。
2. **统一像素倍率（`1upx = 2px`）**：在 `1152 × 648` 基准视口下，所有 UI 九宫格边框、切角、铆钉、阴影及符号图标均以 `2px` 屏幕像素为最小艺术像素网格（`TextureFilter = Nearest`），彻底禁用 CSS 式抗锯齿圆角线框（`StyleBoxFlat` 圆角）与 `.svg` 平滑矢量图标混排。
3. **容器克制与列表去框化**：外层弹窗使用一级石板框后，内部滚动区仅用内凹暗槽承托；列表行一律废除四边实线框，改用奇偶微弱底色差、悬停高亮底条与左侧选中色柱。
4. **游戏语汇符号化（Icon-First）**：等级、双货币、基础战斗属性、房间加密、排名奖杯、Buff 状态优先用约定俗成的像素符号表达，删除冗余说明前缀（如 `"Lv.xx"`、`"蓝币余额："`、`"金币 xx G"`、`"密码：有/无"`）。

---

## 2. 色彩令牌（Color Tokens）

代码中统一从 `SepCore.UI.Common.UiPalette` 读取，禁止在各业务 View 中散落硬编码色值。

### 2.1 表面与容器层（Surfaces）

| 令牌名 | Hex | 用途 |
| --- | --- | --- |
| `ScreenBackdrop` | `#0B0F19` | 二级全屏页面（房间浏览、等待房、结算页）深渊石板底色 |
| `ModalDimmer` | `#050811B8` | 模态弹窗（登录、商店、排行榜、历史战绩、密码框）全屏 72% 压暗遮罩 |
| `PanelSurface` | `#141B29` | 一级弹窗与主面板石板表面（配黑铁切角边 `#070A10`、受光棱 `#3B4A66`、四角暖金铆钉 `#E5A93C`） |
| `CardSurface` | `#1B2436` | 二级角色卡片、玩家槽位表面（配简洁像素切角边 `#313F59`，无铆钉） |
| `RecessedSurface` | `#0B0F18` | 内凹槽表面（输入框、列表滚动槽、聊天底槽、进度条底轨，上暗 `#06080E` 下亮 `#263247`） |
| `RowEven` / `RowOdd` | `#17203099` / `#00000000` | 去框列表偶/奇行交替底色 |
| `RowHover` / `RowSelected` | `#25334BCC` / `#2E405E` | 列表行悬停与选中底色（选中态左附 `4px` `#F59E0B` 琥珀指示条） |
| `Divider` | `#243044` | `2px` 像素内部分割线 |

### 2.2 按钮语义层（4-Tier Buttons）

| 层级 | Theme Variation | 主体色 / 顶高光 / 底厚唇 | 适用场景 |
| --- | --- | --- | --- |
| 一级主行动 | `PrimaryButton` | `#E59426` / `#FFE082` / `#8C4B10` | 每屏唯一核心推进动作：开始游戏、准备、确认登录/创建/购买/升级 |
| 二级常规行动 | `SecondaryButton` | `#28344A` / `#516485` / `#131A26` | 次要与并列导航：角色商店、排行榜、战绩、返回、取消、发送 |
| 三级危险行动 | `DangerButton` | `#A6343C` / `#E86B72` / `#59161D` | 破坏性或逆向状态动作：离开房间、取消准备、退出登录 |
| 四级幽灵图标 | `GhostButton` | 常态全透明 / 悬停 `#25324ACC` | 弹窗右上角关闭 `×`、刷新图标、主界面右上角工具栏、折叠开关 |
| 统一禁用态 | 各按钮 `disabled` | `#1D2330`（边框 `#2B3345`，字 `#59657A`） | 条件未满足或请求进行中，与可点击态保持明显明度落差 |

### 2.3 文本与游戏业务语义色

| 令牌名 | Hex | 语义约束 |
| --- | --- | --- |
| `TextPrimary` | `#F4EFE6` | 正文、标题、按钮主文字（暖象牙白，避免刺眼纯白） |
| `TextSecondary` | `#94A3B8` | 副标题、表头列名、次要说明 |
| `TextMuted` | `#59657A` | 占位符、禁用文案、空状态提示 |
| `BlueCoin` | `#38BDF8` | **局外永久货币（灵魂蓝晶 / 蓝币）唯一标准色**，严禁混用黄色 |
| `DungeonGold` | `#FBBF24` | **局内单局货币（地牢金币）唯一标准色** |
| `StarFilled` / `StarEmpty` | `#FACC15` / `#334155` | 角色养成实心金星与未填充暗铁星槽 |
| `StatHp` / `StatShield` / `StatEnergy` | `#EF4444` / `#2DD4BF` / `#3B82F6` | 生命、护盾、能量三围数值与进度条填充色 |
| `StatAtk` / `StatSpd` | `#FB923C` / `#A3E635` | 伤害加成、移动速度属性芯片色 |
| `StatusReady` / `StatusDanger` | `#4ADE80` / `#F87171` | 已准备/就绪绿、余额不足/阵亡/告警红 |

---

## 3. 字体与字阶规范（Typography Scale）

全局字体唯一入口为 `res://Textures/Ninja Adventure - Asset Pack/Ui/Font/UIFont.tres`（英文数字 `NormalFont.ttf` + 中文 `10px` 点阵 `KnightCjk10-NoAscii.ttf`）。为避免 `10px` 点阵字在任意非整数倍缩放下笔画断裂发虚，全工程严格收敛为 **5 档字号**：

| 字阶名 / Variation | 字号 | 阴影 / 描边 | 用途 |
| --- | --- | --- | --- |
| `BrandTitle` | `60px` (`6×`) | 阴影 `(0, 4)` `#050811EA` + `4px` 外描边 | Splash 与主菜单 `KNIGHT` 品牌标识 |
| `PrimaryTitle` | `30px` (`3×`) | 阴影 `(0, 2)` `#050811CC` | 页面大标题、模态弹窗主标题 |
| `SecondaryTitle` | `20px` (`2×`) | 阴影 `(0, 2)` `#050811B3`，字色 `#F8C662` | 区块小标题、角色卡标题、排行榜分栏标题 |
| `Body`（默认） | `20px` (`2×`) | 阴影 `(1, 2)` `#070A10CC` | 按钮文案、输入框、列表主内容、货币与属性主数值 |
| `CaptionLabel` | `15px` (`1.5×`) | 阴影 `(1, 1)` `#070A10CC`，字色 `#94A3B8` | 辅助说明、表头字段、次级角标（世界空间极小标签限用 `10px` `1×`） |

> 禁止新增 `9 / 11 / 12 / 13 / 14 / 16 / 18 / 22 / 24 / 28 / 36 / 64` 等计划外字号覆盖。

---

## 4. 九宫格资产与物理按压交互规范

定制像素 UI 贴图集中存放于 `Knight-Client/Textures/UI/Theme/` 与 `Knight-Client/Textures/UI/Icons/`，由脚本 `Knight-Tools/generate-ui-theme-assets.py` 确定性生成：

1. **面板层级切片**：
   - `PanelContainer`（默认一级面板）：`panel_stone.png`（`48×48`，九宫边距 `14px`），四角带暖金铆钉，内边距 `L/R 20, T/B 16`。
   - `CardPanel`（二级卡片）：`panel_card.png`（`32×32`，九宫边距 `8px`），简洁石质切角框，内边距 `12px`。
   - `RecessedPanel`（内凹槽）：`panel_recessed.png`（`24×24`，九宫边距 `6px`），上暗下亮内陷结构，内边距 `10px`。
2. **按钮机械下沉反馈（替代果冻缩放）**：
   - 实体像素按钮（`PrimaryButton` / `SecondaryButton` / `DangerButton`）常态与悬停态底部具有 `4px`（`2upx`）立体暗色底唇。
   - 按压态（`pressed`）贴图顶面整体下移 `2px`、底唇收窄至 `2px`；`ButtonVisual` 同步将内部标题 `Label` 与 `Icon` 向下偏移 `+2px`，松开复位，呈现清脆的像素机关按键手感。
   - 页签切换统一使用 `TabButton` 变体（`tab_active.png` / `tab_inactive.png`），严禁将选中页签设为 `Disabled = true` 充当高亮。

---

## 5. 游戏符号组件与去文本化契约

公共组件位于 `Knight-Client/Scripts/UI/Common/`（命名空间 `SepCore.UI.Common`）：

| 业务概念 | 旧写法（禁止） | 规范组件与视觉形态 |
| --- | --- | --- |
| 角色等级 / 未解锁 | `"骑士 Lv.3"`、`"(未解锁)"` | `StarLevelBar`：`5` 颗像素星槽（已达等级填 `icon_star_filled.png`，未达填 `icon_star_empty.png`）；未解锁显示 `icon_lock.png` |
| 局外蓝币（余额 / 价格 / 奖励） | `"蓝币余额：500"`、`"解锁 (500 蓝币)"`、`"+120 蓝币"` | `CurrencyBadge(CurrencyKind.BlueCoin)`：`[icon_coin_blue.png] 500`，价格态余额不足时数字自动染 `#F87171` |
| 局内金币（HUD / 商店 / 掉落） | `"金币 45 G"`、`"30 金币"` | `CurrencyBadge(CurrencyKind.DungeonGold)`：`[icon_coin_gold.png] 45` |
| 角色与武器基础属性 | `"HP 100 · 移速 5.0 · 伤害 +10%"` | `StatBadge`：`[icon_hp] 100`、`[icon_shield] 40`、`[icon_energy] 180`、`[icon_atk] +10%`、`[icon_spd] 5.0` |
| 房间密码 / 排名 / 关闭刷新 | `"密码：有"`、`"#1"`、橙色木块 `"×"` / `"刷新"` | `icon_lock.png`、`GoldCup.png` / `SilverCup.png`、`GhostButton` + `icon_close.png` / `icon_refresh.png` |
| 排行榜 / 战绩 / 房间 / 结算列表行 | 每行 `new PanelContainer()` 套 `2px` 实线蓝框或橙色按钮底 | `BorderlessListRow`：无外框，按行号自动应用奇偶微底色、悬停高亮与选中左侧琥珀色条 |
