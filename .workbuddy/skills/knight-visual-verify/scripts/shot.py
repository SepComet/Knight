#!/usr/bin/env python3
"""在 Knight 客户端的一个「决策点」抓一屏：状态摘要 + 截图 + manifest 落盘。

调用的是 DevAgent 的本地 HTTP 接口（GET /state、POST /screenshot），与
knight-dev MCP 的 client_state / client_screenshot 同一后端，保证「状态 + 画面」成对记录。

用法示例：
  python shot.py --id p1 --label lobby_mainmenu --action "click StartButton"
  python shot.py --id p1 --label battle_start --note "进入战斗第一帧"
"""
import argparse
import json
import re
import sys
import urllib.request
from datetime import datetime
from pathlib import Path


def find_repo_root(start: Path) -> Path:
    for p in (start, *start.parents):
        if (p / "Knight-Proto" / "knight.proto").exists():
            return p
    return Path.cwd()


REPO_ROOT = find_repo_root(Path(__file__).resolve())
REGISTRY = REPO_ROOT / ".tmp" / "dev-clients" / "registry.json"
RUNS_ROOT = REPO_ROOT / ".tmp" / "visual-verify"


def resolve_port(instance: str, port: int | None) -> int:
    if port:
        return port
    try:
        reg = json.loads(REGISTRY.read_text(encoding="utf-8"))
        for inst in reg.get("instances", []):
            if inst.get("id") == instance and inst.get("port"):
                return int(inst["port"])
    except Exception:
        pass
    m = re.fullmatch(r"p(\d+)", instance.lower())
    if m:
        return 19100 + int(m.group(1)) - 1
    return 19100


def http_json(url: str, payload=None, timeout: float = 20.0):
    data = None
    headers = {}
    if payload is not None:
        data = json.dumps(payload).encode("utf-8")
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(
        url, data=data, headers=headers, method="POST" if payload is not None else "GET"
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def slug(text: str, fallback: str = "shot") -> str:
    s = re.sub(r"[^A-Za-z0-9_-]+", "_", text.strip()).strip("_")
    return s or fallback


def state_digest(state: dict) -> dict:
    """从 /state 的完整 JSON 里摘出写 manifest 用的紧凑摘要。"""
    digest = {
        "scene": state.get("scene"),
        "procedure": state.get("procedure"),
        "network": (state.get("network") or {}).get("state"),
        "active_modal": state.get("active_modal") or None,
    }
    room = state.get("room")
    if isinstance(room, dict):
        digest["room"] = {"room_id": room.get("room_id"), "state": room.get("state")}
    battle = state.get("battle")
    if isinstance(battle, dict):
        digest["battle"] = {
            "hp": battle.get("local_hp"),
            "max_hp": battle.get("local_max_hp"),
            "enemies": battle.get("enemy_count"),
            "bosses": battle.get("boss_count"),
            "gold": battle.get("gold"),
            "node": battle.get("current_node_id"),
            "downed": battle.get("downed"),
        }
    ui = state.get("ui") or {}
    buttons = [b.get("name") for b in ui.get("visible_buttons", []) if not b.get("disabled")]
    if buttons:
        digest["ui_buttons"] = buttons[:12]
    return digest


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--id", default="p1", help="客户端实例 id，默认 p1")
    ap.add_argument("--port", type=int, default=None, help="DevAgent 端口（默认从 registry.json 解析）")
    ap.add_argument("--label", required=True, help="决策点短标签（英文/拼音 slug，用于文件名）")
    ap.add_argument("--action", default="", help="接下来打算做的动作（写入 manifest）")
    ap.add_argument("--note", default="", help="补充说明（可中文，写入 manifest）")
    ap.add_argument("--run-dir", default=None, help="指定 run 目录（默认 .tmp/visual-verify/run_<时间戳>）")
    args = ap.parse_args()

    label = slug(args.label)
    run_dir = Path(args.run_dir) if args.run_dir else RUNS_ROOT / f"run_{datetime.now():%Y%m%d-%H%M%S}"
    if not run_dir.is_absolute():
        run_dir = (REPO_ROOT / run_dir).resolve()
    shots_dir = run_dir / "shots"
    shots_dir.mkdir(parents=True, exist_ok=True)
    manifest_path = run_dir / "manifest.jsonl"

    step = 1
    if manifest_path.exists():
        with manifest_path.open(encoding="utf-8") as f:
            step = sum(1 for line in f if line.strip()) + 1
    else:
        (run_dir / "run.json").write_text(
            json.dumps(
                {"started_at": datetime.now().astimezone().isoformat(timespec="seconds"), "instance": args.id},
                ensure_ascii=False,
                indent=2,
            ),
            encoding="utf-8",
        )

    port = resolve_port(args.id, args.port)
    base = f"http://127.0.0.1:{port}"

    digest = None
    state_error = None
    try:
        digest = state_digest(http_json(f"{base}/state"))
    except Exception as exc:  # 截图最重要，状态拿不到也继续
        state_error = f"{type(exc).__name__}: {exc}"

    shot_path = shots_dir / f"{step:03d}_{label}.png"
    shot = http_json(f"{base}/screenshot", {"path": str(shot_path)})

    record = {
        "step": step,
        "ts": datetime.now().astimezone().isoformat(timespec="seconds"),
        "instance": args.id,
        "label": label,
        "action": args.action,
        "note": args.note,
        "shot": str(shot_path.relative_to(run_dir)).replace("\\", "/"),
        "width": shot.get("width"),
        "height": shot.get("height"),
        "state": digest,
    }
    if state_error:
        record["state_error"] = state_error
    with manifest_path.open("a", encoding="utf-8") as f:
        f.write(json.dumps(record, ensure_ascii=False) + "\n")

    print(json.dumps({"ok": shot.get("ok", False), "step": step, "run_dir": str(run_dir), "shot": record["shot"], "state": digest}, ensure_ascii=False))
    return 0 if shot.get("ok") else 1


if __name__ == "__main__":
    sys.exit(main())
