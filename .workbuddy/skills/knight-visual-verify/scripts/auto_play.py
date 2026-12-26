#!/usr/bin/env python3
"""自动打一局 + 每决策点自动留证（不等 LLM 往返），供最后统一 visual_check。

设计目的：战斗节奏快，若每个决策都等 LLM 看屏再动手，反应跟不上会被围殴致死。
本脚本直接对 DevAgent HTTP 接口做本地高频闭环（读 /state -> 算瞄准/走位/进门 -> 发 /action），
并在每个决策点自动调用 shot.py 抓屏写 manifest，保证「画面 + 状态」证据链完整；
整局打完后由 visual_check.py 统一体检 + 拼板目检。

用法（在仓库根目录 D:/Godot/Knight 下）：
  python .workbuddy/skills/knight-visual-verify/scripts/auto_play.py \
      --run-dir .tmp/visual-verify/run_<时间戳> --max-sec 180
"""
import argparse
import json
import math
import sys
import time
import urllib.request
from datetime import datetime
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import shot as shotmod

REPO_ROOT = shotmod.REPO_ROOT
LAYOUTS = REPO_ROOT / "Knight-Server" / "internal" / "world" / "data" / "room_layouts.json"

# 世界方向 -> 门键（room_layouts.json 用 N/S/E/W）
DIR_VEC = {"N": (0, 1), "S": (0, -1), "E": (1, 0), "W": (-1, 0)}
# 世界坐标 y 向上为正；godot move_y = -world_y（见 BattleMapCatalog.GodotMoveToWorld）
# aim_deg -> DegToRad -> GodotAimRadiansToWorldDegrees = -rad*180/pi => worldDeg = -aim_deg


class Client:
    """每请求独立短连接 + 失败重试，避免 keep-alive 在 Godot 切场景后挂起。"""

    def __init__(self, inst, port):
        self.inst = inst
        self.port = port
        self.base = f"http://127.0.0.1:{port}"
        self._last_capture_key = None

    def req(self, path, payload=None, timeout=8):
        data = json.dumps(payload).encode("utf-8") if payload is not None else None
        headers = {"Content-Type": "application/json"} if data is not None else {}
        last = None
        for attempt in range(3):
            try:
                req = urllib.request.Request(
                    self.base + path, data=data, headers=headers,
                    method="POST" if data is not None else "GET")
                with urllib.request.urlopen(req, timeout=timeout) as resp:
                    return json.loads(resp.read().decode("utf-8"))
            except Exception as exc:
                last = exc
                time.sleep(0.08)
        raise last

    def state(self):
        return self.req("/state")

    def act(self, payload):
        return self.req("/action", payload)

    def capture(self, label, action, note, run_dir):
        """与 shot.py 同一后端：状态摘要 + 截图 + manifest.jsonl 追加。"""
        digest = None
        try:
            digest = shotmod.state_digest(self.state())
        except Exception as exc:
            digest = {"state_error": f"{type(exc).__name__}: {exc}"}
        # 去重：同一 label + 同一状态摘要不重复抓屏（防大厅阶段卡住刷屏）
        key = (shotmod.slug(label), json.dumps(digest, ensure_ascii=False, sort_keys=True))
        if key == self._last_capture_key:
            return None, digest
        self._last_capture_key = key
        run_dir = Path(run_dir)
        shots_dir = run_dir / "shots"
        shots_dir.mkdir(parents=True, exist_ok=True)
        manifest = run_dir / "manifest.jsonl"
        step = 1
        if manifest.exists():
            with manifest.open(encoding="utf-8") as f:
                step = sum(1 for line in f if line.strip()) + 1
        else:
            (run_dir / "run.json").write_text(
                json.dumps({"started_at": datetime.now().astimezone().isoformat(timespec="seconds"),
                            "instance": self.inst, "mode": "auto_play"}, ensure_ascii=False, indent=2),
                encoding="utf-8")
        shot_path = shots_dir / f"{step:03d}_{shotmod.slug(label)}.png"
        # 截图失败不阻断战斗主循环（切场景瞬间偶发超时）
        try:
            shot = self.req("/screenshot", {"path": str(shot_path)}, timeout=6)
            width, height = shot.get("width"), shot.get("height")
            shot_rel = str(shot_path.relative_to(run_dir)).replace("\\", "/")
        except Exception as exc:
            print(f"  [shot skipped] {label}: {type(exc).__name__}", flush=True)
            width, height, shot_rel = None, None, None
        record = {
            "step": step,
            "ts": datetime.now().astimezone().isoformat(timespec="seconds"),
            "instance": self.inst,
            "label": shotmod.slug(label),
            "action": action,
            "note": note,
            "shot": shot_rel,
            "width": width,
            "height": height,
            "state": digest,
        }
        with manifest.open("a", encoding="utf-8") as f:
            f.write(json.dumps(record, ensure_ascii=False) + "\n")
        return step, digest


