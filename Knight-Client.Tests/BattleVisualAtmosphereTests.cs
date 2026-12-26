#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using Xunit;

namespace SepCore.Tests;

public sealed class BattleVisualAtmosphereTests
{
    [Fact]
    public void BiomeThemeResolver_ReturnsDistinctThemesForStages1To3()
    {
        var s1 = BattleBiomeThemeResolver.Resolve(1u, BattleRoomKind.Normal);
        var s2 = BattleBiomeThemeResolver.Resolve(2u, BattleRoomKind.Normal);
        var s3 = BattleBiomeThemeResolver.Resolve(3u, BattleRoomKind.Normal);

        Assert.Equal(1u, s1.MajorStage);
        Assert.Equal(2u, s2.MajorStage);
        Assert.Equal(3u, s3.MajorStage);

        Assert.NotEqual(s1.AmbientColorHex, s2.AmbientColorHex);
        Assert.NotEqual(s2.AmbientColorHex, s3.AmbientColorHex);
        Assert.NotEqual(s1.FloorTintHex, s2.FloorTintHex);
        Assert.NotEqual(s2.MotePrimaryHex, s3.MotePrimaryHex);
        Assert.NotEqual(s1.VignetteHex, s3.VignetteHex);
    }

    [Fact]
    public void BiomeThemeResolver_BossDarkensAmbientAndRaisesVignette_ShopWarmsAmbient()
    {
        var normal = BattleBiomeThemeResolver.Resolve(1u, BattleRoomKind.Normal);
        var boss = BattleBiomeThemeResolver.Resolve(1u, BattleRoomKind.Boss);
        var shop = BattleBiomeThemeResolver.Resolve(1u, BattleRoomKind.Shop);

        Assert.True(boss.AmbientColor.R < normal.AmbientColor.R);
        Assert.True(boss.AmbientColor.G < normal.AmbientColor.G);
        Assert.True(boss.VignetteIntensity > normal.VignetteIntensity);
        Assert.True(boss.VignetteIntensity <= 0.52f);

        Assert.True(shop.AmbientColor.R > normal.AmbientColor.R);
        Assert.True(shop.AmbientColor.G > normal.AmbientColor.G);
    }

    [Fact]
    public void LightBudgetPlanner_CapsAt12AndBalancesQuotas()
    {
        var candidates = new List<BattleLightRequest>();
        for (var i = 0; i < 8; i++)
            candidates.Add(new BattleLightRequest(BattleLightKind.RoomProp, new Vector2(i * 10, 0), "ff8a34", 0.8f, 2.9f, 58 + i));
        for (var i = 0; i < 4; i++)
            candidates.Add(new BattleLightRequest(BattleLightKind.Player, new Vector2(i * 20, 10), "d8ecff", 0.6f, 3.0f, 70 + i));
        for (var i = 0; i < 6; i++)
            candidates.Add(new BattleLightRequest(BattleLightKind.Field, new Vector2(i * 15, 20), "fb923c", 0.9f, 3.1f, 80 + i));
        for (var i = 0; i < 2; i++)
            candidates.Add(new BattleLightRequest(BattleLightKind.Boss, new Vector2(i * 30, 30), "ef4444", 0.85f, 3.6f, 78));
        for (var i = 0; i < 4; i++)
            candidates.Add(new BattleLightRequest(BattleLightKind.TransientFlash, new Vector2(i * 5, 40), "fef08a", 1.5f, 3.2f, 100 + i));

        var selected = BattleLightBudgetPlanner.SelectLights(candidates);

        Assert.Equal(BattleLightBudgetPlanner.MaxActivePointLights, selected.Count);

        var flashes = 0;
        var props = 0;
        var entities = 0;
        foreach (var l in selected)
        {
            if (l.Kind == BattleLightKind.TransientFlash) flashes++;
            else if (l.Kind == BattleLightKind.RoomProp) props++;
            else entities++;
        }

        Assert.Equal(BattleLightBudgetPlanner.SoftFlashQuota, flashes);
        Assert.Equal(BattleLightBudgetPlanner.SoftEntityQuota, entities);
        Assert.Equal(BattleLightBudgetPlanner.SoftPropQuota, props);
    }

    [Fact]
    public void LightBudgetPlanner_FieldLightSpecBoostsSynergyTier()
    {
        var prismBase = BattleLightBudgetPlanner.ResolveFieldLightSpec(FieldKind.FieldArcanePrism, 1u, 0f);
        var prismSynergy = BattleLightBudgetPlanner.ResolveFieldLightSpec(FieldKind.FieldArcanePrism, 2u, 0f);
        var shieldBase = BattleLightBudgetPlanner.ResolveFieldLightSpec(FieldKind.FieldConversionShield, 1u, 0f);
        var shieldSynergy = BattleLightBudgetPlanner.ResolveFieldLightSpec(FieldKind.FieldConversionShield, 2u, 0f);

        Assert.True(prismSynergy.BaseEnergy > prismBase.BaseEnergy);
        Assert.NotEqual(prismBase.ColorHex, prismSynergy.ColorHex);
        Assert.True(shieldSynergy.BaseEnergy > shieldBase.BaseEnergy);
        Assert.NotEqual(shieldBase.ColorHex, shieldSynergy.ColorHex);
    }

