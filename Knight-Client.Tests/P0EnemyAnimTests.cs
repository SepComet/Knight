#nullable enable
using System;
using System.Collections.Generic;
using SepCore.Battle;
using Xunit;

namespace SepCore.Tests;

public sealed class P0EnemyAnimTests
{
    [Theory]
    [InlineData(0f, 3, new[] { 3, 7, 11, 15 })]                 // Right (+X) -> col 3
    [InlineData(MathF.PI, 2, new[] { 2, 6, 10, 14 })]          // Left (-X)  -> col 2
    [InlineData(-MathF.PI, 2, new[] { 2, 6, 10, 14 })]         // Left (-X)  -> col 2
    [InlineData(MathF.PI * 0.5f, 0, new[] { 0, 4, 8, 12 })]    // Down (+Y)  -> col 0
    [InlineData(-MathF.PI * 0.5f, 1, new[] { 1, 5, 9, 13 })]   // Up (-Y)    -> col 1
    public void FourByFour_Moving_StepsOnlyDownDirectionColumnWithoutFlipH(
        float facingRadians,
        int expectedColumn,
        int[] expectedFrames)
    {
        const float walkFps = 8.0f;
        var prevCol = 0;
        var frames = new List<int>();

        for (var step = 0; step < 4; step++)
        {
            var anim = EnemySpriteAnimator.Resolve(
                hframes: 4,
                vframes: 4,
                facingRadians: facingRadians,
                moving: true,
                walkAnimTime: (step + 0.1f) / walkFps,
                idleAnimTime: 0f,
                previousDirectionColumn: prevCol,
                previousFlipH: true,
                walkFps: walkFps);

            Assert.False(anim.FlipH);
            Assert.Equal(expectedColumn, anim.DirectionColumn);
            frames.Add(anim.Frame);
            prevCol = anim.DirectionColumn;
        }

        Assert.Equal(expectedFrames, frames);

        // Verify wrap-around returns to row 0 of the same column.
        var wrapped = EnemySpriteAnimator.Resolve(
            hframes: 4,
            vframes: 4,
            facingRadians: facingRadians,
            moving: true,
            walkAnimTime: 4.1f / walkFps,
            idleAnimTime: 0f,
            previousDirectionColumn: prevCol,
            previousFlipH: true,
            walkFps: walkFps);
        Assert.False(wrapped.FlipH);
        Assert.Equal(expectedColumn, wrapped.DirectionColumn);
        Assert.Equal(expectedFrames[0], wrapped.Frame);
    }

    [Fact]
    public void FourByFour_LeftFacing_NeverCyclesRowZeroOrFlipsHorizontally()
    {
        var seen = new List<int>();
        for (var i = 0; i < 8; i++)
        {
            var anim = EnemySpriteAnimator.Resolve(
                hframes: 4,
                vframes: 4,
                facingRadians: MathF.PI,
                moving: true,
                walkAnimTime: i * 0.14f,
                idleAnimTime: i * 0.2f,
                previousDirectionColumn: 2,
                previousFlipH: false,
                walkFps: 7.5f);

            Assert.False(anim.FlipH);
            Assert.Equal(2, anim.DirectionColumn);
            Assert.Equal(2, anim.Frame % 4);
            seen.Add(anim.Frame);
        }

        Assert.Contains(2, seen);
        Assert.Contains(6, seen);
        Assert.Contains(10, seen);
        Assert.Contains(14, seen);
        Assert.DoesNotContain(0, seen);
        Assert.DoesNotContain(1, seen);
        Assert.DoesNotContain(3, seen);
    }

