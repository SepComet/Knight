#nullable enable
using System;
using System.IO;
using SepCore.Battle;
using Xunit;

namespace SepCore.Tests;

public class P1VfxDeRingTests
{
    private static string FindRepoRoot()
    {
        var dir = new DirectoryInfo(AppContext.BaseDirectory);
        while (dir != null)
        {
            if (File.Exists(Path.Combine(dir.FullName, "Knight-Client", "Knight-Client.csproj")))
                return dir.FullName;
            dir = dir.Parent;
        }
        throw new DirectoryNotFoundException("Could not locate repository root containing Knight-Client/Knight-Client.csproj.");
    }

    [Fact]
    public void BattleVfxAndAudio_ContainsNoExpandingRingNodeOrSpawnRingEffect()
    {
        var path = Path.Combine(FindRepoRoot(), "Knight-Client", "Scripts", "Battle", "BattleVfxAndAudio.cs");
        Assert.True(File.Exists(path), $"Expected file at {path}");

        var source = File.ReadAllText(path);
        Assert.DoesNotContain("ExpandingRingNode", source, StringComparison.Ordinal);
        Assert.DoesNotContain("SpawnRingEffect", source, StringComparison.Ordinal);
    }

    [Fact]
    public void BattleVfxAndAudio_NewFxSpriteSheetsExist()
    {
        var fxRoot = Path.Combine(FindRepoRoot(), "Knight-Client", "Textures", "Ninja Adventure - Asset Pack", "FX");
        Assert.True(File.Exists(Path.Combine(fxRoot, "Magic", "Circle", "SpriteSheetWhite.png")));
        Assert.True(File.Exists(Path.Combine(fxRoot, "Magic", "Spark", "SpriteSheet.png")));
        Assert.True(File.Exists(Path.Combine(fxRoot, "Smoke", "SmokeCircular", "SpriteSheet.png")));
    }

    [Fact]
    public void BattleVfxAndAudio_ImpactSmokeScaleConstantsPreserved()
    {
        Assert.Equal(0.75f, BattleVfxAndAudio.BulletImpactSmokeScale);
        Assert.Equal(1.35f, BattleVfxAndAudio.ExplosiveImpactSmokeScale);
    }
}
