#nullable enable
using System;
using System.IO;
using SepCore.Battle;
using Xunit;

namespace SepCore.Tests;

public class P1PickupVisualCleanupTests
{
    private static string ClientRootDir => Path.GetFullPath(Path.Combine(
        AppContext.BaseDirectory,
        "..", "..", "..", "..",
        "Knight-Client"));

    [Theory]
    [InlineData(0u, true, false, 0, 0, 0, 0)]
    [InlineData(GameCatalog.PickupConfigSmallHealth, true, false, 16, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigRestorePotion, true, false, 16, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigEnergyOrb, false, false, 12, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigEnergyOrb, false, true, 0, 0, 0, 3)]
    [InlineData(GameCatalog.PickupConfigSmallGold, false, false, 12, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigSmallGold, false, true, 0, 0, 0, 3)]
    [InlineData(GameCatalog.PickupConfigLargeGold, false, false, 16, 4, 2, 0)]
    [InlineData(GameCatalog.PickupConfigLargeGold, false, true, 0, 0, 0, 3)]
    [InlineData(GameCatalog.PickupConfigRewardChest, false, false, 22, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigWeaponChest, false, false, 26, 6, 2, 0)]
    [InlineData(GameCatalog.PickupConfigRestorePotion, false, false, 18, 4, 2, 0)]
    [InlineData(GameCatalog.PickupConfigLargeHealth, false, false, 18, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigLargeEnergy, false, false, 18, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigSmallHealth, false, false, 14, 4, 0, 0)]
    [InlineData(GameCatalog.PickupConfigSmallEnergy, false, false, 14, 4, 0, 0)]
    [InlineData(101u, false, false, 22, 4, 2, 0)]
    [InlineData(999u, false, false, 14, 4, 0, 0)]
    public void Resolve_ReturnsExpectedPixelSpecsWithZeroVectorRings(
        uint configId,
        bool isShopStand,
        bool isMagnetizing,
        int expectedShadowW,
        int expectedShadowH,
        int expectedGlints,
        int expectedTrail)
    {
        var spec = PickupGroundVisualResolver.Resolve(configId, isShopStand, isMagnetizing);

        Assert.Equal(expectedShadowW, spec.ShadowWidthPx);
        Assert.Equal(expectedShadowH, spec.ShadowHeightPx);
        Assert.Equal(expectedGlints, spec.GlintPixelCount);
        Assert.Equal(expectedTrail, spec.FlightTrailSquares);
        Assert.False(spec.UsesVectorRings);
    }

    [Fact]
    public void BattlePickupView_ContainsNoDrawArcOrDrawCircleCalls()
    {
        var filePath = Path.Combine(ClientRootDir, "Scripts", "Battle", "BattlePickupView.cs");
        Assert.True(File.Exists(filePath), $"Expected source file at {filePath}");

        var source = File.ReadAllText(filePath);
        Assert.DoesNotContain("DrawArc(", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawCircle(", source, StringComparison.Ordinal);
    }
}