    [Theory]
    [InlineData(0f, 3)]
    [InlineData(MathF.PI, 2)]
    [InlineData(MathF.PI * 0.5f, 0)]
    [InlineData(-MathF.PI * 0.5f, 1)]
    public void FourByFour_Stationary_FacesColumnOnRowZero(float facingRadians, int expectedColumn)
    {
        var anim = EnemySpriteAnimator.Resolve(
            hframes: 4,
            vframes: 4,
            facingRadians: facingRadians,
            moving: false,
            walkAnimTime: 1.5f,
            idleAnimTime: 2.3f,
            previousDirectionColumn: 0,
            previousFlipH: true);

        Assert.False(anim.FlipH);
        Assert.Equal(expectedColumn, anim.DirectionColumn);
        Assert.Equal(expectedColumn, anim.Frame);
    }

    [Fact]
    public void FourByFour_DiagonalHysteresis_PreventsFlickerOnSmallPerturbations()
    {
        const float degToRad = MathF.PI / 180f;

        // Starting horizontal Right (col 3), small nudge past 45° (47°: ay-ax ≈ 0.049 <= 0.08) stays col 3.
        var stayRight = EnemySpriteAnimator.Resolve(
            hframes: 4,
            vframes: 4,
            facingRadians: 47f * degToRad,
            moving: true,
            walkAnimTime: 0.2f,
            idleAnimTime: 0f,
            previousDirectionColumn: 3);
        Assert.Equal(3, stayRight.DirectionColumn);

        // Larger turn to 50° (ay-ax ≈ 0.123 > 0.08) switches cleanly to Down (col 0).
        var switchDown = EnemySpriteAnimator.Resolve(
            hframes: 4,
            vframes: 4,
            facingRadians: 50f * degToRad,
            moving: true,
            walkAnimTime: 0.2f,
            idleAnimTime: 0f,
            previousDirectionColumn: stayRight.DirectionColumn);
        Assert.Equal(0, switchDown.DirectionColumn);

        // Now vertical Down (col 0), small nudge back past 45° (43°: ax-ay ≈ 0.049 <= 0.08) stays col 0.
        var stayDown = EnemySpriteAnimator.Resolve(
            hframes: 4,
            vframes: 4,
            facingRadians: 43f * degToRad,
            moving: true,
            walkAnimTime: 0.2f,
            idleAnimTime: 0f,
            previousDirectionColumn: switchDown.DirectionColumn);
        Assert.Equal(0, stayDown.DirectionColumn);

        // Larger turn to 40° (ax-ay ≈ 0.123 > 0.08) switches back to Right (col 3).
        var backToRight = EnemySpriteAnimator.Resolve(
            hframes: 4,
            vframes: 4,
            facingRadians: 40f * degToRad,
            moving: true,
            walkAnimTime: 0.2f,
            idleAnimTime: 0f,
            previousDirectionColumn: stayDown.DirectionColumn);
        Assert.Equal(3, backToRight.DirectionColumn);

        // Oscillating 44° <-> 46° starting from Left (col 2) in lower-left quadrant (134° <-> 136°) stays col 2.
        var col = 2;
        for (var i = 0; i < 6; i++)
        {
            var angle = (i % 2 == 0 ? 134f : 136f) * degToRad;
            var anim = EnemySpriteAnimator.Resolve(4, 4, angle, true, 0.1f * i, 0f, previousDirectionColumn: col);
            Assert.Equal(2, anim.DirectionColumn);
            Assert.False(anim.FlipH);
            col = anim.DirectionColumn;
        }
    }

