#nullable enable
using System;
using System.Collections.Generic;
using System.Linq;
using System.Security.Cryptography;
using System.Text;

namespace SepCore.Map.Bake;

/// <summary>一个点位标记的烘焙输入（世界坐标）。</summary>
public sealed record MarkerInput(
    string Source,
    MapMarkerKind Kind,
    double X,
    double Y,
    int ConfigId = 0,
    bool Elite = false,
    bool Boss = false,
    int Slot = 0,
    int ZoneMinX = 0,
    int ZoneMinY = 0,
    int ZoneMaxX = 0,
    int ZoneMaxY = 0);

/// <summary>门插槽烘焙输入：Godot 格坐标矩形（列 j、行 i）。</summary>
public sealed record DoorInput(string Source, DoorDirection Direction, int Col, int Row, int Cols, int Rows);

/// <summary>单个房间的烘焙输入（与 Godot 解耦）。</summary>
public sealed class RoomInput
{
    public required string Source { get; init; }
    public required int Id { get; init; }
    public required string Name { get; init; }
    public required string DisplayName { get; init; }
    public required int Role { get; init; }

    /// <summary>[行 i, 列 j] = Walls 层该格 solid=true。尺寸为 Height × Width（偶数，Width &gt;= 14、Height &gt;= 12）。</summary>
    public required bool[,] Solid { get; init; }

    /// <summary>Walls 层在房间范围外仍有 solid 格（编辑失误）时由适配层填入。</summary>
    public List<string> ExtraErrors { get; } = new();

    public List<DoorInput> Doors { get; } = new();
    public List<MarkerInput> Markers { get; } = new();
}

/// <summary>
/// 房间布局烘焙器（契约 Docs/room-layout-bake.md §3 / §4 / §7）。纯 C#：
/// 输入 <see cref="RoomInput"/> 列表 → 校验 → 产出与 Python bootstrap 字节兼容的 JSON 文本。
/// </summary>
public static class RoomLayoutBaker
{
    public const int SchemaVersion = 1;
    public const int MinRoomCount = 8;
    private static readonly char[] DoorChars = { 'N', 'S', 'E', 'W' };

    public sealed class Result
    {
        public List<string> Errors { get; } = new();
        public string? Text { get; set; }
        public string? LayoutHash { get; set; }
        public bool Ok => Errors.Count == 0 && Text != null;
    }

    /// <summary>烘焙全部房间。任一校验失败 → <see cref="Result.Errors"/> 非空且不产出文本。</summary>
    public static Result Bake(IReadOnlyList<RoomInput> inputs, double playerRadius, string sourceHash)
    {
        var result = new Result();
        var rooms = new List<(int Id, JsonObj Json)>();

        // §7.7 数量 >= 8，id 唯一且连续覆盖 1..N，且 8 种 RoomRole (0..7) 各自至少出现 1 次
        if (inputs.Count < MinRoomCount)
            result.Errors.Add($"房间数量 {inputs.Count} 不足（至少需要 {MinRoomCount} 个以覆盖全部 8 种 RoomRole）");

        var ids = inputs.Select(r => r.Id).ToList();
        foreach (var dup in ids.GroupBy(x => x).Where(g => g.Count() > 1))
            result.Errors.Add($"房间 id {dup.Key} 重复：{string.Join(", ", inputs.Where(r => r.Id == dup.Key).Select(r => r.Source))}");
        for (var id = 1; id <= inputs.Count; id++)
        {
            if (!ids.Contains(id))
                result.Errors.Add($"缺少房间 id {id}（需连续覆盖 1..{inputs.Count}）");
        }
        foreach (var r in inputs.Where(r => r.Id < 1 || r.Id > inputs.Count))
            result.Errors.Add($"{r.Source}: 房间 id {r.Id} 超出 1..{inputs.Count}");

        var presentRoles = inputs.Select(r => r.Role).ToHashSet();
        for (var roleValue = 0; roleValue <= 7; roleValue++)
        {
            if (!presentRoles.Contains(roleValue))
                result.Errors.Add($"缺少必需房间角色 {(RoomRole)roleValue}（role={roleValue}）");
        }

        foreach (var input in inputs.OrderBy(r => r.Id))
        {
            var errors = new List<string>();
            var json = BakeRoom(input, playerRadius, errors);
            foreach (var e in errors)
                result.Errors.Add($"{input.Source} (id {input.Id}): {e}");
            if (json != null)
                rooms.Add((input.Id, json));
        }

        if (result.Errors.Count > 0)
            return result;

        var roomsArr = new JsonArr(rooms.Select(r => (JsonNode)r.Json));
        var layoutHash = "sha256:" + Sha256Hex(Encoding.UTF8.GetBytes(roomsArr.WriteCompact()));
        var doc = new JsonObj()
            .Add("schema_version", JsonNode.Int(SchemaVersion))
            .Add("tile_size_pixels", JsonNode.Int(RoomGrid.TilePixels))
            .Add("layout_hash", JsonNode.Str(layoutHash))
            .Add("source_hash", JsonNode.Str(sourceHash))
            .Add("rooms", roomsArr);
        result.LayoutHash = layoutHash;
        result.Text = doc.WriteIndented() + "\n";
        return result;
    }

