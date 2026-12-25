#nullable enable
using System;
using System.IO;
using Godot;
using SepCore.Gameplay.Player;
using Xunit;

namespace SepCore.Tests;

public class P2WeaponRigPresentationTests
{
    private static string PlayerPresentationPath => Path.GetFullPath(Path.Combine(
        AppContext.BaseDirectory,
        "..", "..", "..", "..",
        "Knight-Client", "Scripts", "Gameplay", "Player", "PlayerPresentation.cs"));

    [Fact]
    public void WeaponVisualProfileResolver_AllWeapons1To23_HaveValidPathsAndTips()
    {
        for (uint id = 1u; id <= 23u; id++)
        {
            var profile = WeaponVisualProfileResolver.Resolve(id);
            Assert.Equal(id, profile.WeaponId);
            Assert.Equal($"res://Textures/UI/Weapons/weapon_{id}.png", profile.TexturePath);
            Assert.True(profile.MuzzleTipX > 0f, $"Weapon {id} should have positive MuzzleTipX.");
            Assert.True(float.IsFinite(profile.RecoilKickPx) && profile.RecoilKickPx >= 0f);
            Assert.True(float.IsFinite(profile.MuzzleClimbRad) && profile.MuzzleClimbRad >= 0f);
        }

        Assert.Equal("res://Textures/UI/Weapons/weapon_8.png", WeaponVisualProfileResolver.ResolveTexturePath(0u));
        Assert.Equal("res://Textures/UI/Weapons/weapon_23.png", WeaponVisualProfileResolver.ResolveTexturePath(99u));
    }

    [Theory]
    [InlineData(11u, MuzzleFlashArchetype.None, false, false)]
    [InlineData(12u, MuzzleFlashArchetype.None, false, false)]
    [InlineData(13u, MuzzleFlashArchetype.None, true, false)]
    [InlineData(14u, MuzzleFlashArchetype.None, true, false)]
    [InlineData(20u, MuzzleFlashArchetype.None, true, false)]
    [InlineData(15u, MuzzleFlashArchetype.None, true, false)]
    [InlineData(18u, MuzzleFlashArchetype.None, false, false)]
    [InlineData(6u, MuzzleFlashArchetype.CrispCross, true, true)]
    [InlineData(10u, MuzzleFlashArchetype.WideBlast, true, true)]
    [InlineData(17u, MuzzleFlashArchetype.EnergyPulse, true, false)]
    [InlineData(1u, MuzzleFlashArchetype.CrispCross, true, true)]
    [InlineData(3u, MuzzleFlashArchetype.CrispCross, true, true)]
    [InlineData(8u, MuzzleFlashArchetype.CrispCross, false, true)]
    [InlineData(21u, MuzzleFlashArchetype.CrispCross, true, false)]
    [InlineData(23u, MuzzleFlashArchetype.CrispCross, false, false)]
    [InlineData(7u, MuzzleFlashArchetype.EnergyPulse, true, false)]
    [InlineData(9u, MuzzleFlashArchetype.EnergyPulse, true, false)]
    [InlineData(22u, MuzzleFlashArchetype.EnergyPulse, true, false)]
    [InlineData(2u, MuzzleFlashArchetype.WideBlast, true, true)]
    [InlineData(4u, MuzzleFlashArchetype.WideBlast, true, false)]
    [InlineData(5u, MuzzleFlashArchetype.LongSpike, true, true)]
    [InlineData(16u, MuzzleFlashArchetype.LongSpike, true, false)]
    [InlineData(19u, MuzzleFlashArchetype.WideBlast, true, false)]
    public void WeaponVisualProfileResolver_MatchesArchetypeAndFlags(
        uint weaponId,
        MuzzleFlashArchetype expectedFlash,
        bool expectedTwoHanded,
        bool expectedShell)
    {
        var profile = WeaponVisualProfileResolver.Resolve(weaponId);
        Assert.Equal(expectedFlash, profile.FlashArchetype);
        Assert.Equal(expectedTwoHanded, profile.TwoHandedGrip);
        Assert.Equal(expectedShell, profile.EjectsBrassShell);
    }

    [Fact]
    public void WeaponVisualProfileResolver_RecoilOrdering_LightLessThanStandardLessThanHeavy()
    {
        var light = WeaponVisualProfileResolver.Resolve(6u);
        var standard = WeaponVisualProfileResolver.Resolve(1u);
        var heavy = WeaponVisualProfileResolver.Resolve(5u);

        Assert.True(light.RecoilKickPx < standard.RecoilKickPx);
        Assert.True(standard.RecoilKickPx < heavy.RecoilKickPx);
        Assert.True(light.MuzzleClimbRad < standard.MuzzleClimbRad);
        Assert.True(standard.MuzzleClimbRad < heavy.MuzzleClimbRad);
        Assert.Equal(0f, WeaponVisualProfileResolver.Resolve(9u).MuzzleClimbRad);
        Assert.Equal(0f, WeaponVisualProfileResolver.Resolve(15u).MuzzleClimbRad);
        Assert.Equal(0f, WeaponVisualProfileResolver.Resolve(18u).MuzzleClimbRad);
    }

    [Theory]
    [InlineData(-MathF.PI * 0.5f, -1)]
    [InlineData(-MathF.PI * 0.25f, -1)]
    [InlineData(0f, 1)]
    [InlineData(MathF.PI * 0.5f, 1)]
    [InlineData(float.NaN, 1)]
    public void WeaponVisualProfileResolver_ResolveWeaponZIndex_BehavesByFacing(float facingRad, int expectedZ)
    {
        Assert.Equal(expectedZ, WeaponVisualProfileResolver.ResolveWeaponZIndex(facingRad));
    }

    [Fact]
    public void WeaponVisualProfileResolver_ComputeMuzzleClimbRotationOffset_RespectsFlipY()
    {
        var climb = Mathf.DegToRad(10f);
        Assert.Equal(-climb, WeaponVisualProfileResolver.ComputeMuzzleClimbRotationOffset(climb, 1f), 5);
        Assert.Equal(climb, WeaponVisualProfileResolver.ComputeMuzzleClimbRotationOffset(climb, -1f), 5);
        Assert.Equal(-climb, WeaponVisualProfileResolver.ComputeMuzzleClimbRotationOffset(-climb, 1f), 5);
        Assert.Equal(0f, WeaponVisualProfileResolver.ComputeMuzzleClimbRotationOffset(float.NaN, 1f));
    }

    [Fact]
    public void PlayerPresentationSource_SatisfiesP2WeaponRigInvariants()
    {
        Assert.True(File.Exists(PlayerPresentationPath), $"Missing source file: {PlayerPresentationPath}");
        var source = File.ReadAllText(PlayerPresentationPath);

        Assert.DoesNotContain("DrawCircle(", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawStatusDiamond", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawEllipse", source, StringComparison.Ordinal);

        var rigStart = source.IndexOf("private sealed partial class WeaponRigNode", StringComparison.Ordinal);
        Assert.True(rigStart >= 0, "WeaponRigNode class not found.");
        var rigBody = source[rigStart..];

        Assert.DoesNotContain("DrawArc(", rigBody, StringComparison.Ordinal);
        Assert.Contains("Scale = Vector2.One", rigBody, StringComparison.Ordinal);
        Assert.Contains("TextureFilter = CanvasItem.TextureFilterEnum.Nearest", rigBody, StringComparison.Ordinal);
    }
}
