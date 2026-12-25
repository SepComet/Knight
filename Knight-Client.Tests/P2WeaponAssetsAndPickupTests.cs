#nullable enable
using System;
using System.Buffers.Binary;
using System.Collections.Generic;
using System.IO;
using System.IO.Compression;
using System.Text;
using SepCore.Battle;
using SepCore.UI.Common;
using Xunit;

namespace SepCore.Tests;

public class P2WeaponAssetsAndPickupTests
{
    private static readonly byte[] PngSignature = { 0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A };

    private static string ClientRootDir => Path.GetFullPath(Path.Combine(
        AppContext.BaseDirectory,
        "..", "..", "..", "..",
        "Knight-Client"));

    private static string ResolveDiskPathFromResPath(string resPath)
    {
        Assert.StartsWith("res://", resPath, StringComparison.OrdinalIgnoreCase);
        var rel = resPath["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
        return Path.Combine(ClientRootDir, rel);
    }

    private static (int Width, int Height, byte[] Rgba) DecodePngRgba(string filePath)
    {
        var data = File.ReadAllBytes(filePath);
        Assert.True(data.Length >= 33, $"PNG too small: {filePath}");
        Assert.Equal(PngSignature, data[..8]);

        var width = 0;
        var height = 0;
        var bitDepth = 0;
        var colorType = 0;
        using var idatStream = new MemoryStream();

        var offset = 8;
        while (offset + 8 <= data.Length)
        {
            var chunkLen = (int)BinaryPrimitives.ReadUInt32BigEndian(data.AsSpan(offset, 4));
            var chunkType = Encoding.ASCII.GetString(data, offset + 4, 4);
            var chunkData = data.AsSpan(offset + 8, chunkLen);
            offset += 12 + chunkLen;

            if (chunkType == "IHDR")
            {
                width = (int)BinaryPrimitives.ReadUInt32BigEndian(chunkData.Slice(0, 4));
                height = (int)BinaryPrimitives.ReadUInt32BigEndian(chunkData.Slice(4, 4));
                bitDepth = chunkData[8];
                colorType = chunkData[9];
            }
            else if (chunkType == "IDAT")
            {
                idatStream.Write(chunkData);
            }
            else if (chunkType == "IEND")
            {
                break;
            }
        }

        Assert.Equal(8, bitDepth);
        Assert.Equal(6, colorType);

        idatStream.Position = 0;
        using var zlib = new ZLibStream(idatStream, CompressionMode.Decompress);
        using var rawStream = new MemoryStream();
        zlib.CopyTo(rawStream);
        var raw = rawStream.ToArray();

        const int bpp = 4;
        var stride = width * bpp;
        Assert.Equal(height * (stride + 1), raw.Length);

        var rgba = new byte[height * stride];
        var src = 0;
        for (var y = 0; y < height; y++)
        {
            var filter = raw[src++];
            var rowStart = y * stride;
            for (var x = 0; x < stride; x++)
            {
                var val = raw[src++];
                var left = x >= bpp ? rgba[rowStart + x - bpp] : 0;
                var up = y > 0 ? rgba[rowStart - stride + x] : 0;
                var upLeft = (y > 0 && x >= bpp) ? rgba[rowStart - stride + x - bpp] : 0;

                rgba[rowStart + x] = filter switch
                {
                    0 => val,
                    1 => (byte)(val + left),
                    2 => (byte)(val + up),
                    3 => (byte)(val + ((left + up) >> 1)),
                    4 => (byte)(val + Paeth(left, up, upLeft)),
                    _ => throw new InvalidDataException($"Unsupported PNG filter type {filter} in {filePath}"),
                };
            }
        }

        return (width, height, rgba);
    }

    private static int Paeth(int a, int b, int c)
    {
        var p = a + b - c;
        var pa = Math.Abs(p - a);
        var pb = Math.Abs(p - b);
        var pc = Math.Abs(p - c);
        if (pa <= pb && pa <= pc) return a;
        if (pb <= pc) return b;
        return c;
    }

    [Fact]
    public void All23WeaponIcons_HaveUniquePaths_Are48x24Pre2xRgba_AndNonEmpty()
    {
        var seenPaths = new HashSet<string>(StringComparer.Ordinal);
        for (uint weaponId = 1u; weaponId <= 23u; weaponId++)
        {
            var resPath = UiIcons.GetWeaponIconPath(weaponId);
            Assert.Equal($"res://Textures/UI/Weapons/weapon_{weaponId}.png", resPath);
            Assert.True(seenPaths.Add(resPath), $"Duplicate weapon icon path for id {weaponId}: {resPath}");

            var diskPath = ResolveDiskPathFromResPath(resPath);
            Assert.True(File.Exists(diskPath), $"Missing weapon PNG: {diskPath}");

            var (w, h, rgba) = DecodePngRgba(diskPath);
            Assert.Equal(48, w);
            Assert.Equal(24, h);

            var visibleLogicalPixels = 0;
            for (var y = 0; y < h; y += 2)
            {
                for (var x = 0; x < w; x += 2)
                {
                    var i00 = (y * w + x) * 4;
                    var i10 = (y * w + x + 1) * 4;
                    var i01 = ((y + 1) * w + x) * 4;
                    var i11 = ((y + 1) * w + x + 1) * 4;

                    for (var c = 0; c < 4; c++)
                    {
                        var p0 = rgba[i00 + c];
                        Assert.True(
                            p0 == rgba[i10 + c] && p0 == rgba[i01 + c] && p0 == rgba[i11 + c],
                            $"weapon_{weaponId}.png is not uniform pre_2x at ({x},{y}) channel {c}");
                    }

                    if (rgba[i00 + 3] > 0)
                        visibleLogicalPixels++;
                }
            }

            Assert.True(visibleLogicalPixels > 0, $"weapon_{weaponId}.png has no visible pixels");
        }
    }

    [Fact]
    public void WeaponPickupDisplayResolver_HandlesAllFiveCases()
    {
        // 1. Ground weapon drop: open chest base + weapon overlay at 1.0x
        var groundWeapon = WeaponPickupDisplayResolver.Resolve(101u, isShopStand: false);
        Assert.True(groundWeapon.ShowChestBase);
        Assert.True(groundWeapon.ShowWeaponSprite);
        Assert.Equal(1u, groundWeapon.WeaponId);
        Assert.Equal("res://Textures/UI/Weapons/weapon_1.png", groundWeapon.WeaponTexturePath);
        Assert.Equal(1.0f, groundWeapon.WeaponSpriteScale);

        // 2. Shop weapon stand: hide empty chest base, show weapon overlay at 1.0x
        var shopWeapon = WeaponPickupDisplayResolver.Resolve(115u, isShopStand: true);
        Assert.False(shopWeapon.ShowChestBase);
        Assert.True(shopWeapon.ShowWeaponSprite);
        Assert.Equal(15u, shopWeapon.WeaponId);
        Assert.Equal("res://Textures/UI/Weapons/weapon_15.png", shopWeapon.WeaponTexturePath);
        Assert.Equal(1.0f, shopWeapon.WeaponSpriteScale);

        // 3. Chest / non-weapon ground pickups: keep base sprite, no weapon overlay
        foreach (var nonWeaponId in new[] { GameCatalog.PickupConfigRewardChest, GameCatalog.PickupConfigWeaponChest, GameCatalog.PickupConfigSmallHealth })
        {
            var spec = WeaponPickupDisplayResolver.Resolve(nonWeaponId, isShopStand: false);
            Assert.True(spec.ShowChestBase);
            Assert.False(spec.ShowWeaponSprite);
            Assert.Equal(0u, spec.WeaponId);
        }

        // 4. Sold-out / zero config shop stand: hide both base and overlay
        var soldOut = WeaponPickupDisplayResolver.Resolve(0u, isShopStand: true);
        Assert.False(soldOut.ShowChestBase);
        Assert.False(soldOut.ShowWeaponSprite);
        Assert.Equal(0u, soldOut.WeaponId);

        // 5. All weapon IDs 1..23 use pre-2x scale 1.0f on both ground and shop stands
        for (uint weaponId = 1u; weaponId <= 23u; weaponId++)
        {
            var cfg = 100u + weaponId;
            var g = WeaponPickupDisplayResolver.Resolve(cfg, isShopStand: false);
            var s = WeaponPickupDisplayResolver.Resolve(cfg, isShopStand: true);
            Assert.Equal(1.0f, g.WeaponSpriteScale);
            Assert.Equal(1.0f, s.WeaponSpriteScale);
            Assert.Equal($"res://Textures/UI/Weapons/weapon_{weaponId}.png", g.WeaponTexturePath);
            Assert.Equal(g.WeaponTexturePath, s.WeaponTexturePath);
        }
    }

    [Fact]
    public void BattlePickupView_PreservesP1NoVectorRingInvariants()
    {
        var filePath = Path.Combine(ClientRootDir, "Scripts", "Battle", "BattlePickupView.cs");
        var source = File.ReadAllText(filePath);
        Assert.DoesNotContain("DrawArc(", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawCircle(", source, StringComparison.Ordinal);
        Assert.DoesNotContain("DrawSetTransform(", source, StringComparison.Ordinal);
    }
}
