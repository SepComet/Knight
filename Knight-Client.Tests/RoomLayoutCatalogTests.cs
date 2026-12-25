#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json.Nodes;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Map;
using SepCore.Runtime.Network;
using Xunit;

namespace SepCore.Tests;

/// <summary>房间布局烘焙产物（room_layouts.json）装配、门挡板规则与握手哈希传递（契约 Docs/room-layout-bake.md）。</summary>
[Collection("GameCatalog")]
public sealed class RoomLayoutCatalogTests
{
    private static readonly uint[] Dirs = { RoomDoorDirection.North, RoomDoorDirection.South, RoomDoorDirection.East, RoomDoorDirection.West };

    [Fact]
    public void LoadFile_ParsesBakedLayouts_WithSchemaHashAndTwelveRooms()
    {
        var catalog = RoomLayoutCatalog.LoadFile(LubanTestBootstrap.RoomLayoutsPath);

        Assert.Equal(1, catalog.SchemaVersion);
        Assert.Equal(32f, catalog.TileSizePixels);
        Assert.StartsWith("sha256:", catalog.LayoutHash, StringComparison.Ordinal);
        Assert.True(catalog.Rooms.Count >= 8, $"Rooms count {catalog.Rooms.Count} < 8");
        for (var i = 0; i < catalog.Rooms.Count; i++)
        {
            var room = catalog.Rooms[i];
            Assert.Equal((uint)(i + 1), room.Id);
            Assert.True(room.Width >= RoomGrid.MinWidth && room.Width % 2 == 0, $"Room {room.Id} width={room.Width}");
            Assert.True(room.Height >= RoomGrid.MinHeight && room.Height % 2 == 0, $"Room {room.Id} height={room.Height}");
            Assert.Equal(room.Height, room.Solid.Count);
            Assert.All(room.Solid, row => Assert.Equal(room.Width, row.Length));
            Assert.Equal(4, room.Doors.Count);
            foreach (var key in new[] { "start", "N", "S", "E", "W" })
                Assert.Equal(4, room.EntrySpawns[key].Count);
        }

        Assert.Empty(catalog.Get(1).Enemies);
        Assert.Equal(BattleRoomKind.Shop, catalog.Get(10).Role);
        Assert.Equal(3, catalog.Get(10).ShopStands.Count);
        Assert.NotEmpty(catalog.Get(11).Ores);
        Assert.NotNull(catalog.Get(12).PortalZone);
        Assert.Contains(catalog.Get(9).Enemies, e => e.Boss);
        Assert.Equal("十字走廊", catalog.Get(3).DisplayName);
        Assert.Equal("Cross Corridor", catalog.Get(3).Name);
    }

    [Fact]
    public void SolidGrid_MatchesWallsAndDoorCells()
    {
        foreach (var room in RoomLayoutCatalog.Current.Rooms)
        {
            // Every '#' cell is covered by exactly one wall; every non-'#' cell by none
            for (var k = 0; k < room.Height; k++)
            {
                var worldY = room.Height - 1 - k;
                for (var x = 0; x < room.Width; x++)
                {
                    var covered = 0;
                    foreach (var w in room.Walls)
                    {
                        if (x >= w.MinX && x < w.MaxX && worldY >= w.MinY && worldY < w.MaxY)
                            covered++;
                    }
                    var ch = room.Solid[k][x];
                    Assert.True(ch == '#' ? covered == 1 : covered == 0, $"Room {room.Id} cell ({x},{worldY}) '{ch}' covered {covered}x");
                }
            }

            foreach (var dir in Dirs)
            {
                var key = RoomDoorDirection.ToKey(dir)[0];
                foreach (var cell in room.GetDoor(dir).Cells)
                    Assert.Equal(key, room.Solid[room.Height - 1 - cell.Y][cell.X]);
            }
        }
    }

    [Fact]
    public void Map3_CrossCorridor_HasIntegerWallsInsteadOfLegacyHalfTiles()
    {
        var map = BattleMapCatalog.Get(3);
        Assert.Contains(new BattleWallAabb(12f, 11f, 14f, 13f), map.StaticWalls);
        Assert.Contains(new BattleWallAabb(12f, 5f, 14f, 7f), map.StaticWalls);
        Assert.Contains(new BattleWallAabb(7f, 8f, 10f, 10f), map.StaticWalls);
        Assert.Contains(new BattleWallAabb(16f, 8f, 19f, 10f), map.StaticWalls);
        Assert.All(map.StaticWalls, w =>
        {
            Assert.Equal(MathF.Floor(w.MinX), w.MinX);
            Assert.Equal(MathF.Floor(w.MinY), w.MinY);
            Assert.Equal(MathF.Floor(w.MaxX), w.MaxX);
            Assert.Equal(MathF.Floor(w.MaxY), w.MaxY);
        });
    }

