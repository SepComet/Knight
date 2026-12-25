#nullable enable
using System;
using System.IO;
using SepCore.Battle;
using SepCore.Definition;
using Xunit;

namespace SepCore.Tests;

public sealed class P1EnemyOverlayCleanupTests
{
    [Fact]
    public void Planner_NoneActive_DisablesAllOverlaysAndFullCircleArcs()
    {
        var plan = EnemyOverlayVisualPlanner.Resolve(
            isElite: false,
            isPhase2: false,
            isInvulnerable: false,
            bossMechFlags: 0u);

        Assert.False(plan.ShowEliteCrown);
        Assert.Equal(0, plan.Phase2EmberCount);
        Assert.False(plan.ShowDirectionalFrontShield);
        Assert.False(plan.ShowRearWeakpointCore);
        Assert.False(plan.ShowInvulnerableHex);
        Assert.Equal(0, plan.TotemOrbitPlateCount);
        Assert.False(plan.ShowVulnerableCrown);
        Assert.Equal(0, plan.EnragedSparkCount);
        Assert.False(plan.UsesFullCircleArcs);
    }

    [Fact]
    public void Planner_AllFlagsActive_ReturnsExpectedPixelCountsAndZeroFullCircleArcs()
    {
        var allMechs =
            (uint)BossMechFlag.BossMechFrontShield
            | (uint)BossMechFlag.BossMechBackWeakpoint
            | (uint)BossMechFlag.BossMechTotemLinked
            | (uint)BossMechFlag.BossMechVulnerable
            | (uint)BossMechFlag.BossMechEnraged;

        var plan = EnemyOverlayVisualPlanner.Resolve(
            isElite: true,
            isPhase2: true,
            isInvulnerable: true,
            bossMechFlags: allMechs);

        Assert.True(plan.ShowEliteCrown);
        Assert.Equal(4, plan.Phase2EmberCount);
        Assert.True(plan.ShowDirectionalFrontShield);
        Assert.True(plan.ShowRearWeakpointCore);
        Assert.True(plan.ShowInvulnerableHex);
        Assert.Equal(4, plan.TotemOrbitPlateCount);
        Assert.True(plan.ShowVulnerableCrown);
        Assert.Equal(6, plan.EnragedSparkCount);
        Assert.False(plan.UsesFullCircleArcs);
    }

    [Theory]
    [InlineData(true, false, false, 0u, true, 0, false, false, false, 0, false, 0)]
    [InlineData(false, true, false, 0u, false, 4, false, false, false, 0, false, 0)]
    [InlineData(false, false, true, 0u, false, 0, false, false, true, 0, false, 0)]
    [InlineData(false, false, false, (uint)BossMechFlag.BossMechFrontShield, false, 0, true, false, false, 0, false, 0)]
    [InlineData(false, false, false, (uint)BossMechFlag.BossMechBackWeakpoint, false, 0, false, true, false, 0, false, 0)]
    [InlineData(false, false, false, (uint)BossMechFlag.BossMechTotemLinked, false, 0, false, false, false, 4, false, 0)]
    [InlineData(false, false, false, (uint)BossMechFlag.BossMechVulnerable, false, 0, false, false, false, 0, true, 0)]
    [InlineData(false, false, false, (uint)BossMechFlag.BossMechEnraged, false, 0, false, false, false, 0, false, 6)]
    public void Planner_IndividualFlags_MapIndependently(
        bool isElite,
        bool isPhase2,
        bool isInvulnerable,
        uint mechFlags,
        bool expectEliteCrown,
        int expectPhase2Embers,
        bool expectFrontShield,
        bool expectRearWeakpoint,
        bool expectInvulnerableHex,
        int expectTotemPlates,
        bool expectVulnerableCrown,
        int expectEnragedSparks)
    {
        var plan = EnemyOverlayVisualPlanner.Resolve(isElite, isPhase2, isInvulnerable, mechFlags);

        Assert.Equal(expectEliteCrown, plan.ShowEliteCrown);
        Assert.Equal(expectPhase2Embers, plan.Phase2EmberCount);
        Assert.Equal(expectFrontShield, plan.ShowDirectionalFrontShield);
        Assert.Equal(expectRearWeakpoint, plan.ShowRearWeakpointCore);
        Assert.Equal(expectInvulnerableHex, plan.ShowInvulnerableHex);
        Assert.Equal(expectTotemPlates, plan.TotemOrbitPlateCount);
        Assert.Equal(expectVulnerableCrown, plan.ShowVulnerableCrown);
        Assert.Equal(expectEnragedSparks, plan.EnragedSparkCount);
        Assert.False(plan.UsesFullCircleArcs);
    }

    [Fact]
    public void BattleEnemyViewSource_ContainsZeroDrawCircleZeroFullCircleArcAndNoDrawDiamond()
    {
        var repoRoot = FindRepoRoot();
        var sourcePath = Path.Combine(repoRoot, "Knight-Client", "Scripts", "Battle", "BattleEnemyView.cs");
        Assert.True(File.Exists(sourcePath), $"Expected file at {sourcePath}");

        var source = File.ReadAllText(sourcePath);

        Assert.DoesNotContain("DrawCircle(", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawDiamond", source, StringComparison.Ordinal);

        var lines = source.Split('\n');
        var drawArcCount = 0;
        for (var i = 0; i < lines.Length; i++)
        {
            if (lines[i].Contains("DrawArc(", StringComparison.Ordinal))
            {
                drawArcCount++;
                Assert.DoesNotContain("Mathf.Tau", lines[i], StringComparison.Ordinal);
                if (i + 1 < lines.Length)
                    Assert.DoesNotContain("Mathf.Tau", lines[i + 1], StringComparison.Ordinal);
            }
        }

        // Only the 2 directional BossMechFrontShield arcs (gold trim + silver face) remain.
        Assert.Equal(2, drawArcCount);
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
