#nullable enable
using System;
using System.Collections.Generic;
using System.Linq;
using System.Text;
using SepCore.Battle;
using SepCore.Map;
using SepCore.Map.Bake;
using Xunit;

namespace SepCore.Tests;

/// <summary>
/// 纯 C# 房间布局烘焙器（<see cref="RoomLayoutBaker"/> / <see cref="JsonNode"/>）单元测试：
/// 覆盖 GreedyMerge 确定性、§7 全部校验失败分支、ComputeSourceHash CRLF 规范化与 JSON 序列化。
/// </summary>
public sealed class RoomLayoutBakerTests
{
    private const double PlayerRadius = 0.15625;

    // ---------------------------------------------------------------- GreedyMerge

    [Fact]
    public void GreedyMerge_DeterministicScanOrder_AndExactRectDecomposition()
    {
        // 4 rows × 5 cols (Godot row 0 = world y=3, row 3 = world y=0)
        var grid = ParseGrid(new[]
        {
            "###..",
            "#....",
            "##.##",
            "...##",
        });

        var rects = RoomLayoutBaker.GreedyMerge(grid, '#');
        Assert.Equal(4, rects.Count);
        // Row 0 col 0..2 (w=3, h=1) -> world [0, 3, 3, 4]
        Assert.Equal(new[] { 0, 3, 3, 4 }, rects[0]);
        // Row 1 col 0..0 (w=1, extends to row 2 -> h=2) -> world [0, 1, 1, 3]
        Assert.Equal(new[] { 0, 1, 1, 3 }, rects[1]);
        // Row 2 col 1..1 (w=1, h=1) -> world [1, 1, 2, 2]
        Assert.Equal(new[] { 1, 1, 2, 2 }, rects[2]);
        // Row 2 col 3..4 (w=2, extends to row 3 -> h=2) -> world [3, 0, 5, 2]
        Assert.Equal(new[] { 3, 0, 5, 2 }, rects[3]);
    }

    // ---------------------------------------------------------------- ComputeSourceHash

    [Fact]
    public void ComputeSourceHash_NormalizesCrlfAndIgnoresInputOrdering()
    {
        var lfA = Encoding.UTF8.GetBytes("line1\nline2\n");
        var crlfA = Encoding.UTF8.GetBytes("line1\r\nline2\r\n");
        var b = Encoding.UTF8.GetBytes("second\n");

        var h1 = RoomLayoutBaker.ComputeSourceHash(new[] { ("b.tscn", b), ("a.tscn", lfA) });
        var h2 = RoomLayoutBaker.ComputeSourceHash(new[] { ("a.tscn", crlfA), ("b.tscn", b) });
        var hDifferent = RoomLayoutBaker.ComputeSourceHash(new[] { ("a.tscn", lfA), ("b.tscn", Encoding.UTF8.GetBytes("changed\n")) });

        Assert.StartsWith("sha256:", h1, StringComparison.Ordinal);
        Assert.Equal(h1, h2);
        Assert.NotEqual(h1, hDifferent);
    }

    // ---------------------------------------------------------------- JsonNode

    [Fact]
    public void JsonNode_CompactAndIndentedOutput_MatchPythonDumpsContract()
    {
        var obj = new JsonObj()
            .Add("int", JsonNode.Int(42))
            .Add("whole_float", JsonNode.Float(4.0))
            .Add("frac_float", JsonNode.Float(14.25))
            .Add("flag", JsonNode.Bool(true))
            .Add("nil", JsonNode.Null)
            .Add("str", JsonNode.Str("a\"b\\c\n中"))
            .Add("empty_arr", new JsonArr())
            .Add("empty_obj", new JsonObj())
            .Add("nums", new JsonArr().Add(JsonNode.Int(1)).Add(JsonNode.Int(2)));

        Assert.Equal(
            "{\"int\":42,\"whole_float\":4.0,\"frac_float\":14.25,\"flag\":true,\"nil\":null,\"str\":\"a\\\"b\\\\c\\n中\",\"empty_arr\":[],\"empty_obj\":{},\"nums\":[1,2]}",
            obj.WriteCompact());

        var indented = obj.WriteIndented();
        Assert.Contains("\n  \"whole_float\": 4.0,\n", indented);
        Assert.Contains("\n  \"empty_arr\": [],\n", indented);
        Assert.Contains("\n  \"empty_obj\": {},\n", indented);
        Assert.Contains("\n  \"nums\": [\n    1,\n    2\n  ]\n", indented);

        Assert.Throws<InvalidOperationException>(() => JsonNode.Float(double.NaN).WriteCompact());
        Assert.Throws<InvalidOperationException>(() => JsonNode.Float(double.PositiveInfinity).WriteCompact());
    }