    [Fact]
    public void ShockwaveTracker_CapsAt4_EvictsMostProgressed_AndBuildsUvArrays()
    {
        var tracker = new BattleShockwaveTracker();
        Assert.False(tracker.Trigger(new Vector2(float.NaN, 0f), 100f));
        Assert.True(tracker.Trigger(new Vector2(100f, 100f), 120f, 0.40f, 0.02f, 0.2f));
        tracker.Advance(0.20f); // wave 0 at 50% progress
        Assert.True(tracker.Trigger(new Vector2(200f, 100f), 120f, 0.40f));
        Assert.True(tracker.Trigger(new Vector2(300f, 100f), 120f, 0.40f));
        Assert.True(tracker.Trigger(new Vector2(400f, 100f), 120f, 0.40f));
        Assert.Equal(BattleShockwaveTracker.MaxConcurrentWaves, tracker.ActiveWaveCount);

        // 5th wave evicts wave 0 (50% progress)
        Assert.True(tracker.Trigger(new Vector2(500f, 100f), 140f, 0.40f));
        Assert.Equal(BattleShockwaveTracker.MaxConcurrentWaves, tracker.ActiveWaveCount);

        var geom = new Vector4[4];
        var style = new Vector4[4];
        var count = tracker.BuildShaderArrays(Transform2D.Identity, new Vector2(1000f, 500f), geom, style);
        Assert.Equal(4, count);
        Assert.Equal(0.5f, geom[0].X, precision: 4);
        Assert.Equal(0.2f, geom[0].Y, precision: 4);
        Assert.Equal(2.0f, style[0].Y, precision: 4);

        // Advancing past duration clears all waves
        for (var i = 0; i < 10; i++)
            tracker.Advance(0.10f);
        Assert.Equal(0, tracker.ActiveWaveCount);
    }

    [Fact]
    public void DecalThrottle_ThrottlesCloseRapidSpawnsAndAllowsDistantOrLaterSpawns()
    {
        var throttle = new BattleDecalThrottle(minDistancePx: 20f, minIntervalSec: 0.25);

        Assert.True(throttle.Allow(BattleDecalKind.FrostPatch, new Vector2(100f, 100f), 1.0));
        Assert.False(throttle.Allow(BattleDecalKind.FrostPatch, new Vector2(108f, 106f), 1.1));
        Assert.True(throttle.Allow(BattleDecalKind.FrostPatch, new Vector2(150f, 100f), 1.1));
        Assert.True(throttle.Allow(BattleDecalKind.FrostPatch, new Vector2(150f, 100f), 1.4));
        Assert.True(throttle.Allow(BattleDecalKind.ScorchCrater, new Vector2(150f, 100f), 1.4));
    }

    [Fact]
    public void HitstopState_CapsDuration_EnforcesCooldown_AndDecays()
    {
        var hitstop = new BattleHitstopState();

        Assert.True(hitstop.TryTrigger(0.25f));
        Assert.True(hitstop.IsVisualFrozen);
        Assert.Equal(BattleHitstopState.MaxFreezeSec, hitstop.RemainingSec, precision: 5);
        Assert.False(hitstop.TryTrigger(0.03f)); // blocked by cooldown

        hitstop.Advance(0.06f);
        Assert.False(hitstop.IsVisualFrozen);
        Assert.True(hitstop.CooldownSec > 0f);

        hitstop.Advance(0.10f);
        hitstop.Advance(0.05f);
        Assert.True(hitstop.TryTrigger(0.03f));
        Assert.True(hitstop.IsVisualFrozen);
    }

    [Theory]
    [InlineData(8u, ProjectileVisualStyle.None, 1.0f)]
    [InlineData(17u, ProjectileVisualStyle.None, 1.0f)]
    [InlineData(21u, ProjectileVisualStyle.TriElement, 1.0f)]
    [InlineData(7u, ProjectileVisualStyle.None, 1.32f)]
    [InlineData(8u, ProjectileVisualStyle.Flame, 1.46f)]
    [InlineData(8u, ProjectileVisualStyle.FlameArcane, 1.62f)]
    [InlineData(8u, ProjectileVisualStyle.TriElement, 1.62f)]
    public void ProjectileHdrMultiplier_SelectivelyBoostsEnergyAndEnhancedOnly(
        uint configId,
        ProjectileVisualStyle style,
        float expected)
    {
        Assert.Equal(expected, BattleProjectileView.ResolveHdrSelfModulateMultiplier(configId, style), precision: 3);
    }

    [Fact]
    public void PlayerCameraStepZoomPunch_DecaysToZeroAndHandlesNonFinite()
    {
        Assert.Equal(0f, PlayerCamera.StepZoomPunch(float.NaN, 5f, 0.016f));
        Assert.Equal(0f, PlayerCamera.StepZoomPunch(0f, 5f, 0.016f));

        var punch = 0.12f;
        var next = PlayerCamera.StepZoomPunch(punch, 5.5f, 0.05f);
        Assert.True(next > 0f && next < punch);

        for (var i = 0; i < 30; i++)
            punch = PlayerCamera.StepZoomPunch(punch, 5.5f, 0.05f);
        Assert.Equal(0f, punch);
    }
}