def ui_buttons(state):
    return {b["name"]: b for b in (state.get("ui") or {}).get("visible_buttons", [])}


def enabled(b):
    return isinstance(b, dict) and not b.get("disabled", False)


def find_room_row(state):
    for b in (state.get("ui") or {}).get("visible_buttons", []):
        if b["name"].startswith("@Button@") and "RoomList" in b.get("path", ""):
            return b["name"]
    return None


def load_layouts():
    raw = json.loads(LAYOUTS.read_text(encoding="utf-8"))
    rooms = raw["rooms"]
    return {int(r["id"]): r for r in rooms} if isinstance(rooms, list) else {int(k): v for k, v in rooms.items()}


def player_entity(battle):
    eid = battle.get("local_entity_id")
    for e in battle.get("entities", []):
        if e["entity_id"] == eid and e["type"] == "EntityPlayer":
            return e
    return None


def aim_for(dx, dy):
    """世界方向 (dx,dy) -> aim_deg（worldDegrees = -aim_deg）。"""
    return -math.degrees(math.atan2(dy, dx))


def move_for(wx, wy):
    """世界移动向量 -> godot set_input 的 (move_x, move_y)。"""
    n = math.hypot(wx, wy) or 1.0
    return round(wx / n, 3), round(-wy / n, 3)


def combat_tick(cli, state, tick):
    """一次战斗决策：瞄准最近敌人 + 持续开火 + 走位拉扯 + CD 好放技能。"""
    b = state["battle"]
    me = player_entity(b)
    enemies = [e for e in b.get("entities", []) if e["type"] == "EntityEnemy"]
    if me is None or not enemies:
        return "empty"
    target = min(enemies, key=lambda e: (e["world_x"] - me["world_x"]) ** 2 + (e["world_y"] - me["world_y"]) ** 2)
    dx = target["world_x"] - me["world_x"]
    dy = target["world_y"] - me["world_y"]
    d = math.hypot(dx, dy) or 1e-3
    ux, uy = dx / d, dy / d
    # 切向绕圈 + 距离保持（手枪射程 15，保持 5~7 较安全）
    tx, ty = -uy, ux
    if d < 3.2:
        wx, wy = -ux * 0.85 + tx * 0.6, -uy * 0.85 + ty * 0.6
    elif d > 8.0:
        wx, wy = ux * 0.7 + tx * 0.7, uy * 0.7 + ty * 0.7
    else:
        wx, wy = tx * 0.85 - ux * 0.15, ty * 0.85 - uy * 0.15
    mx, my = move_for(wx, wy)
    skill = (b.get("local_skill_cd_remaining") or 0) <= 0 and d < 6.5
    cli.act({
        "type": "set_input", "move_x": mx, "move_y": my,
        "aim_deg": round(aim_for(dx, dy), 1),
        "attack": True, "skill": skill, "duration_ms": 260,
    })
    return "firing"


def pick_door_target(battle, layouts):
    """选一个「已开 + 有邻居 + 优先未访问战斗房」的门，返回 (dir_key, (cx, cy))。"""
    cur_id = battle.get("current_node_id")
    map_id = battle.get("map_id")
    nodes = {n["node_id"]: n for n in battle.get("floor_nodes", [])}
    cur = nodes.get(cur_id)
    layout = layouts.get(map_id)
    if not cur or not layout:
        return None
    doors_mask = battle.get("doors_mask", 0)
    dir_bit = {"N": 1, "S": 2, "E": 4, "W": 8}
    best = None
    for dkey, (vx, vy) in DIR_VEC.items():
        if not (doors_mask & dir_bit[dkey]):
            continue
        # 是否有邻接节点；只往未访问的房间走，避免清房后在已访问房间间来回横跳
        nb = next((n for n in nodes.values()
                   if n["grid_x"] == cur["grid_x"] + vx and n["grid_y"] == cur["grid_y"] + vy), None)
        if nb is None or nb["visited"]:
            continue
        door = (layout.get("doors") or {}).get(dkey)
        if not door or "trigger" not in door:
            continue
        x0, y0, x1, y1 = door["trigger"]
        center = ((x0 + x1) / 2.0, (y0 + y1) / 2.0)
        # 优先级：未清 > role 战斗房(1/2)
        score = (0 if not nb["cleared"] else 1) + (0 if nb["role"] in (1, 2) else 1)
        if best is None or score < best[0]:
            best = (score, dkey, center, nb["node_id"])
    return best[1:] if best else None