    // ---------------------------------------------------------------- Bake happy path

    [Fact]
    public void Bake_TwelveValidRooms_SucceedsAndRoundTripsThroughRoomLayoutCatalog()
    {
        var inputs = BuildValidTwelveRooms();
        var result = RoomLayoutBaker.Bake(inputs, PlayerRadius, "sha256:testsource");

        Assert.True(result.Ok, string.Join("\n", result.Errors));
        Assert.NotNull(result.Text);
        Assert.StartsWith("sha256:", result.LayoutHash, StringComparison.Ordinal);

        var parsed = RoomLayoutCatalog.Parse(result.Text!);
        Assert.Equal(result.LayoutHash, parsed.LayoutHash);
        Assert.Equal("sha256:testsource", parsed.SourceHash);
        Assert.Equal(12, parsed.Rooms.Count);
    }

    // ---------------------------------------------------------------- §7.1 Coordinate snap / solid size / outer ring

    [Fact]
    public void Bake_RejectsUnsnappedMarker_WrongSolidDimensions_AndOuterRingGap()
    {
        // Unsnapped marker (not 0.25 multiple)
        var rooms1 = BuildValidTwelveRooms();
        rooms1[1].Markers.Add(new MarkerInput("EnemyBadSnap", MapMarkerKind.Enemy, 15.1, 10.0, ConfigId: 1));
        var r1 = RoomLayoutBaker.Bake(rooms1, PlayerRadius, "sha256:s");
        Assert.False(r1.Ok);
        Assert.Contains(r1.Errors, e => e.Contains("0.25", StringComparison.Ordinal));

        // Wrong solid dimensions (too small)
        var rooms2 = BuildValidTwelveRooms();
        rooms2[0] = new RoomInput
        {
            Source = "Room_001.tscn",
            Id = 1,
            Name = "BadSize",
            DisplayName = "坏尺寸",
            Role = (int)RoomRole.Start,
            Solid = new bool[10, 10],
        };
        var r2 = RoomLayoutBaker.Bake(rooms2, PlayerRadius, "sha256:s");
        Assert.False(r2.Ok);
        Assert.Contains(r2.Errors, e => e.Contains("solid 尺寸", StringComparison.Ordinal));

        // Outer ring gap (non-door cell on outer boundary left open)
        var rooms3 = BuildValidTwelveRooms();
        rooms3[0].Solid[0, 5] = false;
        var r3 = RoomLayoutBaker.Bake(rooms3, PlayerRadius, "sha256:s");
        Assert.False(r3.Ok);
        Assert.Contains(r3.Errors, e => e.Contains("外圈", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- §7.2 Door position / width / overlap

    [Fact]
    public void Bake_RejectsBadDoorPosition_MissingDoor_AndSolidOverlapInDoorway()
    {
        // Wrong door span (shifted off x∈[14,16))
        var rooms1 = BuildValidTwelveRooms();
        rooms1[0].Solid[0, 14] = true;
        rooms1[0].Solid[0, 15] = true;
        rooms1[0].Solid[0, 10] = false;
        rooms1[0].Solid[0, 11] = false;
        rooms1[0].Doors.RemoveAll(d => d.Direction == DoorDirection.N);
        rooms1[0].Doors.Add(new DoorInput("DoorN", DoorDirection.N, 10, 0, 2, 1));
        var r1 = RoomLayoutBaker.Bake(rooms1, PlayerRadius, "sha256:s");
        Assert.False(r1.Ok);
        Assert.Contains(r1.Errors, e => e.Contains("契约 §4", StringComparison.Ordinal));

        // Missing door socket
        var rooms2 = BuildValidTwelveRooms();
        rooms2[0].Doors.RemoveAll(d => d.Direction == DoorDirection.W);
        var r2 = RoomLayoutBaker.Bake(rooms2, PlayerRadius, "sha256:s");
        Assert.False(r2.Ok);
        Assert.Contains(r2.Errors, e => e.Contains("缺少门 W", StringComparison.Ordinal));

        // Solid cell inside doorway
        var rooms3 = BuildValidTwelveRooms();
        rooms3[0].Solid[0, 14] = true;
        var r3 = RoomLayoutBaker.Bake(rooms3, PlayerRadius, "sha256:s");
        Assert.False(r3.Ok);
        Assert.Contains(r3.Errors, e => e.Contains("门洞格必须留空", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- §7.3 Marker inside wall / too close to wall

    [Fact]
    public void Bake_RejectsMarkerInsideWall_AndTooCloseToWall()
    {
        var rooms1 = BuildValidTwelveRooms();
        rooms1[1].Solid[5, 5] = true; // world cell [5, 14]
        rooms1[1].Markers.Add(new MarkerInput("InWall", MapMarkerKind.Enemy, 5.5, 14.5, ConfigId: 1));
        var r1 = RoomLayoutBaker.Bake(rooms1, PlayerRadius, "sha256:s");
        Assert.False(r1.Ok);
        Assert.Contains(r1.Errors, e => e.Contains("墙 / 门洞格内", StringComparison.Ordinal));

        // Distance 0.0 < PlayerRadius (on the wall boundary edge x=1.0)
        var rooms2 = BuildValidTwelveRooms();
        rooms2[1].Markers.Add(new MarkerInput("WallHug", MapMarkerKind.Enemy, 1.0, 14.0, ConfigId: 1));
        var r2 = RoomLayoutBaker.Bake(rooms2, PlayerRadius, "sha256:s");
        Assert.False(r2.Ok);
        Assert.Contains(r2.Errors, e => e.Contains("玩家碰撞半径", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- §7.4 Entry spawns count & trigger overlap

    [Fact]
    public void Bake_RejectsWrongEntrySpawnCount_AndEntryInsideTrigger()
    {
        var rooms1 = BuildValidTwelveRooms();
        rooms1[0].Markers.Remove(rooms1[0].Markers.First(m => m.Kind == MapMarkerKind.EntryStart));
        var r1 = RoomLayoutBaker.Bake(rooms1, PlayerRadius, "sha256:s");
        Assert.False(r1.Ok);
        Assert.Contains(r1.Errors, e => e.Contains("entry_spawns.start", StringComparison.Ordinal));

        var rooms2 = BuildValidTwelveRooms();
        var idx = rooms2[0].Markers.FindIndex(m => m.Kind == MapMarkerKind.EntryN);
        rooms2[0].Markers[idx] = new MarkerInput("BadEntryN", MapMarkerKind.EntryN, 15.0, 19.5);
        var r2 = RoomLayoutBaker.Bake(rooms2, PlayerRadius, "sha256:s");
        Assert.False(r2.Ok);
        Assert.Contains(r2.Errors, e => e.Contains("trigger", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- §7.5 Reachability flood fill

    [Fact]
    public void Bake_RejectsUnreachableDoorOrTarget()
    {
        var rooms = BuildValidTwelveRooms();
        // Seal an interior 3×3 wall box around (20, 14) -> Godot row 5, col 20
        for (var r = 4; r <= 6; r++)
        for (var c = 19; c <= 21; c++)
        {
            if (r == 5 && c == 20) continue;
            rooms[1].Solid[r, c] = true;
        }
        rooms[1].Markers.Add(new MarkerInput("TrappedEnemy", MapMarkerKind.Enemy, 20.5, 14.5, ConfigId: 1));
        var result = RoomLayoutBaker.Bake(rooms, PlayerRadius, "sha256:s");
        Assert.False(result.Ok);
        Assert.Contains(result.Errors, e => e.Contains("不可达", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- §7.6 Role required markers

    [Fact]
    public void Bake_RejectsMissingRoleRequiredMarkers()
    {
        // Shop with only 2 stands
        var shopRooms = BuildValidTwelveRooms();
        shopRooms[9].Markers.Remove(shopRooms[9].Markers.First(m => m.Kind == MapMarkerKind.ShopStand));
        Assert.Contains(RoomLayoutBaker.Bake(shopRooms, PlayerRadius, "sha256:s").Errors, e => e.Contains("ShopStand", StringComparison.Ordinal));

        // Ore room with 0 ores
        var oreRooms = BuildValidTwelveRooms();
        oreRooms[10].Markers.RemoveAll(m => m.Kind == MapMarkerKind.Ore);
        Assert.Contains(RoomLayoutBaker.Bake(oreRooms, PlayerRadius, "sha256:s").Errors, e => e.Contains("Ore", StringComparison.Ordinal));

        // Portal room with 0 portal zones
        var portalRooms = BuildValidTwelveRooms();
        portalRooms[11].Markers.RemoveAll(m => m.Kind == MapMarkerKind.PortalZone);
        Assert.Contains(RoomLayoutBaker.Bake(portalRooms, PlayerRadius, "sha256:s").Errors, e => e.Contains("PortalZone", StringComparison.Ordinal));

        // Boss room with 0 boss enemies
        var bossRooms = BuildValidTwelveRooms();
        bossRooms[8].Markers.RemoveAll(m => m.Kind == MapMarkerKind.Enemy);
        Assert.Contains(RoomLayoutBaker.Bake(bossRooms, PlayerRadius, "sha256:s").Errors, e => e.Contains("boss", StringComparison.Ordinal));

        // Normal room with 0 enemies
        var normalRooms = BuildValidTwelveRooms();
        normalRooms[1].Markers.RemoveAll(m => m.Kind == MapMarkerKind.Enemy);
        Assert.Contains(RoomLayoutBaker.Bake(normalRooms, PlayerRadius, "sha256:s").Errors, e => e.Contains("Normal", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- P1-3 Zero-enemy roles & ConfigId > 0

    [Theory]
    [InlineData(0)]  // Start (Room 1)
    [InlineData(5)]  // Supply (Room 6)
    [InlineData(9)]  // Shop (Room 10)
    [InlineData(10)] // Ore (Room 11)
    [InlineData(11)] // Portal (Room 12)
    public void Bake_RejectsEnemyMarkersOnZeroEnemyRoles(int roomIndex)
    {
        var rooms = BuildValidTwelveRooms();
        rooms[roomIndex].Markers.Add(new MarkerInput("GhostEnemy", MapMarkerKind.Enemy, 20.0, 14.0, ConfigId: 1));
        var result = RoomLayoutBaker.Bake(rooms, PlayerRadius, "sha256:s");
        Assert.False(result.Ok);
        Assert.Contains(result.Errors, e => e.Contains("禁止放置 Enemy", StringComparison.Ordinal));
    }

    [Fact]
    public void Bake_RejectsNonPositiveConfigIdForNonBossEnemyPickupAndOre()
    {
        // Non-boss enemy with ConfigId = 0
        var badEnemy = BuildValidTwelveRooms();
        badEnemy[1].Markers.Add(new MarkerInput("BadEnemy", MapMarkerKind.Enemy, 20.0, 14.0, ConfigId: 0));
        var rEnemy = RoomLayoutBaker.Bake(badEnemy, PlayerRadius, "sha256:s");
        Assert.False(rEnemy.Ok);
        Assert.Contains(rEnemy.Errors, e => e.Contains("非 Boss Enemy 的 ConfigId", StringComparison.Ordinal));

        // Pickup with ConfigId = 0
        var badPickup = BuildValidTwelveRooms();
        badPickup[5].Markers.Add(new MarkerInput("BadPickup", MapMarkerKind.Pickup, 12.0, 10.0, ConfigId: 0));
        var rPickup = RoomLayoutBaker.Bake(badPickup, PlayerRadius, "sha256:s");
        Assert.False(rPickup.Ok);
        Assert.Contains(rPickup.Errors, e => e.Contains("Pickup 的 ConfigId", StringComparison.Ordinal));

        // Ore with ConfigId = 0
        var badOre = BuildValidTwelveRooms();
        badOre[10].Markers.Add(new MarkerInput("BadOre", MapMarkerKind.Ore, 18.0, 10.5, ConfigId: 0));
        var rOre = RoomLayoutBaker.Bake(badOre, PlayerRadius, "sha256:s");
        Assert.False(rOre.Ok);
        Assert.Contains(rOre.Errors, e => e.Contains("Ore 的 ConfigId", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- Variable room sizes

    [Theory]
    [InlineData(14, 12)]
    [InlineData(18, 14)]
    [InlineData(20, 14)]
    [InlineData(32, 14)]
    public void Bake_AcceptsVariableEvenRoomSizes_WithCenteredDoors(int width, int height)
    {
        var inputs = BuildValidTwelveRooms();
        inputs[0] = BuildValidRoom(1, RoomRole.Start, width, height);
        inputs[1] = BuildValidRoom(2, RoomRole.Normal, width, height);

        var result = RoomLayoutBaker.Bake(inputs, PlayerRadius, "sha256:var");
        Assert.True(result.Ok, string.Join("\n", result.Errors));

        var catalog = RoomLayoutCatalog.Parse(result.Text!);
        var room1 = catalog.Get(1);
        Assert.Equal(width, room1.Width);
        Assert.Equal(height, room1.Height);
        Assert.Equal(height, room1.Solid.Count);
        Assert.All(room1.Solid, row => Assert.Equal(width, row.Length));

        var nsMin = RoomGrid.DoorSpanMinNS(width);
        var ewMin = RoomGrid.DoorSpanMinEW(height);
        Assert.Equal(new BattleWallAabb(nsMin, height - 1, nsMin + 2, height), room1.GetDoor(RoomDoorDirection.North).Trigger);
        Assert.Equal(new BattleWallAabb(nsMin, 0, nsMin + 2, 1), room1.GetDoor(RoomDoorDirection.South).Trigger);
        Assert.Equal(new BattleWallAabb(width - 1, ewMin, width, ewMin + 2), room1.GetDoor(RoomDoorDirection.East).Trigger);
        Assert.Equal(new BattleWallAabb(0, ewMin, 1, ewMin + 2), room1.GetDoor(RoomDoorDirection.West).Trigger);
    }

    [Theory]
    [InlineData(15, 14)]
    [InlineData(18, 13)]
    [InlineData(12, 12)]
    [InlineData(14, 10)]
    public void Bake_RejectsOddOrTooSmallRoomSizes(int width, int height)
    {
        var inputs = BuildValidTwelveRooms();
        inputs[0] = new RoomInput
        {
            Source = "Room_001.tscn",
            Id = 1,
            Name = "InvalidSize",
            DisplayName = "非法尺寸",
            Role = (int)RoomRole.Start,
            Solid = new bool[height, width],
        };
        var result = RoomLayoutBaker.Bake(inputs, PlayerRadius, "sha256:badsize");
        Assert.False(result.Ok);
        Assert.Contains(result.Errors, e => e.Contains("solid 尺寸", StringComparison.Ordinal));
    }

    [Theory]
    [InlineData(8)]
    [InlineData(14)]
    [InlineData(18)]
    public void Bake_AcceptsDynamicRoomCountCoveringAllRoles(int count)
    {
        var inputs = new List<RoomInput>();
        for (var id = 1; id <= count; id++)
        {
            var role = id <= 8 ? (RoomRole)(id - 1) : RoomRole.Normal;
            var w = id % 3 == 0 ? 18 : (id % 3 == 1 ? 20 : 30);
            var h = id % 2 == 0 ? 14 : 20;
            inputs.Add(BuildValidRoom(id, role, w, h));
        }

        var result = RoomLayoutBaker.Bake(inputs, PlayerRadius, "sha256:dyn");
        Assert.True(result.Ok, string.Join("\n", result.Errors));

        var catalog = RoomLayoutCatalog.Parse(result.Text!);
        Assert.Equal(count, catalog.Rooms.Count);
        for (var i = 0; i < count; i++)
            Assert.Equal((uint)(i + 1), catalog.Rooms[i].Id);
    }

    // ---------------------------------------------------------------- §7.7 Dynamic room ID coverage & roles

    [Fact]
    public void Bake_RejectsMissingDuplicateOutOfRangeIds_TooFewRooms_AndMissingRole()
    {
        // Gap in ids (1..10, 12 -> count 11, missing 11, 12 out of 1..11)
        var gap = BuildValidTwelveRooms();
        gap.RemoveAt(10);
        var rGap = RoomLayoutBaker.Bake(gap, PlayerRadius, "sha256:s");
        Assert.False(rGap.Ok);
        Assert.Contains(rGap.Errors, e => e.Contains("缺少房间 id 11", StringComparison.Ordinal));
        Assert.Contains(rGap.Errors, e => e.Contains("超出 1..11", StringComparison.Ordinal));

        // Fewer than 8 rooms
        var tooFew = BuildValidTwelveRooms().Take(7).ToList();
        var rFew = RoomLayoutBaker.Bake(tooFew, PlayerRadius, "sha256:s");
        Assert.False(rFew.Ok);
        Assert.Contains(rFew.Errors, e => e.Contains("房间数量 7 不足", StringComparison.Ordinal));

        // Duplicate id
        var dup = BuildValidTwelveRooms();
        dup.Add(BuildValidRoom(1, RoomRole.Start));
        var rDup = RoomLayoutBaker.Bake(dup, PlayerRadius, "sha256:s");
        Assert.False(rDup.Ok);
        Assert.Contains(rDup.Errors, e => e.Contains("重复", StringComparison.Ordinal));

        // Out of range id (count = 13, id = 14)
        var outOfRange = BuildValidTwelveRooms();
        outOfRange.Add(BuildValidRoom(14, RoomRole.Normal));
        var rOut = RoomLayoutBaker.Bake(outOfRange, PlayerRadius, "sha256:s");
        Assert.False(rOut.Ok);
        Assert.Contains(rOut.Errors, e => e.Contains("超出 1..13", StringComparison.Ordinal));

        // Missing required role (replace Shop with Normal)
        var missingRole = BuildValidTwelveRooms();
        missingRole[9] = BuildValidRoom(10, RoomRole.Normal);
        var rRole = RoomLayoutBaker.Bake(missingRole, PlayerRadius, "sha256:s");
        Assert.False(rRole.Ok);
        Assert.Contains(rRole.Errors, e => e.Contains("缺少必需房间角色 Shop", StringComparison.Ordinal));
    }

    // ---------------------------------------------------------------- Helpers

    private static char[,] ParseGrid(string[] rows)
    {
        var grid = new char[rows.Length, rows[0].Length];
        for (var r = 0; r < rows.Length; r++)
        for (var c = 0; c < rows[0].Length; c++)
            grid[r, c] = rows[r][c];
        return grid;
    }

    private static List<RoomInput> BuildValidTwelveRooms() => new()
    {
        BuildValidRoom(1, RoomRole.Start),
        BuildValidRoom(2, RoomRole.Normal),
        BuildValidRoom(3, RoomRole.Normal),
        BuildValidRoom(4, RoomRole.Normal),
        BuildValidRoom(5, RoomRole.Normal),
        BuildValidRoom(6, RoomRole.Supply),
        BuildValidRoom(7, RoomRole.Supply),
        BuildValidRoom(8, RoomRole.Elite),
        BuildValidRoom(9, RoomRole.Boss),
        BuildValidRoom(10, RoomRole.Shop),
        BuildValidRoom(11, RoomRole.Ore),
        BuildValidRoom(12, RoomRole.Portal),
    };

    private static RoomInput BuildValidRoom(int id, RoomRole role, int width = RoomGrid.DefaultWidth, int height = RoomGrid.DefaultHeight)
    {
        var nsMin = RoomGrid.DoorSpanMinNS(width);
        var ewMin = RoomGrid.DoorSpanMinEW(height);
        var ewRowMin = height - 1 - (ewMin + RoomGrid.DoorWidth - 1);
        var ewRowMax = height - 1 - ewMin;

        var solid = new bool[height, width];
        for (var k = 0; k < height; k++)
        for (var x = 0; x < width; x++)
        {
            var onBorder = k == 0 || k == height - 1 || x == 0 || x == width - 1;
            var isDoorNS = (k == 0 || k == height - 1) && x >= nsMin && x < nsMin + RoomGrid.DoorWidth;
            var isDoorEW = (x == 0 || x == width - 1) && k >= ewRowMin && k <= ewRowMax;
            solid[k, x] = onBorder && !isDoorNS && !isDoorEW;
        }

        var room = new RoomInput
        {
            Source = $"Room_{id:000}.tscn",
            Id = id,
            Name = $"Room {id}",
            DisplayName = $"房间 {id}",
            Role = (int)role,
            Solid = solid,
        };
        room.Doors.Add(new DoorInput("DoorN", DoorDirection.N, nsMin, 0, 2, 1));
        room.Doors.Add(new DoorInput("DoorS", DoorDirection.S, nsMin, height - 1, 2, 1));
        room.Doors.Add(new DoorInput("DoorE", DoorDirection.E, width - 1, ewRowMin, 1, 2));
        room.Doors.Add(new DoorInput("DoorW", DoorDirection.W, 0, ewRowMin, 1, 2));

        var cx = width * 0.5;
        var cy = height * 0.5;

        // 5 × 4 entry spawns
        AddFour(room.Markers, MapMarkerKind.EntryStart, (3.0, cy + 1.5), (3.0, cy - 1.5), (4.5, cy + 1.5), (4.5, cy - 1.5));
        AddFour(room.Markers, MapMarkerKind.EntryN, (cx - 0.75, height - 2.5), (cx + 0.75, height - 2.5), (cx - 0.75, height - 3.5), (cx + 0.75, height - 3.5));
        AddFour(room.Markers, MapMarkerKind.EntryS, (cx - 0.75, 2.5), (cx + 0.75, 2.5), (cx - 0.75, 3.5), (cx + 0.75, 3.5));
        AddFour(room.Markers, MapMarkerKind.EntryE, (width - 2.5, cy + 0.75), (width - 2.5, cy - 0.75), (width - 3.5, cy + 0.75), (width - 3.5, cy - 0.75));
        AddFour(room.Markers, MapMarkerKind.EntryW, (2.5, cy + 0.75), (2.5, cy - 0.75), (3.5, cy + 0.75), (3.5, cy - 0.75));

        switch (role)
        {
            case RoomRole.Normal:
                room.Markers.Add(new MarkerInput("Enemy1", MapMarkerKind.Enemy, cx + 2.0, cy + 2.0, ConfigId: 1));
                break;
            case RoomRole.Elite:
                room.Markers.Add(new MarkerInput("Elite1", MapMarkerKind.Enemy, cx + 2.0, cy + 2.0, ConfigId: 2, Elite: true));
                break;
            case RoomRole.Boss:
                room.Markers.Add(new MarkerInput("Boss1", MapMarkerKind.Enemy, cx + 2.0, cy, ConfigId: 0, Boss: true));
                break;
            case RoomRole.Shop:
                room.Markers.Add(new MarkerInput("Shop0", MapMarkerKind.ShopStand, cx - 3.5, cy, Slot: 0));
                room.Markers.Add(new MarkerInput("Shop1", MapMarkerKind.ShopStand, cx, cy, Slot: 1));
                room.Markers.Add(new MarkerInput("Shop2", MapMarkerKind.ShopStand, cx + 3.5, cy, Slot: 2));
                break;
            case RoomRole.Ore:
                room.Markers.Add(new MarkerInput("Ore1", MapMarkerKind.Ore, cx - 2.0, cy + 0.5, ConfigId: 201));
                break;
            case RoomRole.Portal:
                var zx = width / 2;
                var zy = height / 2;
                room.Markers.Add(new MarkerInput("Portal", MapMarkerKind.PortalZone, zx, zy,
                    ZoneMinX: zx - 2, ZoneMinY: zy - 2, ZoneMaxX: zx + 2, ZoneMaxY: zy + 2));
                break;
            case RoomRole.Supply:
                room.Markers.Add(new MarkerInput("Pickup1", MapMarkerKind.Pickup, cx, cy, ConfigId: 32));
                break;
        }
        return room;
    }

    private static void AddFour(List<MarkerInput> list, MapMarkerKind kind, params (double X, double Y)[] pts)
    {
        for (var i = 0; i < pts.Length; i++)
            list.Add(new MarkerInput($"{kind}{i + 1}", kind, pts[i].X, pts[i].Y));
    }
}
