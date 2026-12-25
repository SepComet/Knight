#nullable enable
using System;
using System.IO;
using SepCore.Battle;
using Xunit;

namespace SepCore.Tests;

public sealed class P2ProjectilePixelTests
{
    [Theory]
    [InlineData(1u, ProjectilePixelShape.Slug)]
    [InlineData(2u, ProjectilePixelShape.Pellet)]
    [InlineData(3u, ProjectilePixelShape.Slug)]
    [InlineData(4u, ProjectilePixelShape.HeavyShell)]
    [InlineData(5u, ProjectilePixelShape.LongDart)]
    [InlineData(6u, ProjectilePixelShape.Slug)]
    [InlineData(7u, ProjectilePixelShape.Orb)]
    [InlineData(8u, ProjectilePixelShape.Slug)]
    [InlineData(9u, ProjectilePixelShape.Orb)]
    [InlineData(10u, ProjectilePixelShape.Slug)]
    [InlineData(11u, ProjectilePixelShape.Orb)]
    [InlineData(12u, ProjectilePixelShape.Orb)]
    [InlineData(13u, ProjectilePixelShape.LongDart)]
    [InlineData(14u, ProjectilePixelShape.Orb)]
    [InlineData(15u, ProjectilePixelShape.Orb)]
    [InlineData(16u, ProjectilePixelShape.Orb)]
    [InlineData(17u, ProjectilePixelShape.Arrow)]
    [InlineData(18u, ProjectilePixelShape.Slug)]
    [InlineData(19u, ProjectilePixelShape.FrostCrystal)]
    [InlineData(20u, ProjectilePixelShape.SpinningGlaive)]
    [InlineData(21u, ProjectilePixelShape.GroundMine)]
    [InlineData(22u, ProjectilePixelShape.CrossBolt)]
    [InlineData(23u, ProjectilePixelShape.HeavyShell)]
    [InlineData(24u, ProjectilePixelShape.Orb)]
    public void Resolver_MapsAllProjectileIds_WithoutRibbonOrVectorRings(
        uint configId,
        ProjectilePixelShape expectedShape)
    {
        var spec = ProjectilePixelVisualResolver.Resolve(configId, ProjectileVisualStyle.None);
        Assert.Equal(expectedShape, spec.Shape);
        Assert.False(spec.UsesRibbonTrail);
        Assert.False(spec.UsesVectorRings);
    }

    [Theory]
    [InlineData(1u)]
    [InlineData(2u)]
    [InlineData(3u)]
    [InlineData(6u)]
    [InlineData(8u)]
    [InlineData(10u)]
    [InlineData(11u)]
    [InlineData(14u)]
    [InlineData(15u)]
    [InlineData(19u)]
    [InlineData(21u)]
    public void Resolver_UnenhancedRegular_HasZeroTrailCrumbsAndWakeSparks(uint configId)
    {
        var spec = ProjectilePixelVisualResolver.Resolve(configId, ProjectileVisualStyle.None);
        Assert.Equal(0, spec.TrailCrumbCount);
        Assert.Equal(0, spec.EnhanceWakeSparkCount);
    }

    [Theory]
    [InlineData(4u)]
    [InlineData(5u)]
    [InlineData(7u)]
    [InlineData(13u)]
    [InlineData(17u)]
    [InlineData(23u)]
    [InlineData(24u)]
    public void Resolver_UnenhancedHeavyOrSpecial_HasTwoTrailCrumbsAndNoWakeSparks(uint configId)
    {
        var spec = ProjectilePixelVisualResolver.Resolve(configId, ProjectileVisualStyle.None);
        Assert.Equal(2, spec.TrailCrumbCount);
        Assert.Equal(0, spec.EnhanceWakeSparkCount);
    }

    [Theory]
    [InlineData(ProjectileVisualStyle.Flame, 3, 2)]
    [InlineData(ProjectileVisualStyle.Arcane, 3, 2)]
    [InlineData(ProjectileVisualStyle.Thunder, 3, 2)]
    [InlineData(ProjectileVisualStyle.Deflected, 3, 2)]
    [InlineData(ProjectileVisualStyle.FlameArcane, 3, 3)]
    [InlineData(ProjectileVisualStyle.FlameThunder, 3, 3)]
    [InlineData(ProjectileVisualStyle.ArcaneThunder, 3, 3)]
    [InlineData(ProjectileVisualStyle.TriElement, 3, 3)]
    public void Resolver_EnhancedProjectiles_UsePixelCrumbsAndElementWakeSparks(
        ProjectileVisualStyle style,
        int expectedCrumbs,
        int expectedSparks)
    {
        var spec = ProjectilePixelVisualResolver.Resolve(8u, style);
        Assert.Equal(expectedCrumbs, spec.TrailCrumbCount);
        Assert.Equal(expectedSparks, spec.EnhanceWakeSparkCount);
        Assert.False(spec.UsesRibbonTrail);
        Assert.False(spec.UsesVectorRings);
    }

    [Fact]
    public void Resolver_GroundMine_IgnoresEnhancementTrailAndWakeSparks()
    {
        var spec = ProjectilePixelVisualResolver.Resolve(21u, ProjectileVisualStyle.TriElement);
        Assert.Equal(ProjectilePixelShape.GroundMine, spec.Shape);
        Assert.Equal(0, spec.TrailCrumbCount);
        Assert.Equal(0, spec.EnhanceWakeSparkCount);
        Assert.False(spec.UsesRibbonTrail);
        Assert.False(spec.UsesVectorRings);
    }

    [Fact]
    public void BattleProjectileViewSource_HasZeroDrawArcDrawCircleAndLine2D()
    {
        var repoRoot = FindRepoRoot();
        var sourcePath = Path.Combine(repoRoot, "Knight-Client", "Scripts", "Battle", "BattleProjectileView.cs");
        Assert.True(File.Exists(sourcePath), $"Expected file at {sourcePath}");

        var source = File.ReadAllText(sourcePath);

        Assert.DoesNotContain("DrawArc(", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawCircle(", source, StringComparison.Ordinal);
        Assert.DoesNotContain("Line2D", source, StringComparison.Ordinal);
    }

    private static string FindRepoRoot()
    {
        var dir = AppContext.BaseDirectory;
        while (!string.IsNullOrEmpty(dir))
        {
            if (Directory.Exists(Path.Combine(dir, "Knight-Client")) &&
                Directory.Exists(Path.Combine(dir, "Knight-Client.Tests")))
            {
                return dir;
            }
            dir = Directory.GetParent(dir)?.FullName;
        }
        throw new DirectoryNotFoundException("Could not locate Knight repository root.");
    }
}