def nav_tick(cli, state, center):
    """把本地玩家导航到门 trigger 中心（不带攻击）。"""
    me = player_entity(state["battle"])
    if me is None:
        return False
    dx = center[0] - me["world_x"]
    dy = center[1] - me["world_y"]
    if math.hypot(dx, dy) < 0.25:
        cli.act({"type": "set_input", "move_x": 0, "move_y": 0, "attack": False, "duration_ms": 120})
        return True
    mx, my = move_for(dx, dy)
    cli.act({"type": "set_input", "move_x": mx, "move_y": my, "attack": False, "duration_ms": 220})
    return False


def step_host(p1, s1, emit):
    """房主 p1：主菜单 -> 建房 -> 密码确认 -> 准备 -> 等双人就绪 -> 开局。"""
    b = ui_buttons(s1)
    room = s1.get("room") or {}
    members = room.get("members") or []
    all_ready = len(members) >= 2 and all(m.get("ready") for m in members)
    # 密码弹窗 Confirm 优先于 CreateRoom（弹窗打开时 CreateRoom 仍可见）
    if "ConfirmButton" in b and enabled(b["ConfirmButton"]):
        p1.act({"type": "click_button", "name": "ConfirmButton"})
        emit(p1, "room_confirm", "p1 click ConfirmButton", "确认创建房间")
        return False
    if "StartButton" in b and enabled(b["StartButton"]):
        p1.act({"type": "click_button", "name": "StartButton"})
        emit(p1, "lobby_start", "p1 click StartButton", "开局：进入联机大厅")
        return False
    if "CreateRoomButton" in b and enabled(b["CreateRoomButton"]):
        p1.act({"type": "click_button", "name": "CreateRoomButton"})
        emit(p1, "room_create", "p1 click CreateRoomButton", "创建房间（密码弹窗）")
        return False
    if "StartGameButton" in b and enabled(b["StartGameButton"]) and all_ready:
        p1.act({"type": "click_button", "name": "StartGameButton"})
        emit(p1, "start_game", "p1 click StartGameButton", "双人就绪，开局")
        return True
    if "ReadyButton" in b and enabled(b["ReadyButton"]):
        p1.act({"type": "click_button", "name": "ReadyButton"})
        emit(p1, "p1_ready", "p1 click ReadyButton", "p1 准备")
    return False


def step_guest(p2, s2, emit):
    """队友 p2：主菜单 -> 房间列表 -> 选中房间 -> 加入 -> 准备。"""
    b = ui_buttons(s2)
    if "StartButton" in b and enabled(b["StartButton"]):
        p2.act({"type": "click_button", "name": "StartButton"})
        emit(p2, "p2_start", "p2 click StartButton", "p2 进入联机大厅")
        return
    row = find_room_row(s2)
    join = b.get("JoinRoomButton")
    if not row and "RefreshButton" in b and enabled(b["RefreshButton"]):
        p2.act({"type": "click_button", "name": "RefreshButton"})
        emit(p2, "p2_refresh", "p2 click RefreshButton", "p2 刷新房间列表")
        return
    if row and join and not enabled(join):
        p2.act({"type": "click_button", "name": row})
        emit(p2, "p2_select_room", f"p2 click {row}", "p2 选中房间")
        return
    if row and join and enabled(join):
        p2.act({"type": "click_button", "name": "JoinRoomButton"})
        emit(p2, "p2_join", "p2 click JoinRoomButton", "p2 加入房间")
        return
    if "ReadyButton" in b and enabled(b["ReadyButton"]):
        p2.act({"type": "click_button", "name": "ReadyButton"})
        emit(p2, "p2_ready", "p2 click ReadyButton", "p2 准备")


