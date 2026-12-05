#nullable enable
using System;
using System.Collections.Generic;
using System.Linq;

namespace SepCore.UI.Results;

/// <summary>单局蓝币结算 4 项明细模型（纯 C#，可直接单元测试）。</summary>
public readonly record struct CoinsBreakdown(
    uint Progress,
    uint Kills,
    uint GoldConvert,
    uint Bonus,
    uint GoldRemaining,
    uint Total)
{
    public static CoinsBreakdown Empty { get; } = new(0, 0, 0, 0, 0, 0);

    public bool HasAny => Total > 0 || Progress > 0 || Kills > 0 || GoldConvert > 0 || Bonus > 0 || GoldRemaining > 0;

    public string ProgressLine => $"进度基础奖  +{Progress}";
    public string KillsLine => $"击杀奖励  +{Kills}";
    public string GoldConvertLine => $"金币折算 (剩 {GoldRemaining} G)  +{GoldConvert}";
    public string BonusLine => $"表现加成  +{Bonus}";
    public string TotalLine => FormatAnimatedTotal(Total);

    public static string FormatAnimatedTotal(uint displayedCoins) => $"+{displayedCoins} 蓝币";
}

public sealed record PlayerResult(
    string Id,
    string Name,
    string Weapons,
    long TotalDamage,
    uint Kills = 0,
    int DamageTaken = 0,
    bool Alive = true,
    uint CoinsEarned = 0,
    uint CoinsProgress = 0,
    uint CoinsKills = 0,
    uint CoinsGoldConvert = 0,
    uint CoinsBonus = 0,
    uint GoldRemaining = 0);

public sealed class GameResultModel
{
    public const float RollAnimationDurationSeconds = 0.7f;

    public ulong MatchId { get; private set; }
    public bool HasOutcome { get; private set; }
    public bool IsVictory { get; private set; }
    public uint DurationSec { get; private set; }
    public uint LocalCoinsEarned { get; private set; }
    public CoinsBreakdown LocalCoinsBreakdown { get; private set; } = CoinsBreakdown.Empty;
    public IReadOnlyList<PlayerResult> Players { get; private set; } = Array.Empty<PlayerResult>();

    public string TitleText => !HasOutcome ? "本局结算" : (IsVictory ? "地牢通关 · 胜利!" : "全员阵亡 · 失败");

    public string SummaryText
    {
        get
        {
            if (!HasOutcome)
                return "";
            var sec = DurationSec;
            var duration = $"{sec / 60:00}:{sec % 60:00}";
            var baseText = MatchId > 0 ? $"对局 #{MatchId} · 耗时 {duration}" : $"耗时 {duration}";
            return LocalCoinsEarned > 0 ? $"{baseText} · 获得 +{LocalCoinsEarned} 蓝币" : baseText;
        }
    }

    public void SetMatchSummary(
        ulong matchId,
        bool isVictory,
        uint durationSec,
        uint localCoinsEarned = 0,
        CoinsBreakdown? localCoinsBreakdown = null)
    {
        MatchId = matchId;
        HasOutcome = true;
        IsVictory = isVictory;
        DurationSec = durationSec;

        if (localCoinsBreakdown.HasValue)
        {
            var bd = localCoinsBreakdown.Value;
            var resolvedTotal = bd.Total > 0
                ? bd.Total
                : (localCoinsEarned > 0 ? localCoinsEarned : bd.Progress + bd.Kills + bd.GoldConvert + bd.Bonus);
            LocalCoinsBreakdown = bd with { Total = resolvedTotal };
            LocalCoinsEarned = localCoinsEarned > 0 ? localCoinsEarned : resolvedTotal;
        }
        else
        {
            LocalCoinsEarned = localCoinsEarned;
            LocalCoinsBreakdown = localCoinsEarned > 0
                ? new CoinsBreakdown(0, 0, 0, 0, 0, localCoinsEarned)
                : CoinsBreakdown.Empty;
        }
    }

    public void SetResults(IEnumerable<PlayerResult> players)
    {
        var maxParty = SepCore.Battle.GameCatalog.Global.MaxPlayerPartySize;
        var snapshot = players.Take(maxParty + 1).ToArray();
        if (snapshot.Length > maxParty || snapshot.Select(p => p.Id).Distinct().Count() != snapshot.Length)
            throw new ArgumentException($"Results must contain unique players and no more than {maxParty}.", nameof(players));
        Players = Array.AsReadOnly(snapshot);
    }

    /// <summary>平滑缓出（Ease-Out Cubic）蓝币总计数字滚动插值。</summary>
    public static uint EvaluateRollValue(
        uint targetTotal,
        float elapsedSeconds,
        float durationSeconds = RollAnimationDurationSeconds)
    {
        if (targetTotal == 0)
            return 0;
        if (!float.IsFinite(elapsedSeconds) || elapsedSeconds <= 0f)
            return 0;
        if (!float.IsFinite(durationSeconds) || durationSeconds <= 0f || elapsedSeconds >= durationSeconds)
            return targetTotal;

        var t = Math.Clamp(elapsedSeconds / durationSeconds, 0f, 1f);
        var eased = 1f - MathF.Pow(1f - t, 3f);
        return (uint)Math.Clamp((long)MathF.Round(targetTotal * eased), 0L, targetTotal);
    }
}
