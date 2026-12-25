#nullable enable
using System;
using System.Collections.Generic;
using System.Linq;
using Godot;
using Google.Protobuf;
using SepCore.Battle;
using SepCore.Map;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Procedure;
using SepCore.Runtime.Network;
using SepCore.UI.Battle;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class DungeonGridAndEventsTests
{
    private sealed class FakeNetwork : INetworkMessageClient
    {
        public NetworkState State { get; set; } = NetworkState.Connected;
        public ulong Uid { get; set; } = 2001;
        public event Action<string>? Disconnected;
        public readonly List<IMessage> Sent = new();
        private readonly Dictionary<Type, List<Delegate>> _handlers = new();

        public void Send<T>(T message) where T : IMessage => Sent.Add(message);

        public IDisposable Subscribe<T>(Action<T> handler) where T : IMessage
        {
            var type = typeof(T);
            if (!_handlers.TryGetValue(type, out var list))
            {
                list = new List<Delegate>();
                _handlers[type] = list;
            }
            list.Add(handler);
            return new Cleanup(() => list.Remove(handler));
        }

        public void Push<T>(T message) where T : IMessage
        {
            if (!_handlers.TryGetValue(typeof(T), out var list)) return;
            foreach (var d in list.ToArray())
                ((Action<T>)d)(message);
        }

        public void Disconnect(string reason = "test")
        {
            State = NetworkState.Disconnected;
            Disconnected?.Invoke(reason);
        }

        private sealed class Cleanup(Action action) : IDisposable
        {
            public void Dispose() => action();
        }
    }

    // ---------------------------------------------------------------- Proto v11 Round-Trip

    [Fact]
    public void ProtoVersion13_FloorLayoutAndTransitionExtensions_RoundTrip()
    {
        Assert.Equal(19u, NetworkClient.ProtoVersion);
        Assert.Equal(MsgId.MsgFloorLayout, EnvelopeCodec.MsgIdFor<FloorLayout>());

        var layout = new FloorLayout
        {
            MajorStage = 1,
            MinorStage = 2,
            TotalMinorStages = 3,
            CurrentNodeId = 1,
            Nodes =
            {
                new FloorNodeMeta
                {
                    NodeId = 1, GridX = 2, GridY = 2, MapId = 1, Role = (uint)DungeonRoomRole.Start,
                    DoorsMask = DungeonDoorMask.North | DungeonDoorMask.East, Visited = true, Cleared = true,
                },
                new FloorNodeMeta
                {
                    NodeId = 2, GridX = 3, GridY = 2, MapId = 10, Role = (uint)DungeonRoomRole.Shop,
                    DoorsMask = DungeonDoorMask.West, Visited = false, Cleared = false,
                },
            },
        };

        var decodedLayout = Assert.IsType<FloorLayout>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgFloorLayout, layout))));
        Assert.Equal(1u, decodedLayout.MajorStage);
        Assert.Equal(2u, decodedLayout.MinorStage);
        Assert.Equal(3u, decodedLayout.TotalMinorStages);
        Assert.Equal(1u, decodedLayout.CurrentNodeId);
        Assert.Equal(2, decodedLayout.Nodes.Count);
        Assert.Equal(10u, decodedLayout.Nodes[1].MapId);
        Assert.Equal((uint)DungeonRoomRole.Shop, decodedLayout.Nodes[1].Role);

        var transition = new RoomTransition
        {
            MapId = 10,
            RoomIndex = 1,
            TotalRooms = 6,
            NodeId = 2,
            DoorsMask = DungeonDoorMask.West,
            EntryDir = DungeonDoorMask.West,
            MajorStage = 1,
            MinorStage = 2,
            RoomRole = (uint)DungeonRoomRole.Shop,
            TransitionSeq = 7,
        };
        var decodedTransition = Assert.IsType<RoomTransition>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgRoomTransition, transition))));
        Assert.Equal(2u, decodedTransition.NodeId);
        Assert.Equal(DungeonDoorMask.West, decodedTransition.DoorsMask);
        Assert.Equal(DungeonDoorMask.West, decodedTransition.EntryDir);
        Assert.Equal(7u, decodedTransition.TransitionSeq);

        var loaded = new RoomLoaded { MapId = 10, TransitionSeq = 7 };
        var decodedLoaded = Assert.IsType<RoomLoaded>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgRoomLoaded, loaded))));
        Assert.Equal(10u, decodedLoaded.MapId);
        Assert.Equal(7u, decodedLoaded.TransitionSeq);
    }

    // ---------------------------------------------------------------- 2D Grid Minimap & Fog of War

    [Fact]
    public void MinimapLayout_AppliesFogOfWar_OnlyRevealsDoorConnectedNeighbors_AndMapsNorthUp()
    {
        // Tree topology:
        //   (2,3) [Ore, id=3]  -- unconnected neighbor (3,3) [Boss, id=5]
        //     |
        //   (2,2) [Start, id=1, Current] -- (3,2) [Shop, id=2, unvisited] -- (4,2) [Portal, id=4, unvisited]
        var model = new DungeonMinimapModel(
            MajorStage: 1,
            MinorStage: 1,
            TotalMinorStages: 3,
            CurrentNodeId: 1,
            Nodes: new[]
            {
                new DungeonMinimapNode(1, 2, 2, 1, DungeonRoomRole.Start, DungeonDoorMask.North | DungeonDoorMask.East, Visited: true, Cleared: true),
                new DungeonMinimapNode(2, 3, 2, 10, DungeonRoomRole.Shop, DungeonDoorMask.West | DungeonDoorMask.East, Visited: false, Cleared: false),
                new DungeonMinimapNode(3, 2, 3, 11, DungeonRoomRole.Ore, DungeonDoorMask.South, Visited: false, Cleared: false),
                new DungeonMinimapNode(4, 4, 2, 12, DungeonRoomRole.Portal, DungeonDoorMask.West, Visited: false, Cleared: false),
                new DungeonMinimapNode(5, 3, 3, 9, DungeonRoomRole.Boss, DungeonDoorMask.South, Visited: false, Cleared: false),
            });

        var layout = DungeonMinimapLayoutCalculator.Build(model, 260f, 128f);

        // Visible: Start (Current), Shop (Discovered via East), Ore (Discovered via North)
        // Hidden: Portal (distance 2), Boss (unconnected to Ore and adjacent only to unvisited Shop)
        Assert.Equal(3, layout.Cells.Count);
        Assert.Equal(1, layout.VisitedCount);
        Assert.Equal(5, layout.TotalNodeCount);
        Assert.Equal(2, layout.Corridors.Count);

        var startCell = layout.Cells.Single(c => c.NodeId == 1);
        var shopCell = layout.Cells.Single(c => c.NodeId == 2);
        var oreCell = layout.Cells.Single(c => c.NodeId == 3);

        Assert.Equal(DungeonMinimapFogState.Current, startCell.FogState);
        Assert.Equal(DungeonMinimapFogState.Discovered, shopCell.FogState);
        Assert.Equal(DungeonMinimapFogState.Discovered, oreCell.FogState);
        Assert.Equal("$", shopCell.IconGlyph);
        Assert.Equal("O", oreCell.IconGlyph);

        // Coordinate orientation: +X is right (Shop > Start), +Y is North/up (Ore.Y < Start.Y in screen coords)
        Assert.True(shopCell.Rect.Position.X > startCell.Rect.Position.X);
        Assert.Equal(startCell.Rect.Position.Y, shopCell.Rect.Position.Y, precision: 3);
        Assert.True(oreCell.Rect.Position.Y < startCell.Rect.Position.Y);
        Assert.Equal(startCell.Rect.Position.X, oreCell.Rect.Position.X, precision: 3);

        // All rects must stay inside the canvas
        foreach (var cell in layout.Cells)
        {
            Assert.True(cell.Rect.Position.X >= 0f && cell.Rect.End.X <= 260f);
            Assert.True(cell.Rect.Position.Y >= 0f && cell.Rect.End.Y <= 128f);
        }
    }

    [Fact]
    public void MinimapLayout_DoesNotLeakThroughMissingDoorBetweenAdjacentGridCells()
    {
        // (2,2) and (3,2) are adjacent in grid coordinates, but have NO E/W door connecting them
        var model = new DungeonMinimapModel(
            MajorStage: 1,
            MinorStage: 3,
            TotalMinorStages: 3,
            CurrentNodeId: 1,
            Nodes: new[]
            {
                new DungeonMinimapNode(1, 2, 2, 1, DungeonRoomRole.Start, DungeonDoorMask.North, Visited: true, Cleared: true),
                new DungeonMinimapNode(2, 2, 3, 2, DungeonRoomRole.Normal, DungeonDoorMask.South | DungeonDoorMask.East, Visited: false, Cleared: false),
                new DungeonMinimapNode(3, 3, 2, 9, DungeonRoomRole.Boss, DungeonDoorMask.North, Visited: false, Cleared: false),
            });

        var layout = DungeonMinimapLayoutCalculator.Build(model, 240f, 120f);
        Assert.Equal(2, layout.Cells.Count);
        Assert.DoesNotContain(layout.Cells, c => c.NodeId == 3);
    }

    [Fact]
    public void HudModels_FormatMajorMinorStageAndGridProgress()
    {
        var hud = new GameHudModel(new(100, 120), new(150, 180), new(50, 60), MajorStage: 1, MinorStage: 2, StageRoomName: "地牢商店");
        Assert.Equal("1-2", hud.StageText);
        Assert.Equal("1-2 · 地牢商店", hud.StageDisplayText);

        var minimap = new DungeonMinimapModel(
            1, 2, 3, 2,
            new[]
            {
                new DungeonMinimapNode(1, 2, 2, 1, DungeonRoomRole.Start, DungeonDoorMask.East, Visited: true, Cleared: true),
                new DungeonMinimapNode(2, 3, 2, 12, DungeonRoomRole.Portal, DungeonDoorMask.West, Visited: true, Cleared: true),
                new DungeonMinimapNode(3, 2, 3, 10, DungeonRoomRole.Shop, DungeonDoorMask.South, Visited: false, Cleared: false),
            });

        var progress = new DungeonProgressModel(
            RoomIndex: 1,
            TotalRooms: 3,
            CurrentMapId: 12,
            RoomName: "传送门大厅",
            DoorOpen: true,
            MapSequence: Array.Empty<uint>(),
            Minimap: minimap,
            RoomRole: DungeonRoomRole.Portal,
            DoorsMask: DungeonDoorMask.West);

        Assert.True(progress.HasGridMinimap);
        Assert.Equal("已探索 2/3 · 传送门大厅", progress.ProgressText);
        Assert.Contains("传送门", progress.DoorText);
    }

    // ---------------------------------------------------------------- Four-Way Doors & Backtracking Reload

    [Fact]
    public void BattleMapCatalog_AllTwelveTemplates_DoorsAtContractCells_AndStaticWallsAvoidDoorsAndPortal()
    {
        foreach (var map in BattleMapCatalog.AllMaps)
        {
            var n = map.GetDoor(BattleMapCatalog.DoorNorth);
            var s = map.GetDoor(BattleMapCatalog.DoorSouth);
            var e = map.GetDoor(BattleMapCatalog.DoorEast);
            var w = map.GetDoor(BattleMapCatalog.DoorWest);

            var width = (int)map.WidthTiles;
            var height = (int)map.HeightTiles;
            var nsMin = RoomGrid.DoorSpanMinNS(width);
            var ewMin = RoomGrid.DoorSpanMinEW(height);

            // Contract §4: centered doors, N/S occupy x∈[w/2-1,w/2+1), E/W occupy y∈[h/2-1,h/2+1), 2 cells wide on outer ring
            Assert.Equal(new BattleWallAabb(nsMin, height - 1, nsMin + 2, height), n.Trigger);
            Assert.Equal(new BattleWallAabb(nsMin, 0, nsMin + 2, 1), s.Trigger);
            Assert.Equal(new BattleWallAabb(width - 1, ewMin, width, ewMin + 2), e.Trigger);
            Assert.Equal(new BattleWallAabb(0, ewMin, 1, ewMin + 2), w.Trigger);
            Assert.Equal(new[] { new RoomCell(nsMin, height - 1), new RoomCell(nsMin + 1, height - 1) }, n.Cells);
            Assert.Equal(new[] { new RoomCell(width - 1, ewMin), new RoomCell(width - 1, ewMin + 1) }, e.Cells);
            Assert.Equal(new[] { new BattleWallAabb(nsMin, height - 1, nsMin + 2, height) }, n.Blockers);
            Assert.Equal(new[] { new BattleWallAabb(0, ewMin, 1, ewMin + 2) }, w.Blockers);

            foreach (var wall in map.StaticWalls)
            {
                // All baked walls are tile aligned
                Assert.Equal(MathF.Floor(wall.MinX), wall.MinX);
                Assert.Equal(MathF.Floor(wall.MinY), wall.MinY);
                Assert.Equal(MathF.Floor(wall.MaxX), wall.MaxX);
                Assert.Equal(MathF.Floor(wall.MaxY), wall.MaxY);
                foreach (var door in new[] { n, s, e, w })
                    Assert.False(wall.Overlaps(door.Trigger), $"Map {map.MapId} wall {wall} overlaps door {door.DirBit}");
                if (map.PortalZone is { } pz)
                    Assert.False(wall.Overlaps(pz), $"Map {map.MapId} wall {wall} overlaps portal zone");
            }
        }

        Assert.Equal(new BattleWallAabb(7f, 5f, 11f, 9f), BattleMapCatalog.Get(12).PortalZone);
        Assert.Null(BattleMapCatalog.Get(1).PortalZone);

        // Closed room keeps the door gap solid: player is pushed back inside [1+r, height-1-r]
        var r = BattleCollision.DefaultPlayerRadius;
        var map10 = BattleMapCatalog.Get(10);
        var pushedNorth = BattleCollision.ResolveCollisions(
            new BattleVec2(map10.WidthTiles * 0.5f, map10.HeightTiles - 0.5f), r, map10);
        Assert.Equal(map10.HeightTiles - 1f - r, pushedNorth.Y, precision: 4);
    }

    [Fact]
    public void BattleMapLoader_ReloadsOnBacktrackSameMapId_AndDoorsMaskChange()
    {
        var loader = new BattleMapLoader();
        var map1 = BattleMapCatalog.Get(1);

        // Load Map 1 with East door (seq=1); door closed -> all 4 blockers active
        Assert.True(loader.TryLoad(1, BattleMapCatalog.DoorEast, 1));
        Assert.Equal(map1.StaticWalls.Count + 4, loader.GetCollisionWorld(doorOpen: false).CollisionWalls.Count);
        // Door open -> only the East blocker is lifted
        var open = loader.GetCollisionWorld(doorOpen: true).CollisionWalls;
        Assert.Equal(map1.StaticWalls.Count + 3, open.Count);
        Assert.DoesNotContain(map1.GetDoor(BattleMapCatalog.DoorEast).Blockers[0], open);

        // Duplicate same (mapId, doorsMask, seq) is skipped
        Assert.False(loader.TryLoad(1, BattleMapCatalog.DoorEast, 1));

        // Move to Map 2 with West|North doors (seq=2)
        Assert.True(loader.TryLoad(2, BattleMapCatalog.DoorWest | BattleMapCatalog.DoorNorth, 2));
        Assert.Equal(BattleMapCatalog.Get(2).StaticWalls.Count + 2, loader.GetCollisionWorld(true).CollisionWalls.Count);

        // Backtrack to Map 1 with seq=3 -> must reload!
        Assert.True(loader.TryLoad(1, BattleMapCatalog.DoorEast, 3));
        Assert.Equal(3u, loader.CurrentTransitionSeq);

        // Same Map 2 template reused by another node with different doorsMask & seq=4 -> must reload!
        Assert.True(loader.TryLoad(2, BattleMapCatalog.DoorSouth, 4));
        Assert.Equal(BattleMapCatalog.DoorSouth, loader.CurrentDoorsMask);
    }

    // ---------------------------------------------------------------- FloorLayout Caching & Backtracking Session

    [Fact]
    public void BattleTransitionGuard_CachesEarlyFloorLayout_AndClearsOnAbort()
    {
        var net = new FakeNetwork();
        var ctx = new ProcedureContext();
        using var guard = new BattleTransitionGuard(net, ctx);

        ctx.PendingGameStart = new GameStart { Seed = 777 };
        var earlyLayout = new FloorLayout
        {
            MajorStage = 1,
            MinorStage = 1,
            TotalMinorStages = 3,
            CurrentNodeId = 1,
            Nodes = { new FloorNodeMeta { NodeId = 1, GridX = 2, GridY = 2, MapId = 1, Role = 0, DoorsMask = 4, Visited = true } },
        };
        net.Push(earlyLayout);

        Assert.NotNull(ctx.PendingFloorLayout);
        Assert.Equal(1u, ctx.PendingFloorLayout!.CurrentNodeId);
        Assert.Single(ctx.PendingFloorLayout.Nodes);

        // While battle active, guard ignores incoming FloorLayout
        guard.IsBattleActive = true;
        net.Push(new FloorLayout { MajorStage = 1, MinorStage = 2, CurrentNodeId = 9 });
        Assert.Equal(1u, ctx.PendingFloorLayout.MinorStage);

        // Abort clears PendingFloorLayout as well
        guard.IsBattleActive = false;
        net.Disconnect("dropped");
        Assert.True(guard.TryConsumeAbortReason(out _));
        Assert.Null(ctx.PendingFloorLayout);
    }

    [Fact]
    public void BattleSessionClient_ReplaysCachedFloorLayout_AndSupportsBacktrackingSameMapWithTransitionSeq()
    {
        var net = new FakeNetwork { Uid = 2001 };
        using var session = new BattleSessionClient(net);

        var layoutEvents = new List<FloorLayout>();
        var transitionDespawnFlags = new List<bool>();
        session.FloorLayoutUpdated += layoutEvents.Add;
        session.EntityDespawned += (_, _, _) => transitionDespawnFlags.Add(session.IsTransitioningRoom);

        var cachedLayout = new FloorLayout
        {
            MajorStage = 1,
            MinorStage = 1,
            TotalMinorStages = 3,
            CurrentNodeId = 1,
            Nodes =
            {
                new FloorNodeMeta { NodeId = 1, GridX = 2, GridY = 2, MapId = 1, Role = 0, DoorsMask = 4, Visited = true, Cleared = true },
                new FloorNodeMeta { NodeId = 2, GridX = 3, GridY = 2, MapId = 10, Role = 5, DoorsMask = 8, Visited = false, Cleared = false },
            },
        };
        var t1 = new RoomTransition
        {
            MapId = 1, NodeId = 1, DoorsMask = 4, EntryDir = 0,
            MajorStage = 1, MinorStage = 1, RoomRole = 0, TransitionSeq = 1,
        };

        session.Start(new GameStart { Seed = 99 }, t1, cachedLayout);

        Assert.Single(layoutEvents);
        Assert.Equal(1u, session.MajorStage);
        Assert.Equal(1u, session.MinorStage);
        Assert.Equal(1u, session.CurrentNodeId);
        Assert.Equal(4u, session.CurrentDoorsMask);
        Assert.Equal(1u, session.CurrentTransitionSeq);
        Assert.False(session.IsRoomLoaded);

        // Stale seq rejected
        Assert.False(session.ConfirmRoomLoaded(1, transitionSeq: 99));
        // Matching seq accepted once
        Assert.True(session.ConfirmRoomLoaded(1, transitionSeq: 1));
        Assert.False(session.ConfirmRoomLoaded(1, transitionSeq: 1));
        Assert.True(session.IsRoomLoaded);
        var loaded1 = Assert.IsType<RoomLoaded>(Assert.Single(net.Sent));
        Assert.Equal(1u, loaded1.MapId);
        Assert.Equal(1u, loaded1.TransitionSeq);

        // Spawn a shop stand, then normal despawn (purchase) -> IsTransitioningRoom must be false
        net.Push(new EntitySpawn
        {
            Entities = { new EntityState { EntityId = 50, Type = EntityType.EntityShopStand, ShopItemConfigId = 5, ShopPrice = 35 } }
        });
        net.Push(new EntityDespawn { EntityIds = { 50 } });
        Assert.Equal(new[] { false }, transitionDespawnFlags);

        // Spawn another stand, then transition back to Map 1 (backtrack, seq=2) -> IsTransitioningRoom must be true during clear
        net.Push(new EntitySpawn
        {
            Entities = { new EntityState { EntityId = 51, Type = EntityType.EntityShopStand, ShopItemConfigId = 6, ShopPrice = 35 } }
        });
        net.Push(new RoomTransition
        {
            MapId = 1, NodeId = 1, DoorsMask = 4, EntryDir = 4,
            MajorStage = 1, MinorStage = 1, RoomRole = 0, TransitionSeq = 2,
        });
        Assert.Equal(new[] { false, true }, transitionDespawnFlags);
        Assert.False(session.IsTransitioningRoom);
        Assert.False(session.IsRoomLoaded);
        Assert.True(session.ConfirmRoomLoaded(1, transitionSeq: 2));
        var loaded2 = Assert.IsType<RoomLoaded>(net.Sent[^1]);
        Assert.Equal(1u, loaded2.MapId);
        Assert.Equal(2u, loaded2.TransitionSeq);
    }

    [Fact]
    public void BattleSessionClient_RoomCleanupDespawnBeforeTransition_PropagatesReasonAndBlocksFalseVfx()
    {
        var net = new FakeNetwork { Uid = 2001 };
        using var session = new BattleSessionClient(net);

        var despawns = new List<(uint Id, ulong Uid, DespawnReason Reason, bool IsTransitioning)>();
        session.EntityDespawned += (id, uid, reason) => despawns.Add((id, uid, reason, session.IsTransitioningRoom));

        session.Start(
            new GameStart { Seed = 101 },
            new RoomTransition { MapId = 10, NodeId = 2, DoorsMask = DungeonDoorMask.West, MajorStage = 1, MinorStage = 2, RoomRole = (uint)DungeonRoomRole.Shop, TransitionSeq = 1 });
        session.ConfirmRoomLoaded(10, transitionSeq: 1);

        // Spawn two shop stands + two projectiles + one leftover enemy
        net.Push(new EntitySpawn
        {
            Entities =
            {
                new EntityState { EntityId = 60, Type = EntityType.EntityShopStand, ShopItemConfigId = 5, ShopPrice = 35 },
                new EntityState { EntityId = 61, Type = EntityType.EntityProjectile, ConfigId = 4 },
                new EntityState { EntityId = 62, Type = EntityType.EntityShopStand, ShopItemConfigId = 103, ShopPrice = 50 },
                new EntityState { EntityId = 63, Type = EntityType.EntityProjectile, ConfigId = 1 },
                new EntityState { EntityId = 64, Type = EntityType.EntityShopStand, ShopItemConfigId = 6, ShopPrice = 35 },
            }
        });

        // 1. Real shop purchase -> DESPAWN_CONSUMED allows shop purchase VFX
        net.Push(new EntityDespawn { EntityIds = { 62 }, Reason = DespawnReason.DespawnConsumed });
        // 2. Real projectile impact -> DESPAWN_KILLED allows projectile impact VFX
        net.Push(new EntityDespawn { EntityIds = { 63 }, Reason = DespawnReason.DespawnKilled });
        // 3. Real server room-transition packet order: EntityDespawn(DESPAWN_ROOM_CLEANUP) arrives BEFORE RoomTransition
        net.Push(new EntityDespawn { EntityIds = { 60, 61 }, Reason = DespawnReason.DespawnRoomCleanup });
        // 4. Followed by RoomTransition which sweeps any remaining entity (64) with DESPAWN_ROOM_CLEANUP
        net.Push(new RoomTransition
        {
            MapId = 1, NodeId = 1, DoorsMask = DungeonDoorMask.East, EntryDir = DungeonDoorMask.East,
            MajorStage = 1, MinorStage = 2, RoomRole = (uint)DungeonRoomRole.Start, TransitionSeq = 2,
        });

        Assert.Equal(5, despawns.Count);

        Assert.Equal((62u, 0ul, DespawnReason.DespawnConsumed, false), despawns[0]);
        Assert.True(BattleWorld.ShouldSpawnShopPurchaseVfx(clearingEntities: false, despawns[0].Reason));

        Assert.Equal((63u, 0ul, DespawnReason.DespawnKilled, false), despawns[1]);
        Assert.True(BattleWorld.ShouldSpawnProjectileImpactVfx(clearingEntities: false, despawns[1].Reason));

        // Even though IsTransitioningRoom is false when EntityDespawn arrives before RoomTransition,
        // DespawnRoomCleanup explicitly suppresses both shop purchase and projectile impact VFX.
        Assert.Equal((60u, 0ul, DespawnReason.DespawnRoomCleanup, false), despawns[2]);
        Assert.False(BattleWorld.ShouldSpawnShopPurchaseVfx(clearingEntities: false, despawns[2].Reason));

        Assert.Equal((61u, 0ul, DespawnReason.DespawnRoomCleanup, false), despawns[3]);
        Assert.False(BattleWorld.ShouldSpawnProjectileImpactVfx(clearingEntities: false, despawns[3].Reason));

        Assert.Equal((64u, 0ul, DespawnReason.DespawnRoomCleanup, true), despawns[4]);
        Assert.False(BattleWorld.ShouldSpawnShopPurchaseVfx(clearingEntities: false, despawns[4].Reason));
        Assert.False(BattleWorld.ShouldSpawnShopPurchaseVfx(clearingEntities: true, DespawnReason.DespawnConsumed));
        Assert.False(BattleWorld.ShouldSpawnProjectileImpactVfx(clearingEntities: true, DespawnReason.DespawnKilled));

        // 5. Snapshot fallback removal passes DespawnKilled, never falsely triggering shop purchase VFX
        net.Push(new EntitySpawn
        {
            Entities = { new EntityState { EntityId = 70, Type = EntityType.EntityShopStand, ShopItemConfigId = 1, ShopPrice = 15 } }
        });
        net.Push(new Snapshot { Tick = 5 });
        Assert.Equal(6, despawns.Count);
        Assert.Equal(DespawnReason.DespawnKilled, despawns[5].Reason);
        Assert.False(BattleWorld.ShouldSpawnShopPurchaseVfx(clearingEntities: false, despawns[5].Reason));
    }

    [Fact]
    public void BattleSessionClient_FloorLayoutRefreshesMapSequenceAndTotalRooms_AcrossMinorStages()
    {
        var net = new FakeNetwork { Uid = 2001 };
        using var session = new BattleSessionClient(net);

        var stage1Layout = new FloorLayout
        {
            MajorStage = 1,
            MinorStage = 1,
            TotalMinorStages = 3,
            CurrentNodeId = 1,
            Nodes =
            {
                new FloorNodeMeta { NodeId = 1, GridX = 2, GridY = 2, MapId = 1, Role = (uint)DungeonRoomRole.Start, DoorsMask = DungeonDoorMask.East, Visited = true, Cleared = true },
                new FloorNodeMeta { NodeId = 2, GridX = 3, GridY = 2, MapId = 2, Role = (uint)DungeonRoomRole.Normal, DoorsMask = DungeonDoorMask.West | DungeonDoorMask.East },
                new FloorNodeMeta { NodeId = 3, GridX = 4, GridY = 2, MapId = 10, Role = (uint)DungeonRoomRole.Shop, DoorsMask = DungeonDoorMask.West | DungeonDoorMask.North },
                new FloorNodeMeta { NodeId = 4, GridX = 4, GridY = 3, MapId = 11, Role = (uint)DungeonRoomRole.Ore, DoorsMask = DungeonDoorMask.South | DungeonDoorMask.East },
                new FloorNodeMeta { NodeId = 5, GridX = 5, GridY = 3, MapId = 12, Role = (uint)DungeonRoomRole.Portal, DoorsMask = DungeonDoorMask.West },
            },
        };

        // Even if GameStart carried stale 4-room linear IDs, 1-1 FloorLayout synchronizes MapSequence & TotalRooms
        session.Start(
            new GameStart { Seed = 202, MapIds = { 1u, 2u, 3u, 9u } },
            new RoomTransition { MapId = 1, NodeId = 1, DoorsMask = DungeonDoorMask.East, MajorStage = 1, MinorStage = 1, TransitionSeq = 1 },
            stage1Layout);

        Assert.Equal(1u, session.MajorStage);
        Assert.Equal(1u, session.MinorStage);
        Assert.Equal(5u, session.TotalRooms);
        Assert.Equal(new uint[] { 1, 2, 10, 11, 12 }, session.MapSequence);

        // Advance to 1-2 with a new 6-node FloorLayout -> MapSequence & TotalRooms update in lockstep
        var stage2Layout = new FloorLayout
        {
            MajorStage = 1,
            MinorStage = 2,
            TotalMinorStages = 3,
            CurrentNodeId = 1,
            Nodes =
            {
                new FloorNodeMeta { NodeId = 1, GridX = 2, GridY = 2, MapId = 1, Role = (uint)DungeonRoomRole.Start, DoorsMask = DungeonDoorMask.North, Visited = true, Cleared = true },
                new FloorNodeMeta { NodeId = 2, GridX = 2, GridY = 3, MapId = 4, Role = (uint)DungeonRoomRole.Normal, DoorsMask = DungeonDoorMask.South | DungeonDoorMask.East },
                new FloorNodeMeta { NodeId = 3, GridX = 3, GridY = 3, MapId = 5, Role = (uint)DungeonRoomRole.Normal, DoorsMask = DungeonDoorMask.West | DungeonDoorMask.East },
                new FloorNodeMeta { NodeId = 4, GridX = 4, GridY = 3, MapId = 10, Role = (uint)DungeonRoomRole.Shop, DoorsMask = DungeonDoorMask.West | DungeonDoorMask.South },
                new FloorNodeMeta { NodeId = 5, GridX = 4, GridY = 2, MapId = 11, Role = (uint)DungeonRoomRole.Ore, DoorsMask = DungeonDoorMask.North | DungeonDoorMask.East },
                new FloorNodeMeta { NodeId = 6, GridX = 5, GridY = 2, MapId = 12, Role = (uint)DungeonRoomRole.Portal, DoorsMask = DungeonDoorMask.West },
            },
        };
        net.Push(stage2Layout);

        Assert.Equal(1u, session.MajorStage);
        Assert.Equal(2u, session.MinorStage);
        Assert.Equal(6u, session.TotalRooms);
        Assert.Equal(new uint[] { 1, 4, 5, 10, 11, 12 }, session.MapSequence);
    }

    [Fact]
    public void BattleTransitionGuard_CachesDoorStateAndReplaysInOrder_PreventsPermanentLockedDoor()
    {
        var net = new FakeNetwork { Uid = 2001 };
        var ctx = new ProcedureContext();
        using var guard = new BattleTransitionGuard(net, ctx);

        ctx.PendingGameStart = new GameStart { Seed = 303 };

        var layout = new FloorLayout
        {
            MajorStage = 1,
            MinorStage = 1,
            TotalMinorStages = 3,
            CurrentNodeId = 1,
            Nodes =
            {
                new FloorNodeMeta { NodeId = 1, GridX = 2, GridY = 2, MapId = 1, Role = (uint)DungeonRoomRole.Start, DoorsMask = DungeonDoorMask.East, Visited = true, Cleared = true },
                new FloorNodeMeta { NodeId = 2, GridX = 3, GridY = 2, MapId = 2, Role = (uint)DungeonRoomRole.Normal, DoorsMask = DungeonDoorMask.West },
            },
        };

        // Simulate 3s scene-load timeout: FloorLayout -> RoomTransition -> DoorState(DOOR_OPEN) all arrive before ProcedureBattle.OnEnter
        net.Push(layout);
        net.Push(new RoomTransition
        {
            MapId = 1, NodeId = 1, DoorsMask = DungeonDoorMask.East,
            MajorStage = 1, MinorStage = 1, RoomRole = (uint)DungeonRoomRole.Start, TransitionSeq = 1,
        });
        net.Push(new DoorState { State = DoorStateValue.DoorOpen });

        Assert.NotNull(ctx.PendingDoorState);
        Assert.Equal(DoorStateValue.DoorOpen, ctx.PendingDoorState!.State);

        // A subsequent RoomTransition during transition clears stale PendingDoorState so rooms never cross-contaminate
        net.Push(new RoomTransition
        {
            MapId = 2, NodeId = 2, DoorsMask = DungeonDoorMask.West, EntryDir = DungeonDoorMask.West,
            MajorStage = 1, MinorStage = 1, RoomRole = (uint)DungeonRoomRole.Normal, TransitionSeq = 2,
        });
        Assert.Null(ctx.PendingDoorState);

        // New DoorState(DOOR_OPEN) for the current transition is cached cleanly
        net.Push(new DoorState { State = DoorStateValue.DoorOpen });
        Assert.NotNull(ctx.PendingDoorState);
        Assert.Equal(DoorStateValue.DoorOpen, ctx.PendingDoorState!.State);

        // Hand off to BattleSessionClient in ProcedureBattle.OnEnter order: FloorLayout -> RoomTransition -> DoorState
        var pendingStart = ctx.PendingGameStart;
        var pendingTransition = ctx.PendingRoomTransition;
        var pendingFloorLayout = ctx.PendingFloorLayout;
        var pendingDoorState = ctx.PendingDoorState;
        ctx.ClearBattleTransitionState();
        Assert.Null(ctx.PendingDoorState);

        guard.IsBattleActive = true;
        using var session = new BattleSessionClient(net);
        var doorEvents = new List<DoorStateValue>();
        session.DoorStateChanged += doorEvents.Add;

        session.Start(pendingStart, pendingTransition, pendingFloorLayout, pendingDoorState);

        Assert.True(session.DoorOpen);
        Assert.Equal(new[] { DoorStateValue.DoorOpen }, doorEvents);
        Assert.Equal(2u, session.CurrentMapId);
        Assert.Equal(2u, session.CurrentTransitionSeq);

        // While battle active, guard ignores incoming DoorState
        net.Push(new DoorState { State = DoorStateValue.DoorLocked });
        Assert.Null(ctx.PendingDoorState);
        Assert.False(session.DoorOpen);

        // Abort path also clears PendingDoorState
        guard.IsBattleActive = false;
        ctx.PendingGameStart = new GameStart { Seed = 304 };
        net.Push(new DoorState { State = DoorStateValue.DoorOpen });
        Assert.NotNull(ctx.PendingDoorState);
        net.Disconnect("dropped");
        Assert.True(guard.TryConsumeAbortReason(out _));
        Assert.Null(ctx.PendingDoorState);
    }

    // ---------------------------------------------------------------- Shop Potions & Ore Prompt Formatting

    [Theory]
    [InlineData(GameCatalog.PickupConfigSmallHealth, 15u, "小生命药水", "+30 HP")]
    [InlineData(GameCatalog.PickupConfigLargeHealth, 35u, "大生命药水", "+70 HP")]
    [InlineData(GameCatalog.PickupConfigSmallEnergy, 15u, "小能量药水", "+60 能量")]
    [InlineData(GameCatalog.PickupConfigLargeEnergy, 35u, "大能量药水", "+150 能量")]
    [InlineData(GameCatalog.PickupConfigRestorePotion, 45u, "复原药水", "恢复 +40 HP · +80 能量")]
    public void GroundPromptFormatter_FormatsAllDungeonShopPotions(
        uint itemConfigId, uint price, string expectedTitle, string expectedEffect)
    {
        var stand = new EntityState
        {
            EntityId = 100 + itemConfigId,
            Type = EntityType.EntityShopStand,
            ShopItemConfigId = itemConfigId,
            ShopPrice = price,
        };

        Assert.True(GroundPromptFormatter.TryFormat(stand, out var prompt));
        Assert.Equal(PrimaryInteractKind.Buy, prompt.InteractKind);
        Assert.Equal(expectedTitle, prompt.Title);
        Assert.Contains(expectedEffect, prompt.Detail);
        Assert.Contains($"{price} 金币", prompt.Detail);
        Assert.Equal(price, prompt.Price);
    }

    [Fact]
    public void GroundPromptFormatter_FormatsLargePotionsAndEnergyPotionsAsGroundPickups()
    {
        foreach (var id in new[]
        {
            GameCatalog.PickupConfigSmallHealth,
            GameCatalog.PickupConfigLargeHealth,
            GameCatalog.PickupConfigSmallEnergy,
            GameCatalog.PickupConfigLargeEnergy,
            GameCatalog.PickupConfigRestorePotion,
        })
        {
            var drop = new EntityState { EntityId = 300 + id, Type = EntityType.EntityPickup, ConfigId = id };
            Assert.True(GroundPromptFormatter.TryFormat(drop, out var prompt));
            Assert.Equal(PrimaryInteractKind.Pickup, prompt.InteractKind);
            Assert.False(string.IsNullOrWhiteSpace(prompt.Title));
            Assert.False(string.IsNullOrWhiteSpace(prompt.Detail));
        }
    }
}