def run_lobby(p1, p2, emit):
    """大厅自动化：p1 与 p2 各自独立推进，互不阻塞。"""
    s1, s2 = p1.state(), p2.state()
    started = step_guest(p2, s2, emit)
    if step_host(p1, s1, emit):
        return True
    return started


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--p1-port", type=int, default=19100)
    ap.add_argument("--p2-port", type=int, default=19101)
    ap.add_argument("--run-dir", default=None)
    ap.add_argument("--max-sec", type=float, default=180, help="整局最大运行秒数")
    ap.add_argument("--combat-shot-every", type=float, default=1.5, help="战斗中抓屏最小间隔秒")
    args = ap.parse_args()

    run_dir = Path(args.run_dir) if args.run_dir else (shotmod.RUNS_ROOT / f"run_{datetime.now():%Y%m%d-%H%M%S}")
    if not run_dir.is_absolute():
        run_dir = (REPO_ROOT / run_dir).resolve()
    run_dir.mkdir(parents=True, exist_ok=True)
    layouts = load_layouts()
    p1, p2 = Client("p1", args.p1_port), Client("p2", args.p2_port)
    t0 = time.time()
    phase = "lobby"
    last_shot = 0.0
    last_node = None
    log = []

    def emit(cli, label, action, note):
        nonlocal last_shot
        step, digest = cli.capture(label, action, note, run_dir)
        last_shot = time.time()
        if step is not None:
            log.append({"step": step, "label": label, "note": note})
            print(f"[{time.time()-t0:5.1f}s] #{step:02d} {label}: {note}", flush=True)
        return digest

    tick = 0
    try:
        while time.time() - t0 < args.max_sec:
            tick += 1
            if tick % 20 == 1:
                print(f"  [heartbeat {time.time()-t0:5.1f}s] tick={tick} phase={phase}", flush=True)
            s1, s2 = p1.state(), p2.state()
            # 结束判定：任一客户端出现结算
            if (s1.get("battle") or {}).get("match_result") or (s2.get("battle") or {}).get("match_result"):
                emit(p1, "result_settlement", "inspect settlement", "整局结束/结算界面")
                phase = "done"
                break

            if phase == "lobby":
                if s1.get("procedure") != "ProcedureLobby":
                    emit(p1, "battle_enter", "battle first frame", "进入战斗")
                    phase = "battle"
                    last_node = (s1.get("battle") or {}).get("current_node_id")
                    continue
                started = run_lobby(p1, p2, emit)
                # emit 内部已对点击抓屏；开局后等战斗场景加载
                if started:
                    time.sleep(1.8)
                else:
                    time.sleep(0.15)
                continue

            # ---- 战斗阶段 ----
            b1 = s1.get("battle") or {}
            node = b1.get("current_node_id")
            enemies = b1.get("enemy_count") or 0
            door_open = b1.get("door_open", False)
            if node != last_node:
                emit(p1, f"node_{node}_enter", "inspect new room", f"切房到 node {node}，敌人 {enemies}")
                last_node = node
                last_shot = time.time()

            if enemies > 0:
                st = combat_tick(p1, s1, int((time.time() - t0) * 10))
                combat_tick(p2, s2, int((time.time() - t0) * 10))
                if time.time() - last_shot >= args.combat_shot_every:
                    hp = b1.get("local_hp")
                    emit(p1, "battle_combat", "auto aim + fire + strafe",
                         f"node {node} 敌 {enemies} HP {hp} 技能CD {b1.get('local_skill_cd_remaining')}")
            elif door_open:
                target = pick_door_target(b1, layouts)
                if target:
                    dkey, center, nb_id = target
                    if time.time() - last_shot >= args.combat_shot_every:
                        emit(p1, f"room_clear_door_{dkey}", "navigate both players to door",
                             f"node {node} 清房，双人导航至 {dkey} 门 -> node {nb_id}")
                    d1 = nav_tick(p1, s1, center)
                    d2 = nav_tick(p2, s2, center)
                    if d1 and d2:
                        time.sleep(0.35)
                else:
                    # 无未访问邻居 = 本层已探索完，干净收尾
                    nodes = b1.get("floor_nodes") or []
                    if nodes and all(n.get("visited") for n in nodes):
                        emit(p1, "run_complete", "exploration done", "本层房间已全部探索完毕")
                        phase = "done"
                        break
                    time.sleep(0.2)
            else:
                # 房间未清但敌人列表空（可能波次预警中），稍等
                time.sleep(0.2)
            time.sleep(0.18)
    except Exception as exc:
        emit(p1, "auto_play_error", "exception", f"脚本异常 {type(exc).__name__}: {exc}")
        raise
    finally:
        (run_dir / "auto_play.log.json").write_text(json.dumps(log, ensure_ascii=False, indent=2), encoding="utf-8")
        try:
            last_digest = shotmod.state_digest(p1.state())
        except Exception:
            last_digest = None
        summary = {
            "run_dir": str(run_dir),
            "elapsed_sec": round(time.time() - t0, 1),
            "steps": len(log),
            "phase": phase,
            "last_state": last_digest,
        }
        print(json.dumps(summary, ensure_ascii=False, indent=2), flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