    public static string Sha256Hex(byte[] data) => Convert.ToHexString(SHA256.HashData(data)).ToLowerInvariant();

    /// <summary>
    /// 烘焙输入指纹：按路径排序，逐个拼接 <c>path\n sha256(内容, CRLF→LF)\n</c> 后再取 sha256。
    /// </summary>
    public static string ComputeSourceHash(IEnumerable<(string Path, byte[] Bytes)> files)
    {
        var sb = new StringBuilder();
        foreach (var (path, bytes) in files.OrderBy(f => f.Path, StringComparer.Ordinal))
            sb.Append(path).Append('\n').Append(Sha256Hex(NormalizeNewlines(bytes))).Append('\n');
        return "sha256:" + Sha256Hex(Encoding.UTF8.GetBytes(sb.ToString()));
    }

    private static byte[] NormalizeNewlines(byte[] bytes)
    {
        var list = new List<byte>(bytes.Length);
        for (var i = 0; i < bytes.Length; i++)
        {
            if (bytes[i] == (byte)'\r' && i + 1 < bytes.Length && bytes[i + 1] == (byte)'\n')
                continue;
            list.Add(bytes[i]);
        }
        return list.ToArray();
    }

    // ---------------------------------------------------------------- per room

    private static JsonObj? BakeRoom(RoomInput input, double radius, List<string> errors)
    {
        var h = input.Solid.GetLength(0);
        var w = input.Solid.GetLength(1);
        errors.AddRange(input.ExtraErrors);
        if (w < RoomGrid.MinWidth || h < RoomGrid.MinHeight || w % 2 != 0 || h % 2 != 0)
        {
            errors.Add($"solid 尺寸 {w}×{h} 无效（须为偶数且至少 {RoomGrid.MinWidth}×{RoomGrid.MinHeight}）");
            return null;
        }
        if (input.Role < 0 || input.Role > 7)
            errors.Add($"role {input.Role} 超出 0..7");
        if (string.IsNullOrWhiteSpace(input.Name))
            errors.Add("RoomName 为空");
        if (string.IsNullOrWhiteSpace(input.DisplayName))
            errors.Add("DisplayName 为空");

        // grid[k][x]，k = Godot 行（自上而下）
        var grid = new char[h, w];
        for (var k = 0; k < h; k++)
        for (var x = 0; x < w; x++)
            grid[k, x] = input.Solid[k, x] ? '#' : '.';

        // 门洞
        var doorsByDir = new Dictionary<DoorDirection, DoorInput>();
        foreach (var d in input.Doors)
        {
            if (!doorsByDir.TryAdd(d.Direction, d))
            {
                errors.Add($"门 {d.Direction} 重复（{d.Source}）");
                continue;
            }
            var ch = d.Direction.ToString()[0];
            for (var k = d.Row; k < d.Row + d.Rows; k++)
            for (var x = d.Col; x < d.Col + d.Cols; x++)
            {
                if (k < 0 || k >= h || x < 0 || x >= w)
                {
                    errors.Add($"门 {d.Direction} 格 (col {x}, row {k}) 超出房间");
                    continue;
                }
                if (grid[k, x] != '.')
                {
                    errors.Add($"门 {d.Direction} 格 (col {x}, row {k}) 在 Walls 层是 solid（门洞格必须留空）");
                    continue;
                }
                grid[k, x] = ch;
            }
        }
        foreach (var dir in new[] { DoorDirection.N, DoorDirection.S, DoorDirection.E, DoorDirection.W })
        {
            if (!doorsByDir.ContainsKey(dir))
                errors.Add($"缺少门 {dir}（DoorSocket）");
        }
        ValidateDoorPositions(grid, w, h, errors);
        ValidateOuterRing(grid, w, h, errors);

        // 点位分组
        var entries = new Dictionary<string, List<MarkerInput>>
        {
            ["start"] = new(), ["N"] = new(), ["S"] = new(), ["E"] = new(), ["W"] = new(),
        };
        var enemies = new List<MarkerInput>();
        var pickups = new List<MarkerInput>();
        var shops = new List<MarkerInput>();
        var ores = new List<MarkerInput>();
        var portals = new List<MarkerInput>();
        var chests = new List<MarkerInput>();
        foreach (var m in input.Markers)
        {
            switch (m.Kind)
            {
                case MapMarkerKind.EntryStart: entries["start"].Add(m); break;
                case MapMarkerKind.EntryN: entries["N"].Add(m); break;
                case MapMarkerKind.EntryS: entries["S"].Add(m); break;
                case MapMarkerKind.EntryE: entries["E"].Add(m); break;
                case MapMarkerKind.EntryW: entries["W"].Add(m); break;
                case MapMarkerKind.Enemy: enemies.Add(m); break;
                case MapMarkerKind.Pickup: pickups.Add(m); break;
                case MapMarkerKind.ShopStand: shops.Add(m); break;
                case MapMarkerKind.Ore: ores.Add(m); break;
                case MapMarkerKind.PortalZone: portals.Add(m); break;
                case MapMarkerKind.RewardChest: chests.Add(m); break;
                default: errors.Add($"{m.Source}: 未知点位种类 {m.Kind}"); break;
            }
        }
        shops = shops.OrderBy(s => s.Slot).ToList();
        foreach (var dup in shops.GroupBy(s => s.Slot).Where(g => g.Count() > 1))
            errors.Add($"ShopStand Slot {dup.Key} 重复");

        // §7.1 / §7.3 点位吸附与离墙距离
        foreach (var m in input.Markers.Where(m => m.Kind != MapMarkerKind.PortalZone))
            ValidatePoint(grid, w, h, m, radius, errors);
        if (portals.Count > 1)
            errors.Add($"PortalZone 最多 1 个（实际 {portals.Count}）");
        foreach (var p in portals)
            ValidateZone(grid, w, h, p, errors);
        if (chests.Count > 1)
            errors.Add($"RewardChest 最多 1 个（实际 {chests.Count}）");

        // 门 JSON（需在 §7.4 之前得到 trigger）
        var doorsJson = new JsonObj();
        var triggers = new List<(char Dir, int[] Rect)>();
        foreach (var ch in DoorChars)
        {
            var cells = new List<(int X, int Y)>();
            for (var k = 0; k < h; k++)
            for (var x = 0; x < w; x++)
            {
                if (grid[k, x] == ch)
                    cells.Add((x, RoomGrid.WorldYOfRow(k, h)));
            }
            cells.Sort((a, b) => a.X != b.X ? a.X.CompareTo(b.X) : a.Y.CompareTo(b.Y));
            if (cells.Count == 0)
            {
                doorsJson.Add(ch.ToString(), new JsonObj()
                    .Add("cells", new JsonArr()).Add("blockers", new JsonArr()).Add("trigger", JsonNode.Null));
                continue;
            }
            var trigger = new[]
            {
                cells.Min(c => c.X), cells.Min(c => c.Y), cells.Max(c => c.X) + 1, cells.Max(c => c.Y) + 1,
            };
            triggers.Add((ch, trigger));
            doorsJson.Add(ch.ToString(), new JsonObj()
                .Add("cells", new JsonArr(cells.Select(c => (JsonNode)IntPair(c.X, c.Y))))
                .Add("blockers", RectsJson(GreedyMerge(grid, ch)))
                .Add("trigger", IntArr(trigger)));
        }

        // §7.4 entry_spawns 五组各 4 个，且不在任何 trigger 内
        foreach (var (key, list) in entries)
        {
            if (list.Count != 4)
                errors.Add($"entry_spawns.{key} 需要恰好 4 个（实际 {list.Count}）");
            foreach (var m in list)
            {
                foreach (var (dir, t) in triggers)
                {
                    if (m.X >= t[0] && m.X <= t[2] && m.Y >= t[1] && m.Y <= t[3])
                        errors.Add($"{m.Source}: 入口点 ({m.X}, {m.Y}) 落在门 {dir} 的 trigger 内");
                }
            }
        }

        // §7.5 洪水填充可达性
        ValidateReachability(grid, w, h, entries.Values.SelectMany(v => v).ToList(),
            enemies.Concat(pickups).Concat(shops).Concat(ores).Concat(chests).ToList(), portals, errors);

        // §7.6 角色必需点位 + P1-3（0 怪房禁敌、ConfigId > 0）
        var role = (RoomRole)input.Role;
        switch (role)
        {
            case RoomRole.Start or RoomRole.Supply or RoomRole.Shop or RoomRole.Ore or RoomRole.Portal:
                if (enemies.Count > 0)
                    errors.Add($"{role} 房间禁止放置 Enemy 点位（实际 {enemies.Count}）");
                if (role == RoomRole.Shop && shops.Count != 3)
                    errors.Add($"Shop 房间需要 3 个 ShopStand（实际 {shops.Count}）");
                else if (role == RoomRole.Ore && ores.Count < 1)
                    errors.Add("Ore 房间至少需要 1 个 Ore");
                else if (role == RoomRole.Portal && portals.Count != 1)
                    errors.Add("Portal 房间必须有 1 个 PortalZone");
                break;
            case RoomRole.Boss when enemies.Count(e => e.Boss) != 1:
                errors.Add($"Boss 房间需要恰好 1 个 boss Enemy（实际 {enemies.Count(e => e.Boss)}）");
                break;
            case RoomRole.Normal or RoomRole.Elite when enemies.Count < 1:
                errors.Add($"{role} 房间至少需要 1 个 Enemy");
                break;
        }
        foreach (var e in enemies)
        {
            if (!e.Boss && e.ConfigId <= 0)
                errors.Add($"{e.Source}: 非 Boss Enemy 的 ConfigId 必须 > 0（实际 {e.ConfigId}）");
            else if (e.Boss && e.ConfigId < 0)
                errors.Add($"{e.Source}: Boss Enemy 的 ConfigId 不能为负（实际 {e.ConfigId}）");
        }
        foreach (var p in pickups)
        {
            if (p.ConfigId <= 0)
                errors.Add($"{p.Source}: Pickup 的 ConfigId 必须 > 0（实际 {p.ConfigId}）");
        }
        foreach (var o in ores)
        {
            if (o.ConfigId <= 0)
                errors.Add($"{o.Source}: Ore 的 ConfigId 必须 > 0（实际 {o.ConfigId}）");
        }

        if (errors.Count > 0)
            return null;

        var solidRows = new JsonArr();
        for (var k = 0; k < h; k++)
        {
            var sb = new StringBuilder(w);
            for (var x = 0; x < w; x++)
                sb.Append(grid[k, x]);
            solidRows.Add(JsonNode.Str(sb.ToString()));
        }

        var entryJson = new JsonObj();
        foreach (var key in new[] { "start", "N", "S", "E", "W" })
            entryJson.Add(key, new JsonArr(entries[key].Select(m => (JsonNode)Point(m))));

        var portal = portals.FirstOrDefault();
        var chest = chests.FirstOrDefault();
        return new JsonObj()
            .Add("id", JsonNode.Int(input.Id))
            .Add("name", JsonNode.Str(input.Name))
            .Add("display_name", JsonNode.Str(input.DisplayName))
            .Add("role", JsonNode.Int(input.Role))
            .Add("width", JsonNode.Int(w))
            .Add("height", JsonNode.Int(h))
            .Add("solid", solidRows)
            .Add("walls", RectsJson(GreedyMerge(grid, '#')))
            .Add("doors", doorsJson)
            .Add("entry_spawns", entryJson)
            .Add("enemies", new JsonArr(enemies.Select(e => (JsonNode)new JsonObj()
                .Add("pos", Point(e))
                .Add("config_id", JsonNode.Int(e.ConfigId))
                .Add("elite", JsonNode.Bool(e.Elite))
                .Add("boss", JsonNode.Bool(e.Boss)))))
            .Add("pickups", new JsonArr(pickups.Select(p => (JsonNode)new JsonObj()
                .Add("pos", Point(p)).Add("config_id", JsonNode.Int(p.ConfigId)))))
            .Add("shop_stands", new JsonArr(shops.Select(s => (JsonNode)Point(s))))
            .Add("ores", new JsonArr(ores.Select(o => (JsonNode)new JsonObj()
                .Add("pos", Point(o)).Add("config_id", JsonNode.Int(o.ConfigId)))))
            .Add("portal_zone", portal == null
                ? JsonNode.Null
                : IntArr(new[] { portal.ZoneMinX, portal.ZoneMinY, portal.ZoneMaxX, portal.ZoneMaxY }))
            .Add("reward_chest", chest == null ? JsonNode.Null : Point(chest));
    }

