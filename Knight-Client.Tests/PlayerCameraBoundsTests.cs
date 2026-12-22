#nullable enable
using Godot;
using SepCore.Gameplay.Player;
using Xunit;

namespace SepCore.Tests;

/// <summary>
/// 小房间居中与大房间贴边边界逻辑单元测试（<see cref="PlayerCamera"/> 纯静态方法）。
/// </summary>
public sealed class PlayerCameraBoundsTests
{
    [Fact]
    public void SmallRoom_18x14_HalfWideViewport_CentersXAndClampsY()
    {
        // 18x14 tiles = 576x448 px; 1280x720 at zoom=2 -> visible 640x360 (halfView 320x180)
        var room = new Rect2(0f, 0f, 576f, 448f);
        var halfView = new Vector2(320f, 180f);

        var limits = PlayerCamera.ComputeEffectiveLimits(room, halfView);
        Assert.Equal(-PlayerCamera.UnboundedLimit, limits.Left);
        Assert.Equal(PlayerCamera.UnboundedLimit, limits.Right);
        Assert.Equal(0, limits.Top);
        Assert.Equal(448, limits.Bottom);

        // Regardless of player X, camera stays centered horizontally at 288
        var nearLeft = PlayerCamera.ClampPositionToBounds(new Vector2(32f, 32f), room, halfView);
        Assert.Equal(288f, nearLeft.X, 3);
        Assert.Equal(180f, nearLeft.Y, 3);

        var nearRight = PlayerCamera.ClampPositionToBounds(new Vector2(544f, 430f), room, halfView);
        Assert.Equal(288f, nearRight.X, 3);
        Assert.Equal(268f, nearRight.Y, 3);
    }

    [Fact]
    public void SmallRoom_18x14_SmallerThanViewportOnBothAxes_UnboundsBothAndCenters()
    {
        // 18x14 tiles = 576x448 px; 1280x720 at zoom=1 -> visible 1280x720 (halfView 640x360)
        var room = new Rect2(0f, 0f, 576f, 448f);
        var halfView = new Vector2(640f, 360f);

        var limits = PlayerCamera.ComputeEffectiveLimits(room, halfView);
        Assert.Equal(-PlayerCamera.UnboundedLimit, limits.Left);
        Assert.Equal(PlayerCamera.UnboundedLimit, limits.Right);
        Assert.Equal(-PlayerCamera.UnboundedLimit, limits.Top);
        Assert.Equal(PlayerCamera.UnboundedLimit, limits.Bottom);

        var clamped = PlayerCamera.ClampPositionToBounds(new Vector2(0f, 0f), room, halfView);
        Assert.Equal(288f, clamped.X, 3);
        Assert.Equal(224f, clamped.Y, 3);

        var clampedFar = PlayerCamera.ClampPositionToBounds(new Vector2(999f, 999f), room, halfView);
        Assert.Equal(288f, clampedFar.X, 3);
        Assert.Equal(224f, clampedFar.Y, 3);
    }

    [Fact]
    public void LargeRoom_30x20_ClampsBothAxesAndKeepsNativeLimits()
    {
        // 30x20 tiles = 960x640 px; visible 640x360 (halfView 320x180)
        var room = new Rect2(0f, 0f, 960f, 640f);
        var halfView = new Vector2(320f, 180f);

        var limits = PlayerCamera.ComputeEffectiveLimits(room, halfView);
        Assert.Equal(0, limits.Left);
        Assert.Equal(960, limits.Right);
        Assert.Equal(0, limits.Top);
        Assert.Equal(640, limits.Bottom);

        Assert.Equal(new Vector2(320f, 180f), PlayerCamera.ClampPositionToBounds(new Vector2(50f, 40f), room, halfView));
        Assert.Equal(new Vector2(640f, 460f), PlayerCamera.ClampPositionToBounds(new Vector2(920f, 620f), room, halfView));
        Assert.Equal(new Vector2(480f, 320f), PlayerCamera.ClampPositionToBounds(new Vector2(480f, 320f), room, halfView));
    }

    [Fact]
    public void ExactMatchOrUnknownViewport_UnboundsNativeLimitsWithoutPinning()
    {
        var room = new Rect2(0f, 0f, 640f, 360f);

        var exact = PlayerCamera.ComputeEffectiveLimits(room, new Vector2(320f, 180f));
        Assert.Equal(-PlayerCamera.UnboundedLimit, exact.Left);
        Assert.Equal(PlayerCamera.UnboundedLimit, exact.Right);
        Assert.Equal(-PlayerCamera.UnboundedLimit, exact.Top);
        Assert.Equal(PlayerCamera.UnboundedLimit, exact.Bottom);

        var zeroView = PlayerCamera.ComputeEffectiveLimits(room, Vector2.Zero);
        Assert.Equal(-PlayerCamera.UnboundedLimit, zeroView.Left);
        Assert.Equal(PlayerCamera.UnboundedLimit, zeroView.Right);
        Assert.Equal(-PlayerCamera.UnboundedLimit, zeroView.Top);
        Assert.Equal(PlayerCamera.UnboundedLimit, zeroView.Bottom);
    }

    [Fact]
    public void OffsetSmallRoom_CentersOnRoomCenter()
    {
        var room = new Rect2(100f, 50f, 576f, 448f);
        var halfView = new Vector2(400f, 300f);

        var clamped = PlayerCamera.ClampPositionToBounds(new Vector2(100f, 50f), room, halfView);
        Assert.Equal(388f, clamped.X, 3);
        Assert.Equal(274f, clamped.Y, 3);
    }
}
