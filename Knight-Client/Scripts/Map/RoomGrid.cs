namespace SepCore.Map;

/// <summary>
/// 房间网格常量与坐标换算（契约 §2）。纯 C#，不依赖 Godot，可被烘焙器与单元测试共用。
/// 世界：单位 tile，+X 右、+Y 上；Godot：房间根原点 = 左上角，1 tile = 32 px，+Y 下。
/// </summary>
public static class RoomGrid
{
    public const int Width = 30;
    public const int Height = 20;
    public const int TilePixels = 32;
    public const int SourceTilePixels = 16;
    public const int SnapPixels = 8;

    /// <summary>N/S 门洞占 x∈[14,16)，E/W 门洞占 y∈[9,11)（世界格）。</summary>
    public const int DoorSpanMinNS = 14;
    public const int DoorSpanMinEW = 9;
    public const int DoorWidth = 2;

    /// <summary>Godot 行号 i → 世界 y。</summary>
    public static int WorldYOfRow(int row) => Height - 1 - row;

    /// <summary>Godot 像素 → 世界坐标。</summary>
    public static (double X, double Y) PixelToWorld(double px, double py) => (px / TilePixels, Height - py / TilePixels);

    /// <summary>世界坐标 → Godot 像素。</summary>
    public static (double X, double Y) WorldToPixel(double wx, double wy) => (wx * TilePixels, (Height - wy) * TilePixels);
}
