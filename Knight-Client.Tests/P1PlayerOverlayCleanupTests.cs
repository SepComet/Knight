#nullable enable
using System;
using System.IO;
using Godot;
using SepCore.Gameplay.Player;
using Xunit;

namespace SepCore.Tests;

public class P1PlayerOverlayCleanupTests
{
    private static string PlayerPresentationPath => Path.GetFullPath(Path.Combine(
        AppContext.BaseDirectory,
        "..", "..", "..", "..",
        "Knight-Client", "Scripts", "Gameplay", "Player", "PlayerPresentation.cs"));

    [Fact]
    public void PlayerPoseVisualResolver_Idle_Uses2xScaleNoRotationNoBob()
    {
        var spec = PlayerPoseVisualResolver.Resolve(
            alive: true, isDowned: false, isMoving: false, facingLeft: true,
            walkTime: 1.5, walkFps: 8f, spriteScale: 2f);

        Assert.False(spec.UseDeadTexture);
        Assert.Equal(0f, spec.RotationRadians);
        Assert.Equal(new Vector2(2f, 2f), spec.BaseScale);
        Assert.False(spec.FlipH);
        Assert.Equal(0f, spec.SnappedBobOffsetY);
    }

    [Theory]
    [InlineData(0.0, 0f)]
    [InlineData(0.03, 0f)]
    [InlineData(0.0625, -2f)]
    [InlineData(0.125, -2f)]
    [InlineData(0.25, 0f)]
    [InlineData(0.375, -2f)]
    public void PlayerPoseVisualResolver_Walk_SnapsBobTo2pxGrid(double walkTime, float expectedBob)
    {
        var spec = PlayerPoseVisualResolver.Resolve(
            alive: true, isDowned: false, isMoving: true, facingLeft: true,
            walkTime: walkTime, walkFps: 8f, spriteScale: 2f);

        Assert.False(spec.UseDeadTexture);
        Assert.Equal(0f, spec.RotationRadians);
        Assert.Equal(new Vector2(2f, 2f), spec.BaseScale);
        Assert.False(spec.FlipH);
        Assert.Equal(expectedBob, spec.SnappedBobOffsetY);
    }

    [Theory]
    [InlineData(false, false, 0.25, 0f)]
    [InlineData(true, false, 0.25, 0f)]
    [InlineData(false, true, 0.0, 0f)]
    [InlineData(true, true, 0.25, -2f)]
    [InlineData(false, true, 0.4, 0f)]
    public void PlayerPoseVisualResolver_Downed_UsesDeadTextureWithFlipHAndSnappedCrawlBob(
        bool facingLeft, bool isMoving, double walkTime, float expectedBob)
    {
        var spec = PlayerPoseVisualResolver.Resolve(
            alive: true, isDowned: true, isMoving: isMoving, facingLeft: facingLeft,
            walkTime: walkTime, walkFps: 8f, spriteScale: 2f);

        Assert.True(spec.UseDeadTexture);
        Assert.Equal(0f, spec.RotationRadians);
        Assert.Equal(new Vector2(2f, 2f), spec.BaseScale);
        Assert.Equal(facingLeft, spec.FlipH);
        Assert.Equal(expectedBob, spec.SnappedBobOffsetY);
    }

    [Fact]
    public void PlayerPoseVisualResolver_Dead_UsesDeadTextureAndResetsFlipH()
    {
        var spec = PlayerPoseVisualResolver.Resolve(
            alive: false, isDowned: true, isMoving: true, facingLeft: true,
            walkTime: 0.25, walkFps: 8f, spriteScale: 2f);

        Assert.True(spec.UseDeadTexture);
        Assert.Equal(0f, spec.RotationRadians);
        Assert.Equal(new Vector2(2f, 2f), spec.BaseScale);
        Assert.False(spec.FlipH);
        Assert.Equal(0f, spec.SnappedBobOffsetY);
    }

    [Theory]
    [InlineData(double.NaN, float.NaN, float.NaN)]
    [InlineData(double.PositiveInfinity, float.NegativeInfinity, 0f)]
    [InlineData(-5.0, -4f, -2f)]
    [InlineData(double.MaxValue, float.MaxValue, float.PositiveInfinity)]
    public void PlayerPoseVisualResolver_NonFiniteOrInvalidInputs_AreSafe(
        double walkTime, float walkFps, float spriteScale)
    {
        var walkSpec = PlayerPoseVisualResolver.Resolve(
            alive: true, isDowned: false, isMoving: true, facingLeft: false,
            walkTime: walkTime, walkFps: walkFps, spriteScale: spriteScale);
        var downedSpec = PlayerPoseVisualResolver.Resolve(
            alive: true, isDowned: true, isMoving: true, facingLeft: true,
            walkTime: walkTime, walkFps: walkFps, spriteScale: spriteScale);

        Assert.Equal(0f, walkSpec.RotationRadians);
        Assert.Equal(new Vector2(2f, 2f), walkSpec.BaseScale);
        Assert.True(float.IsFinite(walkSpec.SnappedBobOffsetY));
        Assert.Equal(0f, downedSpec.RotationRadians);
        Assert.Equal(new Vector2(2f, 2f), downedSpec.BaseScale);
        Assert.True(float.IsFinite(downedSpec.SnappedBobOffsetY));
    }

    [Fact]
    public void PlayerPresentationSource_RemovesVectorRingsAndDiamondHelper()
    {
        Assert.True(File.Exists(PlayerPresentationPath), $"Missing source file: {PlayerPresentationPath}");
        var source = File.ReadAllText(PlayerPresentationPath);

        Assert.DoesNotContain("DrawStatusDiamond", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawEllipse", source, StringComparison.Ordinal);

        var chargeBody = ExtractMethodBody(source, "private void DrawChargeOverlay(float chargeRatio)");
        Assert.DoesNotContain("DrawArc(", chargeBody, StringComparison.Ordinal);

        var elementBody = ExtractMethodBody(source, "private void DrawElementStatusOverlay(uint elementStatusMask)");
        Assert.DoesNotContain("DrawArc(", elementBody, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawEllipse(", elementBody, StringComparison.Ordinal);

        var downedBody = ExtractMethodBody(source, "private void DrawDownedOverlay()");
        Assert.DoesNotContain("DrawCircle(", downedBody, StringComparison.Ordinal);
    }

    private static string ExtractMethodBody(string source, string signature)
    {
        var sigIndex = source.IndexOf(signature, StringComparison.Ordinal);
        Assert.True(sigIndex >= 0, $"Method signature not found: {signature}");

        var openBrace = source.IndexOf('{', sigIndex);
        Assert.True(openBrace >= 0, $"Opening brace not found for: {signature}");

        var depth = 0;
        for (var i = openBrace; i < source.Length; i++)
        {
            if (source[i] == '{')
                depth++;
            else if (source[i] == '}')
            {
                depth--;
                if (depth == 0)
                    return source[openBrace..(i + 1)];
            }
        }

        throw new InvalidOperationException($"Closing brace not found for: {signature}");
    }
}