    /// <summary>
    /// 契约 §3.2 贪心合并：Godot 行序自上而下、列序自左向右扫描未使用的目标格；
    /// 先向右取最长段宽 w，再逐行向下扩展；输出世界矩形 [x, H-(k+h), x+w, H-k]。
    /// </summary>
    public static List<int[]> GreedyMerge(char[,] grid, char target)
    {
        var h = grid.GetLength(0);
        var w = grid.GetLength(1);
        var used = new bool[h, w];
        var output = new List<int[]>();
        for (var k = 0; k < h; k++)
        for (var x = 0; x < w; x++)
        {
            if (grid[k, x] != target || used[k, x])
                continue;
            var rw = 0;
            while (x + rw < w && grid[k, x + rw] == target && !used[k, x + rw])
                rw++;
            var rh = 1;
            while (k + rh < h && RowFree(grid, used, k + rh, x, rw, target))
                rh++;
            for (var kk = k; kk < k + rh; kk++)
            for (var i = 0; i < rw; i++)
                used[kk, x + i] = true;
            output.Add(new[] { x, h - (k + rh), x + rw, h - k });
        }
        return output;
    }

    private static bool RowFree(char[,] grid, bool[,] used, int k, int x, int rw, char target)
    {
        for (var i = 0; i < rw; i++)
        {
            if (grid[k, x + i] != target || used[k, x + i])
                return false;
        }
        return true;
    }

