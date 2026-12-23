#nullable enable
using System;
using System.IO;
using SepCore.Runtime.Sound;
using Xunit;

namespace SepCore.Tests;

public class SoundComponentTests
{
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

    [Fact]
    public void ResolveResourcePath_HandlesRelativeLeadingSlashAndResPrefix()
    {
        Assert.Equal(
            "res://Textures/Ninja Adventure - Asset Pack/Audio/Musics/1 - Adventure Begin.ogg",
            SoundPlaybackController.ResolveResourcePath("Musics/1 - Adventure Begin.ogg"));

        Assert.Equal(
            "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Hit & Impact/Hit1.wav",
            SoundPlaybackController.ResolveResourcePath("/Sounds/Hit & Impact/Hit1.wav"));

        Assert.Equal(
            "res://Custom/Audio/Test.wav",
            SoundPlaybackController.ResolveResourcePath("res://Custom/Audio/Test.wav"));

        Assert.Equal(string.Empty, SoundPlaybackController.ResolveResourcePath(""));
        Assert.Equal(string.Empty, SoundPlaybackController.ResolveResourcePath("   "));
        Assert.Equal(string.Empty, SoundPlaybackController.ResolveResourcePath(null));
    }

    [Fact]
    public void LinearToDb_ClampsAndConvertsCorrectly()
    {
        Assert.Equal(0f, SoundPlaybackController.LinearToDb(1f), precision: 4);
        Assert.Equal(0f, SoundPlaybackController.LinearToDb(2.5f), precision: 4);
        Assert.Equal(20f * MathF.Log10(0.5f), SoundPlaybackController.LinearToDb(0.5f), precision: 4);
        Assert.Equal(-80f, SoundPlaybackController.LinearToDb(0f), precision: 4);
        Assert.Equal(-80f, SoundPlaybackController.LinearToDb(-0.5f), precision: 4);
        Assert.Equal(-80f, SoundPlaybackController.LinearToDb(0.0001f), precision: 4);
        Assert.Equal(-80f, SoundPlaybackController.LinearToDb(float.NaN), precision: 4);
    }

    [Fact]
    public void VolumeAndMuteState_DefaultsClampingAndEffectiveDb()
    {
        var controller = new SoundPlaybackController();
        Assert.Equal(0.55f, controller.MusicVolume, precision: 4);
        Assert.Equal(0.75f, controller.SoundVolume, precision: 4);
        Assert.Equal(0.75f, controller.UISoundVolume, precision: 4);
        Assert.False(controller.MusicMuted);
        Assert.False(controller.SoundMuted);
        Assert.False(controller.UISoundMuted);

        controller.MusicVolume = 1.8f;
        controller.SoundVolume = -0.3f;
        controller.UISoundVolume = float.NaN;
        Assert.Equal(1f, controller.MusicVolume, precision: 4);
        Assert.Equal(0f, controller.SoundVolume, precision: 4);
        Assert.Equal(0f, controller.UISoundVolume, precision: 4);

        Assert.Null(SoundPlaybackController.ComputeEffectiveVolumeDb(0.8f, 0.75f, muted: true));
        Assert.Null(SoundPlaybackController.ComputeEffectiveVolumeDb(0f, 0.75f, muted: false));
        Assert.Null(SoundPlaybackController.ComputeEffectiveVolumeDb(0.001f, 0.05f, muted: false));

        var effectiveDb = SoundPlaybackController.ComputeEffectiveVolumeDb(0.8f, 0.5f, muted: false);
        Assert.NotNull(effectiveDb);
        Assert.Equal(20f * MathF.Log10(0.4f), effectiveDb!.Value, precision: 4);
    }

