namespace SepCore.Map;

/// <summary>房间角色，数值与服务端 RoomRole / room_layouts.json 的 role 字段一致（契约 §3）。</summary>
public enum RoomRole
{
    Start = 0,
    Normal = 1,
    Supply = 2,
    Elite = 3,
    Boss = 4,
    Shop = 5,
    Ore = 6,
    Portal = 7,
}

/// <summary>门方向。数值 = 协议 doors_mask 位（N=1, S=2, E=4, W=8）。</summary>
public enum DoorDirection
{
    N = 1,
    S = 2,
    E = 4,
    W = 8,
}

/// <summary>门洞三态视觉表现：无邻居实墙（Sealed）、战斗锁门地刺（Closed）、已开启通行（Open）。</summary>
public enum DoorVisualState
{
    Sealed = 0,
    Closed = 1,
    Open = 2,
}

/// <summary>房间点位种类（契约 §6）。</summary>
public enum MapMarkerKind
{
    EntryStart = 0,
    EntryN = 1,
    EntryS = 2,
    EntryE = 3,
    EntryW = 4,
    Enemy = 5,
    Pickup = 6,
    ShopStand = 7,
    Ore = 8,
    PortalZone = 9,
    RewardChest = 10,
}
