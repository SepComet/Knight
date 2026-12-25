#nullable enable
using System;
using System.IO;
using SepCore.Battle;
using Xunit;

namespace SepCore.Tests;

public class P2WeaponFeelAndGlideTests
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
    public void WeaponShotFeedbackResolver_RemoteShooterAlwaysHasZeroTrauma()
    {
        var (trigger, trauma) = WeaponShotFeedbackResolver.EvaluateDirectShot(
            weaponId: 2u, // Heavy shotgun
            isLocalShooter: false,
            clockSeconds: 1.0,
            lastShooterBurstClockSeconds: -1.0);

        Assert.True(trigger);
        Assert.Equal(0f, trauma);
    }

    [Fact]
    public void WeaponShotFeedbackResolver_CoalescesSixPelletShotgunBurstAndRefiresAfterWindow()
    {
        const uint shotgunId = 2u;
        var lastClock = -1.0;
        var visualTriggers = 0;
        var totalTrauma = 0f;

        // 6 pellets emitted within 10ms (well inside 22ms coalesce window)
        for (var i = 0; i < 6; i++)
        {
            var clock = 10.0 + i * 0.002;
            var (trigger, trauma) = WeaponShotFeedbackResolver.EvaluateDirectShot(
                shotgunId,
                isLocalShooter: true,
                clockSeconds: clock,
                lastShooterBurstClockSeconds: lastClock);
            if (trigger)
            {
                lastClock = clock;
                visualTriggers++;
                totalTrauma += trauma;
            }
        }

        Assert.Equal(1, visualTriggers);
        Assert.Equal(WeaponShotFeedbackResolver.ResolveBaseShotTrauma(shotgunId), totalTrauma, precision: 5);

        // Next burst after coalesce window triggers again
        var (nextTrigger, nextTrauma) = WeaponShotFeedbackResolver.EvaluateDirectShot(
            shotgunId,
            isLocalShooter: true,
            clockSeconds: 10.0 + 0.25,
            lastShooterBurstClockSeconds: lastClock);
        Assert.True(nextTrigger);
        Assert.Equal(WeaponShotFeedbackResolver.ResolveBaseShotTrauma(shotgunId), nextTrauma, precision: 5);
    }

    [Fact]
    public void WeaponShotFeedbackResolver_OrdersTraumaHeavyGtSpecialGtStandardGtMediumGtRapid()
    {
        var heavy = new[] { 2u, 4u, 5u };
        var special = new[] { 7u, 16u, 22u };
        var standard = new[] { 1u, 3u, 8u, 19u, 23u };
        var medium = new[] { 9u, 15u, 18u, 21u };
        var rapid = new[] { 6u, 10u, 17u };

        foreach (var id in heavy)
            Assert.Equal(0.18f, WeaponShotFeedbackResolver.ResolveBaseShotTrauma(id));
        foreach (var id in special)
            Assert.Equal(0.10f, WeaponShotFeedbackResolver.ResolveBaseShotTrauma(id));
        foreach (var id in standard)
            Assert.Equal(0.07f, WeaponShotFeedbackResolver.ResolveBaseShotTrauma(id));
        foreach (var id in medium)
            Assert.Equal(0.04f, WeaponShotFeedbackResolver.ResolveBaseShotTrauma(id));
        foreach (var id in rapid)
            Assert.Equal(0.025f, WeaponShotFeedbackResolver.ResolveBaseShotTrauma(id));

        Assert.True(WeaponShotFeedbackResolver.ResolveBaseShotTrauma(2u) > WeaponShotFeedbackResolver.ResolveBaseShotTrauma(7u));
        Assert.True(WeaponShotFeedbackResolver.ResolveBaseShotTrauma(7u) > WeaponShotFeedbackResolver.ResolveBaseShotTrauma(1u));
        Assert.True(WeaponShotFeedbackResolver.ResolveBaseShotTrauma(1u) > WeaponShotFeedbackResolver.ResolveBaseShotTrauma(9u));
        Assert.True(WeaponShotFeedbackResolver.ResolveBaseShotTrauma(9u) > WeaponShotFeedbackResolver.ResolveBaseShotTrauma(6u));
    }

    [Fact]
    public void TerminalProjectileGlideNode_ContainsNoDrawCircle()
    {
        var path = Path.Combine(FindRepoRoot(), "Knight-Client", "Scripts", "Battle", "BattleVfxAndAudio.cs");
        var source = File.ReadAllText(path);

        var start = source.IndexOf("class TerminalProjectileGlideNode", StringComparison.Ordinal);
        Assert.True(start >= 0, "TerminalProjectileGlideNode not found in BattleVfxAndAudio.cs");

        var end = source.IndexOf("class BeamEffectNode", start, StringComparison.Ordinal);
        Assert.True(end > start, "Could not locate end boundary of TerminalProjectileGlideNode");

        var block = source.Substring(start, end - start);
        Assert.DoesNotContain("DrawCircle(", block, StringComparison.Ordinal);
        Assert.Contains("121624", block, StringComparison.Ordinal);
    }
}
