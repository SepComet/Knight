#nullable enable
using System;

namespace SepCore.Runtime.Sound;

/// <summary>单个 SFX 播放槽位状态快照。</summary>
public readonly record struct SfxSlotState(bool IsPlaying, int Priority, ulong Sequence);

/// <summary>
/// 音频播放纯逻辑控制器（零 Godot 依赖，可直接单元测试）：
/// 负责资源路径解析、线性音量转分贝、通道音量与静音状态、SFX 优先级槽位分配以及 BGM 去重状态追踪。
/// </summary>
public sealed class SoundPlaybackController
{
    public const string AudioRootResPath = "res://Textures/Ninja Adventure - Asset Pack/Audio/";
    public const int DefaultSfxPoolSize = 8;
    public const float SilenceLinearThreshold = 0.0001f;
    public const float SilenceDb = -80f;

    private readonly SfxSlotState[] _sfxSlots;
    private ulong _nextSequence;

    private float _musicVolume = 0.55f;
    private float _soundVolume = 0.75f;
    private float _uiSoundVolume = 0.75f;

    public SoundPlaybackController(int sfxSlotCount = DefaultSfxPoolSize)
    {
        if (sfxSlotCount <= 0)
            throw new ArgumentOutOfRangeException(nameof(sfxSlotCount), "SFX slot count must be positive.");
        _sfxSlots = new SfxSlotState[sfxSlotCount];
    }

    public int SfxSlotCount => _sfxSlots.Length;

    public float MusicVolume
    {
        get => _musicVolume;
        set => _musicVolume = Clamp01(value);
    }

    public float SoundVolume
    {
        get => _soundVolume;
        set => _soundVolume = Clamp01(value);
    }

    public float UISoundVolume
    {
        get => _uiSoundVolume;
        set => _uiSoundVolume = Clamp01(value);
    }

    public bool MusicMuted { get; set; }
    public bool SoundMuted { get; set; }
    public bool UISoundMuted { get; set; }

    /// <summary>当前正在播放的 BGM 配置编号；未播放时为 0。</summary>
    public int CurrentMusicId { get; private set; }

    /// <summary>将配置表中的相对音频路径解析为 Godot res:// 路径。</summary>
    public static string ResolveResourcePath(string? assetName)
    {
        if (string.IsNullOrWhiteSpace(assetName))
            return string.Empty;

        var trimmed = assetName.Trim();
        if (trimmed.StartsWith("res://", StringComparison.OrdinalIgnoreCase))
            return trimmed;

        return AudioRootResPath + trimmed.TrimStart('/');
    }

    /// <summary>线性音量 [0, 1] 转分贝；小于等于 0.0001 时返回 -80 dB。</summary>
    public static float LinearToDb(float linear)
    {
        var clamped = Clamp01(linear);
        if (clamped <= SilenceLinearThreshold)
            return SilenceDb;
        return 20f * MathF.Log10(clamped);
    }

    /// <summary>
    /// 计算生效分贝值：静音或有效线性音量 &lt;= 0.0001 时返回 null（调用方应跳过播放或静音）。
    /// </summary>
    public static float? ComputeEffectiveVolumeDb(float entryVolume, float groupVolume, bool muted)
    {
        if (muted)
            return null;

        var effectiveLinear = Clamp01(entryVolume) * Clamp01(groupVolume);
        if (effectiveLinear <= SilenceLinearThreshold)
            return null;

        return LinearToDb(effectiveLinear);
    }

    /// <summary>判断请求播放的 BGM 是否需要切换（同曲目正在播放或无效编号时返回 false）。</summary>
    public bool ShouldSwitchMusic(int musicId)
    {
        return musicId > 0 && musicId != CurrentMusicId;
    }

    /// <summary>记录当前正在播放的 BGM 编号。</summary>
    public void SetCurrentMusic(int musicId)
    {
        CurrentMusicId = musicId > 0 ? musicId : 0;
    }

    /// <summary>清除当前 BGM 播放记录。</summary>
    public void ClearCurrentMusic()
    {
        CurrentMusicId = 0;
    }

    /// <summary>读取指定 SFX 槽位状态。</summary>
    public SfxSlotState GetSfxSlot(int slotIndex)
    {
        return _sfxSlots[slotIndex];
    }

    /// <summary>同步单个 SFX 槽位的在播状态；置为未播放时释放该槽位。</summary>
    public void SetSfxSlotPlaying(int slotIndex, bool isPlaying)
    {
        if (slotIndex < 0 || slotIndex >= _sfxSlots.Length)
            throw new ArgumentOutOfRangeException(nameof(slotIndex));

        if (!isPlaying)
        {
            _sfxSlots[slotIndex] = default;
            return;
        }

        var current = _sfxSlots[slotIndex];
        _sfxSlots[slotIndex] = current with { IsPlaying = true };
    }

    /// <summary>清空全部 SFX 槽位占用状态。</summary>
    public void ResetSfxSlots()
    {
        Array.Clear(_sfxSlots);
    }

    /// <summary>
    /// 先通过外部回调同步各槽位真实在播状态，再为新音效分配最优槽位。
    /// </summary>
    public int AllocateSfxSlot(int incomingPriority, Func<int, bool> isSlotPlaying)
    {
        ArgumentNullException.ThrowIfNull(isSlotPlaying);
        for (var i = 0; i < _sfxSlots.Length; i++)
        {
            if (_sfxSlots[i].IsPlaying && !isSlotPlaying(i))
                _sfxSlots[i] = default;
        }
        return AllocateSfxSlot(incomingPriority);
    }

    /// <summary>
    /// 为优先级为 <paramref name="incomingPriority"/> 的 SFX 选择槽位：
    /// 1) 优先返回第一个空闲槽位；
    /// 2) 全部占用时选择优先级最低的在播槽位（同优先级按最早序列号淘汰），仅当 incomingPriority >= 槽位优先级时替换；
    /// 3) 否则丢弃并返回 -1。
    /// </summary>
    public int AllocateSfxSlot(int incomingPriority)
    {
        for (var i = 0; i < _sfxSlots.Length; i++)
        {
            if (!_sfxSlots[i].IsPlaying)
            {
                _sfxSlots[i] = new SfxSlotState(true, incomingPriority, ++_nextSequence);
                return i;
            }
        }

        var victimIndex = -1;
        for (var i = 0; i < _sfxSlots.Length; i++)
        {
            if (victimIndex < 0)
            {
                victimIndex = i;
                continue;
            }

            var candidate = _sfxSlots[i];
            var victim = _sfxSlots[victimIndex];
            if (candidate.Priority < victim.Priority
                || (candidate.Priority == victim.Priority && candidate.Sequence < victim.Sequence))
            {
                victimIndex = i;
            }
        }

        if (victimIndex < 0 || incomingPriority < _sfxSlots[victimIndex].Priority)
            return -1;

        _sfxSlots[victimIndex] = new SfxSlotState(true, incomingPriority, ++_nextSequence);
        return victimIndex;
    }

    private static float Clamp01(float value)
    {
        if (float.IsNaN(value))
            return 0f;
        return Math.Clamp(value, 0f, 1f);
    }
}