    // ---------------------------------------------------------------- validations

    /// <summary>§4 / §7.2：门洞位于外墙圈居中位置、宽 2；若墙圈加厚须从内侧贯通到边界。</summary>
    private static void ValidateDoorPositions(char[,] grid, int w, int h, List<string> errors)
    {
        var nsMin = RoomGrid.DoorSpanMinNS(w);
        var ewMin = RoomGrid.DoorSpanMinEW(h);
        foreach (var ch in DoorChars)
        {
            var cells = new List<(int K, int X)>();
            for (var k = 0; k < h; k++)
            for (var x = 0; x < w; x++)
            {
                if (grid[k, x] == ch)
                    cells.Add((k, x));
            }
            if (cells.Count == 0)
                continue;
            int minK = cells.Min(c => c.K), maxK = cells.Max(c => c.K);
            int minX = cells.Min(c => c.X), maxX = cells.Max(c => c.X);
            var isRect = cells.Count == (maxK - minK + 1) * (maxX - minX + 1);
            bool ok;
            switch (ch)
            {
                case 'N':
                    ok = minK == 0 && minX == nsMin && maxX == nsMin + RoomGrid.DoorWidth - 1;
                    break;
                case 'S':
                    ok = maxK == h - 1 && minX == nsMin && maxX == nsMin + RoomGrid.DoorWidth - 1;
                    break;
                case 'E':
                    ok = maxX == w - 1 && RoomGrid.WorldYOfRow(maxK, h) == ewMin
                         && RoomGrid.WorldYOfRow(minK, h) == ewMin + RoomGrid.DoorWidth - 1;
                    break;
                default:
                    ok = minX == 0 && RoomGrid.WorldYOfRow(maxK, h) == ewMin
                         && RoomGrid.WorldYOfRow(minK, h) == ewMin + RoomGrid.DoorWidth - 1;
                    break;
            }
            if (!ok || !isRect)
            {
                errors.Add($"门 {ch} 位置不符合契约 §4（N/S 占 x∈[{nsMin},{nsMin + RoomGrid.DoorWidth})，E/W 占 y∈[{ewMin},{ewMin + RoomGrid.DoorWidth})，宽 2，贴房间边界）");
                continue;
            }
            // 贯通：门洞内侧相邻格必须可走
            var inner = ch switch
            {
                'N' => Enumerable.Range(minX, maxX - minX + 1).Select(x => (maxK + 1, x)),
                'S' => Enumerable.Range(minX, maxX - minX + 1).Select(x => (minK - 1, x)),
                'E' => Enumerable.Range(minK, maxK - minK + 1).Select(k => (k, minX - 1)),
                _ => Enumerable.Range(minK, maxK - minK + 1).Select(k => (k, maxX + 1)),
            };
            foreach (var (k, x) in inner)
            {
                if (k < 0 || k >= h || x < 0 || x >= w || grid[k, x] != '.')
                    errors.Add($"门 {ch} 没有贯通到房间内侧（col {x}, row {k} 不是地面）");
            }
            // 门洞两侧（沿墙方向）必须是墙
            var sides = ch is 'N' or 'S'
                ? Enumerable.Range(minK, maxK - minK + 1).SelectMany(k => new[] { (k, minX - 1), (k, maxX + 1) })
                : Enumerable.Range(minX, maxX - minX + 1).SelectMany(x => new[] { (minK - 1, x), (maxK + 1, x) });
            foreach (var (k, x) in sides)
            {
                if (k < 0 || k >= h || x < 0 || x >= w || grid[k, x] != '#')
                    errors.Add($"门 {ch} 宽度超过 2 格（col {x}, row {k} 应为墙）");
            }
        }
    }