    [Fact]
    public void SfxSlotAllocator_UsesIdleSlotsFirstThenEvictsLowestPriorityOldestAndDropsLower()
    {
        var controller = new SoundPlaybackController(sfxSlotCount: 3);

        // Fill all 3 idle slots in order.
        Assert.Equal(0, controller.AllocateSfxSlot(incomingPriority: 10));
        Assert.Equal(1, controller.AllocateSfxSlot(incomingPriority: 5));
        Assert.Equal(2, controller.AllocateSfxSlot(incomingPriority: 5));

        // Incoming priority 2 is lower than all active slots (10, 5, 5) -> dropped (-1).
        Assert.Equal(-1, controller.AllocateSfxSlot(incomingPriority: 2));
        Assert.Equal(10, controller.GetSfxSlot(0).Priority);
        Assert.Equal(5, controller.GetSfxSlot(1).Priority);
        Assert.Equal(5, controller.GetSfxSlot(2).Priority);

        // Incoming priority 5 ties lowest active priority (slots 1 and 2) -> evicts oldest (slot 1).
        Assert.Equal(1, controller.AllocateSfxSlot(incomingPriority: 5));
        Assert.Equal(5, controller.GetSfxSlot(1).Priority);

        // Incoming priority 20 evicts remaining lowest-priority oldest slot (now slot 2, since slot 1 has newer seq).
        Assert.Equal(2, controller.AllocateSfxSlot(incomingPriority: 20));
        Assert.Equal(20, controller.GetSfxSlot(2).Priority);

        // Syncing slot 0 as finished makes it idle again and immediately preferred.
        var reused = controller.AllocateSfxSlot(incomingPriority: 1, idx => idx != 0);
        Assert.Equal(0, reused);
        Assert.Equal(1, controller.GetSfxSlot(0).Priority);
    }

    [Fact]
    public void MusicTracking_DeduplicatesSameTrackAndAllowsSwitchOrRestartAfterStop()
    {
        var controller = new SoundPlaybackController();
        Assert.Equal(0, controller.CurrentMusicId);
        Assert.False(controller.ShouldSwitchMusic((int)MusicId.None));
        Assert.True(controller.ShouldSwitchMusic((int)MusicId.Menu));

        controller.SetCurrentMusic((int)MusicId.Menu);
        Assert.Equal((int)MusicId.Menu, controller.CurrentMusicId);
        Assert.False(controller.ShouldSwitchMusic((int)MusicId.Menu));
        Assert.True(controller.ShouldSwitchMusic((int)MusicId.Dungeon));

        controller.ClearCurrentMusic();
        Assert.Equal(0, controller.CurrentMusicId);
        Assert.True(controller.ShouldSwitchMusic((int)MusicId.Menu));
    }

    [Fact]
    public void ExportedAudioTables_ContainEveryEnumMemberAndPointToExistingDiskFiles()
    {
        var tables = LubanTestBootstrap.LoadTablesFromExportedTres();

        foreach (var id in Enum.GetValues<MusicId>())
        {
            if (id == MusicId.None)
                continue;
            var cfg = tables.TbMusicConfig.GetOrDefault((int)id);
            Assert.NotNull(cfg);
            Assert.False(string.IsNullOrWhiteSpace(cfg!.AssetName), $"MusicId.{id} has empty AssetName");

            var resPath = SoundPlaybackController.ResolveResourcePath(cfg.AssetName);
            var diskPath = ResolveDiskPathFromResPath(resPath);
            Assert.True(File.Exists(diskPath), $"Missing audio file for MusicId.{id}: {diskPath}");
        }

        foreach (var id in Enum.GetValues<SoundId>())
        {
            if (id == SoundId.None)
                continue;
            var cfg = tables.TbSoundConfig.GetOrDefault((int)id);
            Assert.NotNull(cfg);
            Assert.False(string.IsNullOrWhiteSpace(cfg!.AssetName), $"SoundId.{id} has empty AssetName");
            Assert.InRange(cfg.Volume, 0.01f, 1.0f);

            var resPath = SoundPlaybackController.ResolveResourcePath(cfg.AssetName);
            var diskPath = ResolveDiskPathFromResPath(resPath);
            Assert.True(File.Exists(diskPath), $"Missing audio file for SoundId.{id}: {diskPath}");
        }

        foreach (var id in Enum.GetValues<UISoundId>())
        {
            if (id == UISoundId.None)
                continue;
            var cfg = tables.TbUISoundConfig.GetOrDefault((int)id);
            Assert.NotNull(cfg);
            Assert.False(string.IsNullOrWhiteSpace(cfg!.AssetName), $"UISoundId.{id} has empty AssetName");
            Assert.InRange(cfg.Volume, 0.01f, 1.0f);

            var resPath = SoundPlaybackController.ResolveResourcePath(cfg.AssetName);
            var diskPath = ResolveDiskPathFromResPath(resPath);
            Assert.True(File.Exists(diskPath), $"Missing audio file for UISoundId.{id}: {diskPath}");
        }
    }
}
