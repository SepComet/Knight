#nullable enable
namespace SepCore.Battle;

/// <summary>
/// 全局像素倍数规则（契约 Docs/room-layout-bake.md §6）：1 源像素 = 2 世界像素。
/// TileMapLayer、角色、敌人、掉落、商店展台与序列帧特效统一使用该倍数，禁止按配置做非整数缩放。
/// </summary>
public static class BattlePixelScale
{
    public const float Sprite = 2f;
}