    [Theory]
    [InlineData(5)]
    [InlineData(12)]
    public void SingleRowBoss_Stationary_LoopsContinuouslyAndUpdatesFlipH(int hframes)
    {
        const float idleFps = 7.0f;
        var seen = new List<int>();

        for (var step = 0; step < hframes; step++)
        {
            var anim = EnemySpriteAnimator.Resolve(
                hframes: hframes,
                vframes: 1,
                facingRadians: MathF.PI, // facing Left -> FlipH = true
                moving: false,
                walkAnimTime: 0f,
                idleAnimTime: (step + 0.05f) / idleFps,
                previousDirectionColumn: 0,
                previousFlipH: false,
                idleFps: idleFps);

            Assert.True(anim.FlipH);
            Assert.Equal(step, anim.Frame);
            seen.Add(anim.Frame);
        }

        Assert.Equal(hframes, seen.Count);

        // Wrap-around on stationary Boss while facing Right -> FlipH = false.
        var wrapped = EnemySpriteAnimator.Resolve(
            hframes: hframes,
            vframes: 1,
            facingRadians: 0f,
            moving: false,
            walkAnimTime: 0f,
            idleAnimTime: (hframes + 0.05f) / idleFps,
            previousDirectionColumn: 0,
            previousFlipH: true,
            idleFps: idleFps);
        Assert.False(wrapped.FlipH);
        Assert.Equal(0, wrapped.Frame);

        // Pure vertical facing preserves previous FlipH (|cos| <= 0.1f deadzone).
        var verticalKeepTrue = EnemySpriteAnimator.Resolve(
            hframes: hframes,
            vframes: 1,
            facingRadians: MathF.PI * 0.5f,
            moving: false,
            walkAnimTime: 0f,
            idleAnimTime: 2.05f / idleFps,
            previousDirectionColumn: 0,
            previousFlipH: true,
            idleFps: idleFps);
        Assert.True(verticalKeepTrue.FlipH);
        Assert.Equal(2, verticalKeepTrue.Frame);

        var verticalKeepFalse = EnemySpriteAnimator.Resolve(
            hframes: hframes,
            vframes: 1,
            facingRadians: -MathF.PI * 0.5f,
            moving: false,
            walkAnimTime: 0f,
            idleAnimTime: 3.05f / idleFps,
            previousDirectionColumn: 0,
            previousFlipH: false,
            idleFps: idleFps);
        Assert.False(verticalKeepFalse.FlipH);
        Assert.Equal(3, verticalKeepFalse.Frame);
    }

    [Fact]
    public void DefensiveGuards_HandleNonFiniteAndInvalidInputs()
    {
        // 4x4 with NaN facing and out-of-range previousDirectionColumn falls back to col 0, row 0.
        var badPrev = EnemySpriteAnimator.Resolve(4, 4, float.NaN, true, float.PositiveInfinity, float.NaN, previousDirectionColumn: 99, previousFlipH: true);
        Assert.Equal(0, badPrev.DirectionColumn);
        Assert.Equal(0, badPrev.Frame);
        Assert.False(badPrev.FlipH);

        // 4x4 with Infinity facing preserves valid previous column.
        var keepLeft = EnemySpriteAnimator.Resolve(4, 4, float.PositiveInfinity, true, -2f, 0f, previousDirectionColumn: 2, previousFlipH: true);
        Assert.Equal(2, keepLeft.DirectionColumn);
        Assert.Equal(2, keepLeft.Frame);
        Assert.False(keepLeft.FlipH);

        // 1x5 boss with NaN idleAnimTime/facing/fps stays safe and preserves FlipH.
        var bossBad = EnemySpriteAnimator.Resolve(5, 1, float.NaN, false, float.NaN, float.NaN, previousFlipH: true, idleFps: float.NaN);
        Assert.Equal(0, bossBad.Frame);
        Assert.True(bossBad.FlipH);

        // 1x12 boss with huge finite time does not throw or return out-of-range index.
        var bossHuge = EnemySpriteAnimator.Resolve(12, 1, 0f, false, 0f, float.MaxValue, previousFlipH: false);
        Assert.InRange(bossHuge.Frame, 0, 11);
        Assert.False(bossHuge.FlipH);

        // Zero / negative dimensions and 1x1 fallback.
        var zeroDims = EnemySpriteAnimator.Resolve(0, 0, MathF.PI, true, 1f, 1f);
        Assert.Equal(0, zeroDims.Frame);
        Assert.True(zeroDims.FlipH);

        var singleFrame = EnemySpriteAnimator.Resolve(1, 1, 0f, false, 0f, 5f, previousFlipH: true);
        Assert.Equal(0, singleFrame.Frame);
        Assert.False(singleFrame.FlipH);
    }
}
