namespace SepCore.Map;

/// <summary>
/// 房间网格常量与坐标换算（契约 §2）。纯 C#，不依赖 Godot，可被烘焙器与单元测试共用。
/// 世界：单位 tile，+X 右、+Y 上；Godot：房间根原点 = 左上角，1 tile = 32 px，+Y 下。
/// </summary>
public static class RoomGrid
{
    public const int DefaultWidth = 30;
    public const int DefaultHeight = 20;
    public const int Width = DefaultWidth;
    public const int Height = DefaultHeight;
    public const int MinWidth = 14;
    public const int MinHeight = 12;
    public const int TilePixels = 32;
    public const int SourceTilePixels = 16;
    public const int SnapPixels = 8;

    /// <summary>门洞宽度（世界格）。</summary>
    public const int DoorWidth = 2;

    /// <summary>N/S 门洞世界 X 起点：占 x∈[width/2-1, width/2+1)。</summary>
    public static int DoorSpanMinNS(int width) => width / 2 - 1;

    /// <summary>E/W 门洞世界 Y 起点：占 y∈[height/2-1, height/2+1)。</summary>
    public static int DoorSpanMinEW(int height) => height / 2 - 1;

    /// <summary>Godot 行号 i → 世界 y。</summary>
    public static int WorldYOfRow(int row, int height) => height - 1 - row;

    /// <summary>Godot 行号 i → 世界 y（默认高度 20）。</summary>
    public static int WorldYOfRow(int row) => WorldYOfRow(row, DefaultHeight);

    /// <summary>Godot 像素 → 世界坐标。</summary>
    public static (double X, double Y) PixelToWorld(double px, double py, int height) => (px / TilePixels, height - py / TilePixels);

    /// <summary>Godot 像素 → 世界坐标（默认高度 20）。</summary>
    public static (double X, double Y) PixelToWorld(double px, double py) => PixelToWorld(px, py, DefaultHeight);

    /// <summary>世界坐标 → Godot 像素。</summary>
    public static (double X, double Y) WorldToPixel(double wx, double wy, int height) => (wx * TilePixels, (height - wy) * TilePixels);

    /// <summary>世界坐标 → Godot 像素（默认高度 20）。</summary>
    public static (double X, double Y) WorldToPixel(double wx, double wy) => WorldToPixel(wx, wy, DefaultHeight);
}
