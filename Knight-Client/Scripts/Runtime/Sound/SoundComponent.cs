#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Runtime.Component;
using SepCore.Runtime.Luban;

namespace SepCore.Runtime.Sound;

/// <summary>
/// 音频组件（UGF 风格全局组件）：
/// 统一管理 BGM（单通道淡入淡出 + OGG 循环）、游戏 SFX（优先级 8 通道池）与 UI SFX（双通道），
/// 配置完全驱动自 Luban 的 <c>TbMusicConfig</c> / <c>TbSoundConfig</c> / <c>TbUISoundConfig</c>。
/// 在编辑器或无头（headless）模式、数据表未加载或资源缺失时静默忽略。
/// </summary>
public partial class SoundComponent : GlobalComponent
{
    public const int SfxPoolSize = SoundPlaybackController.DefaultSfxPoolSize;
    public const int UiPlayerPoolSize = 2;

    public static SoundComponent? Instance { get; private set; }

    private readonly SoundPlaybackController _controller = new(SfxPoolSize);
    private readonly Dictionary<string, AudioStream?> _streamCache = new(StringComparer.Ordinal);
    private readonly AudioStreamPlayer[] _sfxPlayers = new AudioStreamPlayer[SfxPoolSize];
    private readonly AudioStreamPlayer[] _uiPlayers = new AudioStreamPlayer[UiPlayerPoolSize];

    private AudioStreamPlayer? _musicPlayer;
    private Tween? _musicTween;
    private int _uiPlayerIndex;
    private bool _playersInitialized;

    public float MusicVolume
    {
        get => _controller.MusicVolume;
        set
        {
            _controller.MusicVolume = value;
            ApplyMusicVolumeImmediate();
        }
    }

    public float SoundVolume
    {
        get => _controller.SoundVolume;
        set => _controller.SoundVolume = value;
    }

    public float UISoundVolume
    {
        get => _controller.UISoundVolume;
        set => _controller.UISoundVolume = value;
    }

    public bool MusicMuted
    {
        get => _controller.MusicMuted;
        set
        {
            _controller.MusicMuted = value;
            ApplyMusicVolumeImmediate();
        }
    }

    public bool SoundMuted
    {
        get => _controller.SoundMuted;
        set => _controller.SoundMuted = value;
    }

    public bool UISoundMuted
    {
        get => _controller.UISoundMuted;
        set => _controller.UISoundMuted = value;
    }

    public int CurrentMusicId => _controller.CurrentMusicId;

    public override void _EnterTree()
    {
        Instance = this;
    }

    public override void _Ready()
    {
        EnsurePlayersInitialized();
    }

    public override void _ExitTree()
    {
        _musicTween?.Kill();
        _musicTween = null;
        _controller.ClearCurrentMusic();
        _controller.ResetSfxSlots();

        if (Instance == this)
            Instance = null;
    }

    // —— BGM ——

    public bool PlayMusic(MusicId id, float fadeSec = 0.35f) => PlayMusic((int)id, fadeSec);

    public bool PlayMusic(int musicId, float fadeSec = 0.35f)
    {
        if (musicId <= 0 || IsPlaybackSuppressed() || !IsInsideTree())
            return false;

        EnsurePlayersInitialized();
        if (_musicPlayer == null || !IsInstanceValid(_musicPlayer))
            return false;

        var config = LubanComponent.Instance?.Tables?.TbMusicConfig.GetOrDefault(musicId);
        if (config == null)
            return false;

        if (!_controller.ShouldSwitchMusic(musicId) && _musicPlayer.Playing)
            return true;

        var path = SoundPlaybackController.ResolveResourcePath(config.AssetName);
        var stream = LoadAudioStream(path);
        if (stream == null)
            return false;

        if (stream is AudioStreamOggVorbis ogg)
            ogg.Loop = true;

        _musicTween?.Kill();
        _musicTween = null;

        _controller.SetCurrentMusic(musicId);

        var targetDb = SoundPlaybackController.ComputeEffectiveVolumeDb(
            1f, _controller.MusicVolume, _controller.MusicMuted);

        _musicPlayer.Stop();
        _musicPlayer.Stream = stream;

        if (!targetDb.HasValue)
        {
            _musicPlayer.VolumeDb = SoundPlaybackController.SilenceDb;
            _musicPlayer.Play();
            return true;
        }

        if (fadeSec > 0.001f)
        {
            _musicPlayer.VolumeDb = SoundPlaybackController.SilenceDb;
            _musicPlayer.Play();
            _musicTween = CreateTween();
            _musicTween.SetTrans(Tween.TransitionType.Quad).SetEase(Tween.EaseType.Out);
            _musicTween.TweenProperty(_musicPlayer, "volume_db", targetDb.Value, fadeSec);
        }
        else
        {
            _musicPlayer.VolumeDb = targetDb.Value;
            _musicPlayer.Play();
        }

        return true;
    }

    public void StopMusic(float fadeSec = 0.25f)
    {
        _controller.ClearCurrentMusic();
        _musicTween?.Kill();
        _musicTween = null;

        if (_musicPlayer == null || !IsInstanceValid(_musicPlayer) || !_musicPlayer.Playing)
            return;

        if (fadeSec > 0.001f && IsInsideTree())
        {
            _musicTween = CreateTween();
            _musicTween.SetTrans(Tween.TransitionType.Quad).SetEase(Tween.EaseType.In);
            _musicTween.TweenProperty(_musicPlayer, "volume_db", SoundPlaybackController.SilenceDb, fadeSec);
            _musicTween.TweenCallback(Callable.From(() =>
            {
                if (_musicPlayer != null && IsInstanceValid(_musicPlayer) && _controller.CurrentMusicId == 0)
                    _musicPlayer.Stop();
            }));
            return;
        }

        _musicPlayer.Stop();
    }