    /// <summary>§7.1：外圈除门洞外全为 '#'。</summary>
    private static void ValidateOuterRing(char[,] grid, int w, int h, List<string> errors)
    {
        var bad = new List<string>();
        for (var k = 0; k < h; k++)
        for (var x = 0; x < w; x++)
        {
            if (k != 0 && k != h - 1 && x != 0 && x != w - 1)
                continue;
            if (grid[k, x] == '.')
                bad.Add($"(col {x}, row {k})");
        }
        if (bad.Count > 0)
            errors.Add($"外圈存在非墙非门洞格：{string.Join(" ", bad.Take(8))}{(bad.Count > 8 ? " …" : "")}");
    }

    private static bool IsQuarter(double v) => Math.Abs(v * 4 - Math.Round(v * 4)) < 1e-6;

    private static void ValidatePoint(char[,] grid, int w, int h, MarkerInput m, double radius, List<string> errors)
    {
        if (!IsQuarter(m.X) || !IsQuarter(m.Y))
        {
            errors.Add($"{m.Source}: 点 ({m.X}, {m.Y}) 未吸附到 0.25 tile（8 px）");
            return;
        }
        if (m.X <= 0 || m.Y <= 0 || m.X >= w || m.Y >= h)
        {
            errors.Add($"{m.Source}: 点 ({m.X}, {m.Y}) 超出房间");
            return;
        }
        // 与所有非地面格（墙 / 门洞）的距离 ≥ 半径（且不在格内）
        var minDist = double.MaxValue;
        for (var k = 0; k < h; k++)
        for (var x = 0; x < w; x++)
        {
            if (grid[k, x] == '.')
                continue;
            var y = RoomGrid.WorldYOfRow(k, h);
            var dx = Math.Max(Math.Max(x - m.X, 0), m.X - (x + 1));
            var dy = Math.Max(Math.Max(y - m.Y, 0), m.Y - (y + 1));
            var inside = m.X > x && m.X < x + 1 && m.Y > y && m.Y < y + 1;
            var d = inside ? -1 : Math.Sqrt(dx * dx + dy * dy);
            minDist = Math.Min(minDist, d);
        }
        if (minDist < 0)
            errors.Add($"{m.Source}: 点 ({m.X}, {m.Y}) 落在墙 / 门洞格内");
        else if (minDist < radius - 1e-9)
            errors.Add($"{m.Source}: 点 ({m.X}, {m.Y}) 离墙 {minDist:0.###} < 玩家碰撞半径 {radius}");
    }

