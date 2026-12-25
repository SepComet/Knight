#nullable enable
using System;
using System.Buffers.Binary;
using System.IO;
using Xunit;

namespace SepCore.Tests;

public class P0EnergyOrbTests
{
    private static readonly byte[] PngSignature = { 0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A };

    private static string ClientRootDir => Path.GetFullPath(Path.Combine(
        AppContext.BaseDirectory,
        "..", "..", "..", "..",
        "Knight-Client"));

    [Fact]
    public void EnergyOrbPng_ExistsAndIs9x9()
    {
        var pngPath = Path.Combine(ClientRootDir, "Textures", "Items", "EnergyOrb.png");
        Assert.True(File.Exists(pngPath), $"Expected pixel orb texture at {pngPath}");

        var bytes = File.ReadAllBytes(pngPath);
        Assert.True(bytes.Length >= 24, "PNG file is too small to contain an IHDR header.");
        Assert.Equal(PngSignature, bytes[..8]);
        Assert.Equal("IHDR", System.Text.Encoding.ASCII.GetString(bytes, 12, 4));

        var width = BinaryPrimitives.ReadUInt32BigEndian(bytes.AsSpan(16, 4));
        var height = BinaryPrimitives.ReadUInt32BigEndian(bytes.AsSpan(20, 4));
        Assert.Equal(9u, width);
        Assert.Equal(9u, height);
    }

    [Fact]
    public void EnergyOrbSvg_IsRemoved()
    {
        var svgPath = Path.Combine(ClientRootDir, "Textures", "Items", "EnergyOrb.svg");
        Assert.False(File.Exists(svgPath), $"Legacy vector texture should be removed: {svgPath}");
    }

    [Fact]
    public void ItemEnergyOrbScene_UsesNearest9x9PngAt2xScale()
    {
        var scenePath = Path.Combine(ClientRootDir, "Prefabs", "Entity", "Item", "ItemEnergyOrb.tscn");
        Assert.True(File.Exists(scenePath), $"Expected scene at {scenePath}");

        var content = File.ReadAllText(scenePath);
        Assert.Contains("res://Textures/Items/EnergyOrb.png", content, StringComparison.Ordinal);
        Assert.DoesNotContain("EnergyOrb.svg", content, StringComparison.Ordinal);
        Assert.DoesNotContain("texture_filter = 2", content, StringComparison.Ordinal);
        Assert.DoesNotContain("0.75", content, StringComparison.Ordinal);
    }
}