    // —— 游戏 SFX ——

    public bool PlaySound(SoundId id) => PlaySound((int)id);

    public bool PlaySound(int soundId)
    {
        if (soundId <= 0 || IsPlaybackSuppressed() || !IsInsideTree())
            return false;

        var config = LubanComponent.Instance?.Tables?.TbSoundConfig.GetOrDefault(soundId);
        if (config == null)
            return false;

        var volumeDb = SoundPlaybackController.ComputeEffectiveVolumeDb(
            config.Volume, _controller.SoundVolume, _controller.SoundMuted);
        if (!volumeDb.HasValue)
            return false;

        var path = SoundPlaybackController.ResolveResourcePath(config.AssetName);
        var stream = LoadAudioStream(path);
        if (stream == null)
            return false;

        EnsurePlayersInitialized();

        var slot = _controller.AllocateSfxSlot(
            config.Priority,
            idx => _sfxPlayers[idx] != null && IsInstanceValid(_sfxPlayers[idx]) && _sfxPlayers[idx].Playing);
        if (slot < 0)
            return false;

        var player = _sfxPlayers[slot];
        if (player == null || !IsInstanceValid(player))
            return false;

        if (stream is AudioStreamOggVorbis ogg)
            ogg.Loop = config.Loop;
        else if (stream is AudioStreamWav wav)
            wav.LoopMode = config.Loop ? AudioStreamWav.LoopModeEnum.Forward : AudioStreamWav.LoopModeEnum.Disabled;

        player.Stop();
        player.Stream = stream;
        player.VolumeDb = volumeDb.Value;
        player.Play();
        return true;
    }

    // —— 界面 UI SFX ——

    public bool PlayUISound(UISoundId id) => PlayUISound((int)id);

    public bool PlayUISound(int uiSoundId)
    {
        if (uiSoundId <= 0 || IsPlaybackSuppressed() || !IsInsideTree())
            return false;

        var config = LubanComponent.Instance?.Tables?.TbUISoundConfig.GetOrDefault(uiSoundId);
        if (config == null)
            return false;

        var volumeDb = SoundPlaybackController.ComputeEffectiveVolumeDb(
            config.Volume, _controller.UISoundVolume, _controller.UISoundMuted);
        if (!volumeDb.HasValue)
            return false;

        var path = SoundPlaybackController.ResolveResourcePath(config.AssetName);
        var stream = LoadAudioStream(path);
        if (stream == null)
            return false;

        EnsurePlayersInitialized();

        var player = AcquireUiPlayer();
        if (player == null || !IsInstanceValid(player))
            return false;

        player.Stop();
        player.Stream = stream;
        player.VolumeDb = volumeDb.Value;
        player.Play();
        return true;
    }

    // —— 内部辅助 ——

    private void EnsurePlayersInitialized()
    {
        if (_playersInitialized)
            return;
        _playersInitialized = true;

        _musicPlayer = new AudioStreamPlayer { Name = "MusicPlayer" };
        AddChild(_musicPlayer);

        for (var i = 0; i < _sfxPlayers.Length; i++)
        {
            var sfxPlayer = new AudioStreamPlayer { Name = $"SfxPlayer_{i}" };
            AddChild(sfxPlayer);
            _sfxPlayers[i] = sfxPlayer;
        }

        for (var i = 0; i < _uiPlayers.Length; i++)
        {
            var uiPlayer = new AudioStreamPlayer { Name = $"UiPlayer_{i}" };
            AddChild(uiPlayer);
            _uiPlayers[i] = uiPlayer;
        }
    }

    private AudioStreamPlayer? AcquireUiPlayer()
    {
        for (var i = 0; i < _uiPlayers.Length; i++)
        {
            var candidate = _uiPlayers[i];
            if (candidate != null && IsInstanceValid(candidate) && !candidate.Playing)
                return candidate;
        }

        var picked = _uiPlayers[_uiPlayerIndex];
        _uiPlayerIndex = (_uiPlayerIndex + 1) % _uiPlayers.Length;
        return picked;
    }

    private AudioStream? LoadAudioStream(string resPath)
    {
        if (string.IsNullOrEmpty(resPath))
            return null;

        if (_streamCache.TryGetValue(resPath, out var cached))
            return cached;

        if (!ResourceLoader.Exists(resPath))
        {
            _streamCache[resPath] = null;
            return null;
        }

        var loaded = ResourceLoader.Load<AudioStream>(resPath);
        _streamCache[resPath] = loaded;
        return loaded;
    }

    private void ApplyMusicVolumeImmediate()
    {
        if (_musicPlayer == null || !IsInstanceValid(_musicPlayer) || !_musicPlayer.Playing)
            return;
        if (_controller.CurrentMusicId == 0)
            return;

        _musicTween?.Kill();
        _musicTween = null;

        var targetDb = SoundPlaybackController.ComputeEffectiveVolumeDb(
            1f, _controller.MusicVolume, _controller.MusicMuted);
        _musicPlayer.VolumeDb = targetDb ?? SoundPlaybackController.SilenceDb;
    }

    private static bool IsPlaybackSuppressed()
    {
        return Engine.IsEditorHint()
            || string.Equals(DisplayServer.GetName(), "headless", StringComparison.OrdinalIgnoreCase);
    }
}