    private static void ValidateZone(char[,] grid, int w, int h, MarkerInput m, List<string> errors)
    {
        if (m.ZoneMinX < 0 || m.ZoneMinY < 0 || m.ZoneMaxX > w || m.ZoneMaxY > h
            || m.ZoneMaxX <= m.ZoneMinX || m.ZoneMaxY <= m.ZoneMinY)
        {
            errors.Add($"{m.Source}: PortalZone [{m.ZoneMinX},{m.ZoneMinY},{m.ZoneMaxX},{m.ZoneMaxY}] 无效或超出房间");
            return;
        }
        for (var y = m.ZoneMinY; y < m.ZoneMaxY; y++)
        for (var x = m.ZoneMinX; x < m.ZoneMaxX; x++)
        {
            if (grid[h - 1 - y, x] != '.')
            {
                errors.Add($"{m.Source}: PortalZone 覆盖了非地面格 [{x},{y}]");
                return;
            }
        }
    }

    /// <summary>§7.5：从任一入口出生点洪水填充（门洞视为可走），须到达全部其余入口点、门洞与目标点。</summary>
    private static void ValidateReachability(char[,] grid, int w, int h, List<MarkerInput> starts, List<MarkerInput> targets,
        List<MarkerInput> zones, List<string> errors)
    {
        if (starts.Count == 0)
            return;
        var seen = new bool[h, w];
        var queue = new Queue<(int K, int X)>();
        foreach (var s in starts)
        {
            var (k, x) = CellOf(s.X, s.Y, h);
            if (k < 0 || k >= h || x < 0 || x >= w || grid[k, x] == '#')
                continue;
            seen[k, x] = true;
            queue.Enqueue((k, x));
            break;
        }
        if (queue.Count == 0)
            return;
        while (queue.Count > 0)
        {
            var (k, x) = queue.Dequeue();
            foreach (var (dk, dx) in new[] { (1, 0), (-1, 0), (0, 1), (0, -1) })
            {
                int nk = k + dk, nx = x + dx;
                if (nk < 0 || nk >= h || nx < 0 || nx >= w || seen[nk, nx] || grid[nk, nx] == '#')
                    continue;
                seen[nk, nx] = true;
                queue.Enqueue((nk, nx));
            }
        }
        foreach (var s in starts)
        {
            var (k, x) = CellOf(s.X, s.Y, h);
            if (k >= 0 && k < h && x >= 0 && x < w && !seen[k, x])
                errors.Add($"{s.Source}: 入口点 ({s.X}, {s.Y}) 与其它入口点不连通");
        }
        for (var k = 0; k < h; k++)
        for (var x = 0; x < w; x++)
        {
            if (grid[k, x] is 'N' or 'S' or 'E' or 'W' && !seen[k, x])
                errors.Add($"门洞格 (col {x}, row {k}) 从入口出生点不可达");
        }
        foreach (var t in targets)
        {
            var (k, x) = CellOf(t.X, t.Y, h);
            if (k >= 0 && k < h && x >= 0 && x < w && !seen[k, x])
                errors.Add($"{t.Source}: 点 ({t.X}, {t.Y}) 从入口出生点不可达");
        }
        foreach (var z in zones)
        {
            if (z.ZoneMinX >= 0 && z.ZoneMinY >= 0 && z.ZoneMaxY <= h && z.ZoneMinX < w
                && !seen[h - 1 - z.ZoneMinY, z.ZoneMinX])
                errors.Add($"{z.Source}: PortalZone 从入口出生点不可达");
        }
    }

    /// <summary>世界点 → 所在 Godot 格（行 k，列 x）。</summary>
    private static (int K, int X) CellOf(double wx, double wy, int h)
    {
        var x = (int)Math.Floor(wx);
        var y = (int)Math.Floor(wy);
        return (h - 1 - y, x);
    }

    // ---------------------------------------------------------------- json helpers

    private static JsonArr IntPair(int a, int b) => new JsonArr().Add(JsonNode.Int(a)).Add(JsonNode.Int(b));

    private static JsonArr IntArr(IEnumerable<int> v) => new(v.Select(x => (JsonNode)JsonNode.Int(x)));

    private static JsonArr RectsJson(IEnumerable<int[]> rects) => new(rects.Select(r => (JsonNode)IntArr(r)));

    private static JsonArr Point(MarkerInput m) => new JsonArr().Add(JsonNode.Float(m.X)).Add(JsonNode.Float(m.Y));
}