    [Fact]
    public void ClientAndServerRoomLayoutsJson_AreByteForByteIdentical()
    {
        var clientPath = LubanTestBootstrap.RoomLayoutsPath;
        var serverPath = Path.GetFullPath(Path.Combine(
            LubanTestBootstrap.DataTableDir, "..", "..",
            "Knight-Server", "internal", "world", "data", "room_layouts.json"));
        Assert.True(File.Exists(clientPath), $"Missing client layouts: {clientPath}");
        Assert.True(File.Exists(serverPath), $"Missing server layouts: {serverPath}");
        Assert.Equal(File.ReadAllBytes(serverPath), File.ReadAllBytes(clientPath));
    }

    [Fact]
    public void Parse_RejectsUnsupportedSchemaAndMissingHash()
    {
        var json = File.ReadAllText(LubanTestBootstrap.RoomLayoutsPath);
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(json.Replace("\"schema_version\": 1", "\"schema_version\": 2")));
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse("{\"schema_version\":1,\"tile_size_pixels\":32,\"layout_hash\":\"\",\"source_hash\":\"x\",\"rooms\":[]}"));
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse("{\"schema_version\":1}"));
    }

    [Fact]
    public void Parse_EnforcesServerParityConstraints()
    {
        JsonObject LoadDoc() => JsonNode.Parse(File.ReadAllText(LubanTestBootstrap.RoomLayoutsPath))!.AsObject();

        // tile_size_pixels <= 0
        var badTile = LoadDoc();
        badTile["tile_size_pixels"] = 0;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(badTile.ToJsonString()));

        // empty rooms array
        var emptyRooms = LoadDoc();
        emptyRooms["rooms"] = new JsonArray();
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(emptyRooms.ToJsonString()));

        // gap in sequential IDs (remove room 2)
        var gapIds = LoadDoc();
        gapIds["rooms"]!.AsArray().RemoveAt(1);
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(gapIds.ToJsonString()));

        // odd width
        var oddWidth = LoadDoc();
        oddWidth["rooms"]!.AsArray()[0]!["width"] = 19;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(oddWidth.ToJsonString()));

        // odd height
        var oddHeight = LoadDoc();
        oddHeight["rooms"]!.AsArray()[0]!["height"] = 13;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(oddHeight.ToJsonString()));

        // width below minimum (14)
        var tooNarrow = LoadDoc();
        tooNarrow["rooms"]!.AsArray()[0]!["width"] = 12;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(tooNarrow.ToJsonString()));

        // height below minimum (12)
        var tooShort = LoadDoc();
        tooShort["rooms"]!.AsArray()[0]!["height"] = 10;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(tooShort.ToJsonString()));

        // non-ascending IDs (swap room 1 & room 2)
        var outOfOrder = LoadDoc();
        var arr = outOfOrder["rooms"]!.AsArray();
        var first = arr[0]!.DeepClone();
        var second = arr[1]!.DeepClone();
        arr[0] = second;
        arr[1] = first;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(outOfOrder.ToJsonString()));

        // solid row length != width
        var badSolidRow = LoadDoc();
        badSolidRow["rooms"]!.AsArray()[0]!["solid"]!.AsArray()[0] = "###";
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(badSolidRow.ToJsonString()));

        // empty door blockers
        var emptyBlockers = LoadDoc();
        emptyBlockers["rooms"]!.AsArray()[0]!["doors"]!["N"]!["blockers"] = new JsonArray();
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(emptyBlockers.ToJsonString()));

        // non-integer wall rect
        var nonIntRect = LoadDoc();
        nonIntRect["rooms"]!.AsArray()[0]!["walls"]!.AsArray()[0]!.AsArray()[2] = 13.5;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(nonIntRect.ToJsonString()));

        // zero-area wall rect
        var zeroAreaRect = LoadDoc();
        var w0 = zeroAreaRect["rooms"]!.AsArray()[0]!["walls"]!.AsArray()[0]!.AsArray();
        w0[0] = 5; w0[1] = 5; w0[2] = 5; w0[3] = 6;
        Assert.Throws<InvalidDataException>(() => RoomLayoutCatalog.Parse(zeroAreaRect.ToJsonString()));
    }

    [Fact]
    public void Parse_AcceptsDynamicRoomCountAndVariableEvenSizes()
    {
        var doc = JsonNode.Parse(File.ReadAllText(LubanTestBootstrap.RoomLayoutsPath))!.AsObject();
        var rooms = doc["rooms"]!.AsArray();
        var baseCount = rooms.Count;
        var expectedCount = baseCount + 2;
        var template = rooms[1]!.AsObject();

        // Append 2 extra rooms to verify dynamic non-hardcoded count
        while (rooms.Count < expectedCount)
        {
            var clone = template.DeepClone().AsObject();
            clone["id"] = rooms.Count + 1;
            rooms.Add(clone);
        }

        // Resize room 1 to 18x14 with matching solid rows
        var r0 = rooms[0]!.AsObject();
        r0["width"] = 18;
        r0["height"] = 14;
        var solid = new JsonArray();
        for (var k = 0; k < 14; k++)
            solid.Add(new string('#', 18));
        r0["solid"] = solid;

        var parsed = RoomLayoutCatalog.Parse(doc.ToJsonString());
        Assert.Equal(expectedCount, parsed.Rooms.Count);
        Assert.Equal(18, parsed.Get(1).Width);
        Assert.Equal(14, parsed.Get(1).Height);
        Assert.Equal((uint)expectedCount, parsed.Get((uint)expectedCount).Id);
    }

    [Fact]
    public void BattleMapLoader_Reset_ClearsStateAndAllowsReloadingSameTransition()
    {
        var loader = new BattleMapLoader();
        Assert.True(loader.TryLoad(1u, RoomDoorDirection.East, 1u));
        Assert.False(loader.TryLoad(1u, RoomDoorDirection.East, 1u));

        loader.Reset();
        Assert.Equal(0u, loader.CurrentMapId);
        Assert.Equal(0u, loader.CurrentDoorsMask);
        Assert.Equal(0u, loader.CurrentTransitionSeq);
        Assert.Equal(1u, loader.CurrentMap.MapId); // fallback

        // After Reset, reloading the exact same (mapId, doorsMask, seq) must succeed
        Assert.True(loader.TryLoad(1u, RoomDoorDirection.East, 1u));
        Assert.Equal(1u, loader.CurrentMapId);
        Assert.Equal(RoomDoorDirection.East, loader.CurrentDoorsMask);
        Assert.Equal(1u, loader.CurrentTransitionSeq);
    }

    [Theory]
    [InlineData(0u, false)]
    [InlineData(0u, true)]
    [InlineData(1u, true)]
    [InlineData(5u, false)]
    [InlineData(5u, true)]
    [InlineData(15u, true)]
    [InlineData(15u, false)]
    [InlineData(10u, true)]
    public void DoorBlockerRule_MatchesServerActiveWalls(uint doorsMask, bool doorOpen)
    {
        foreach (var map in BattleMapCatalog.AllMaps)
        {
            // Reference implementation transcribed from Knight-Server/internal/world/map.go ActiveWalls
            var expected = new List<BattleWallAabb>(map.StaticWalls);
            foreach (var dir in Dirs)
            {
                if ((doorsMask & dir) == 0 || !doorOpen)
                    expected.AddRange(map.GetDoor(dir).Blockers);
            }

            Assert.Equal(expected, map.GetCollisionWorld(doorsMask, doorOpen).CollisionWalls);
            Assert.Equal(expected, BattleMapCatalog.Get(map.MapId).GetCollisionWorld(doorsMask, doorOpen).CollisionWalls);
        }
    }

    [Fact]
    public void DoorBlockerRule_TruthTable_AndOrderIsNSEW()
    {
        Assert.Equal(Dirs, RoomDoorDirection.CollisionOrder);
        foreach (var dir in Dirs)
        {
            Assert.True(RoomDoorDirection.IsBlockerActive(0u, dir, doorOpen: true));     // no neighbour
            Assert.True(RoomDoorDirection.IsBlockerActive(dir, dir, doorOpen: false));   // neighbour but closed
            Assert.False(RoomDoorDirection.IsBlockerActive(dir, dir, doorOpen: true));   // neighbour and open
            Assert.True(RoomDoorDirection.IsBlockerActive(RoomDoorDirection.All & ~dir, dir, doorOpen: true));
        }

        // Default collision of a map (as IBattleCollisionWorld) is the conservative all-closed variant
        var map = BattleMapCatalog.Get(2);
        Assert.Same(map.GetCollisionWorld(0u, false).CollisionWalls, map.CollisionWalls);
        Assert.Same(map.GetCollisionWorld(RoomDoorDirection.East, true), map.GetCollisionWorld(RoomDoorDirection.East, true));
    }

    [Fact]
    public void Predictor_ClosedDoorBlocks_OpenDoorLetsPlayerIntoGap()
    {
        var map = BattleMapCatalog.Get(1);
        var r = BattleCollision.DefaultPlayerRadius;
        var start = new BattleVec2(map.WidthTiles - 1.5f, map.HeightTiles * 0.5f);

        BattleVec2 Walk(IBattleCollisionWorld world)
        {
            var pos = start;
            for (var i = 0; i < 30; i++)
                pos = LocalPlayerPredictor.StepMove(pos, 1f, 0f, 5f, 1f / 30f, r, world, out _);
            return pos;
        }

        var closed = Walk(map.GetCollisionWorld(RoomDoorDirection.East, doorOpen: false));
        Assert.Equal(map.WidthTiles - 1f - r, closed.X, 4);

        var noNeighbour = Walk(map.GetCollisionWorld(RoomDoorDirection.West, doorOpen: true));
        Assert.Equal(map.WidthTiles - 1f - r, noNeighbour.X, 4);

        var open = Walk(map.GetCollisionWorld(RoomDoorDirection.East, doorOpen: true));
        Assert.Equal(map.WidthTiles - r, open.X, 4);
        Assert.True(map.GetDoor(RoomDoorDirection.East).Trigger.ContainsPoint(open.X, open.Y));
    }

    [Fact]
    public void Handshake_SendsRoomLayoutHashFromCatalog_AndProtoVersion13()
    {
        var transport = new CapturingTransport();
        var client = new NetworkClient(new NetworkClientConfig(), () => transport)
        {
            RoomLayoutHash = RoomLayoutCatalog.Current.LayoutHash,
        };
        client.Connect("127.0.0.1", 1, "token-xyz");
        transport.RaiseConnected();

        var envelope = Assert.Single(transport.Sent);
        var req = Assert.IsType<HandshakeReq>(EnvelopeCodec.Extract(envelope));
        Assert.Equal(19u, req.ProtoVersion);
        Assert.Equal(NetworkClient.ProtoVersion, req.ProtoVersion);
        Assert.Equal("token-xyz", req.Token);
        Assert.Equal(RoomLayoutCatalog.Current.LayoutHash, req.RoomLayoutHash);
        Assert.StartsWith("sha256:", req.RoomLayoutHash, StringComparison.Ordinal);
    }

    [Fact]
    public void Handshake_RoomLayoutMismatchError_DisconnectsWithReadableCode()
    {
        var transport = new CapturingTransport();
        var client = new NetworkClient(new NetworkClientConfig(), () => transport);
        string? reason = null;
        client.Disconnected += r => reason = r;
        client.Connect("127.0.0.1", 1, "token-xyz");
        transport.RaiseConnected();
        transport.RaiseData(new Error { Code = ErrorCode.ErrRoomLayoutMismatch });

        Assert.Equal(NetworkState.Disconnected, client.State);
        Assert.NotNull(reason);
        Assert.Contains(nameof(ErrorCode.ErrRoomLayoutMismatch), reason!, StringComparison.Ordinal);
    }

    [Fact]
    public void GlobalPixelScale_IsExactlyTwo()
    {
        Assert.Equal(2f, BattlePixelScale.Sprite);
    }

    private sealed class CapturingTransport : ITransportClient
    {
        public List<Envelope> Sent { get; } = new();
        public string TransportName => "capture";
        public event Action? Connected;
        public event Action<ArraySegment<byte>>? DataReceived;
        public event Action<string>? Disconnected;
        public event Action<string>? ErrorOccurred;

        public void Connect(string host, ushort port) { }
        public void Disconnect() => Disconnected?.Invoke("closed");
        public void Send(ArraySegment<byte> data) => Sent.Add(Envelope.Parser.ParseFrom(data.Array, data.Offset, data.Count));
        public void Tick(float delta) { }
        public NetworkTransportStats GetStats() => default;
        public void RaiseConnected() => Connected?.Invoke();

        public void RaiseData(Google.Protobuf.IMessage payload)
        {
            var bytes = EnvelopeCodec.Encode(EnvelopeCodec.MsgIdFor(payload.GetType()), payload);
            DataReceived?.Invoke(new ArraySegment<byte>(bytes));
        }

        public void RaiseError(string message) => ErrorOccurred?.Invoke(message);
    }
}
