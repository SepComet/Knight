#nullable enable
using System;
using Godot;
using SepCore.Runtime.UI;
using SepCore.UI.Common;

namespace SepCore.UI.Results;

public partial class GameResultView : UIForm
{
    public event Action? ReturnRoomRequested;
    public event Action? ReturnMenuRequested;

    private Control? _coinsBreakdownPanel;
    private Label? _coinsProgressLabel;
    private Label? _coinsKillsLabel;
    private Label? _coinsGoldConvertLabel;
    private Label? _coinsBonusLabel;
    private Label? _coinsTotalAnimatedLabel;

    private bool _rolling;
    private float _rollElapsed;
    private uint _rollTarget;

    public override void _Ready()
    {
        GetNode<Button>("%ReturnRoomButton").Pressed += () => ReturnRoomRequested?.Invoke();
        GetNode<Button>("%ReturnMenuButton").Pressed += () => ReturnMenuRequested?.Invoke();
        CacheBreakdownNodes();
    }

    public override void OnOpen(object? userData) { }

    public void Render(GameResultModel model)
    {
        CacheBreakdownNodes();

        var title = GetNodeOrNull<Label>("%ResultTitleLabel");
        if (title != null)
        {
            title.Text = model.TitleText;
            if (model.HasOutcome)
                title.Modulate = model.IsVictory ? UiPalette.StatusReady : UiPalette.StatusDanger;
        }

        var summary = GetNodeOrNull<Label>("%ResultSummaryLabel");
        if (summary != null)
        {
            if (model.HasOutcome)
            {
                var duration = $"{model.DurationSec / 60:00}:{model.DurationSec % 60:00}";
                summary.Text = model.MatchId > 0 ? $"#{model.MatchId} · {duration}" : duration;
                summary.Visible = true;
            }
            else
            {
                summary.Text = "";
                summary.Visible = false;
            }
        }

        RenderCoinsBreakdown(model);

        ClearResults();
        var parent = GetNode<Container>("%PlayerResults");
        var template = GetNode<PlayerResultItemView>("%PlayerResultTemplate");
        var rowIndex = 0;
        foreach (var player in model.Players)
        {
            var row = (PlayerResultItemView)template.Duplicate((int)(Node.DuplicateFlags.Groups | Node.DuplicateFlags.Scripts | Node.DuplicateFlags.UseInstantiation));
            row.UniqueNameInOwner = false;
            parent.AddChild(row);
            row.Render(player, rowIndex++);
            row.Show();
        }
    }

    public override void _Process(double delta)
    {
        if (!_rolling)
            return;

        if (_coinsTotalAnimatedLabel == null || !IsInstanceValid(_coinsTotalAnimatedLabel))
        {
            _rolling = false;
            return;
        }

        var dt = double.IsFinite(delta) && delta > 0.0 ? (float)Math.Min(delta, 0.1) : 0f;
        _rollElapsed += dt;
        var displayed = GameResultModel.EvaluateRollValue(_rollTarget, _rollElapsed, GameResultModel.RollAnimationDurationSeconds);
        _coinsTotalAnimatedLabel.Text = FormatPureCoinDelta(displayed);

        if (_rollElapsed >= GameResultModel.RollAnimationDurationSeconds)
        {
            _coinsTotalAnimatedLabel.Text = FormatPureCoinDelta(_rollTarget);
            _rolling = false;
        }
    }

    private static string FormatPureCoinDelta(uint coins)
        => CurrencyBadge.FormatNumber(coins, showPlusSign: true);

    private void RenderCoinsBreakdown(GameResultModel model)
    {
        if (_coinsBreakdownPanel == null)
            return;

        var breakdown = model.LocalCoinsBreakdown;
        var showPanel = model.HasOutcome;
        _coinsBreakdownPanel.Visible = showPanel;
        if (!showPanel)
        {
            StopRollAnimation();
            return;
        }

        if (_coinsProgressLabel != null)
            _coinsProgressLabel.Text = breakdown.ProgressLine;
        if (_coinsKillsLabel != null)
            _coinsKillsLabel.Text = breakdown.KillsLine;
        if (_coinsGoldConvertLabel != null)
            _coinsGoldConvertLabel.Text = breakdown.GoldConvertLine;
        if (_coinsBonusLabel != null)
            _coinsBonusLabel.Text = breakdown.BonusLine;

        _rollTarget = breakdown.Total;
        _rollElapsed = 0f;
        if (_coinsTotalAnimatedLabel != null)
        {
            _coinsTotalAnimatedLabel.Text = "+0";
            _rolling = _rollTarget > 0;
        }
        else
        {
            _rolling = false;
        }
    }

    private void CacheBreakdownNodes()
    {
        _coinsBreakdownPanel ??= GetNodeOrNull<Control>("%CoinsBreakdownPanel");
        _coinsProgressLabel ??= GetNodeOrNull<Label>("%CoinsProgressLabel");
        _coinsKillsLabel ??= GetNodeOrNull<Label>("%CoinsKillsLabel");
        _coinsGoldConvertLabel ??= GetNodeOrNull<Label>("%CoinsGoldConvertLabel");
        _coinsBonusLabel ??= GetNodeOrNull<Label>("%CoinsBonusLabel");
        _coinsTotalAnimatedLabel ??= GetNodeOrNull<Label>("%CoinsTotalAnimatedLabel");
    }

    private void StopRollAnimation()
    {
        _rolling = false;
        _rollElapsed = 0f;
    }

    private void ClearResults()
    {
        var parent = GetNode<Container>("%PlayerResults");
        var template = GetNode<PlayerResultItemView>("%PlayerResultTemplate");
        foreach (var child in parent.GetChildren())
        {
            if (child != template)
            {
                parent.RemoveChild(child);
                child.QueueFree();
            }
        }
    }

    public override void OnClose()
    {
        StopRollAnimation();
        ClearResults();
        ReturnRoomRequested = null;
        ReturnMenuRequested = null;
    }

    public override void _ExitTree()
    {
        StopRollAnimation();
    }

    public override void OnPause()
    {
        StopRollAnimation();
        ProcessMode = ProcessModeEnum.Disabled;
    }

    public override void OnResume() => ProcessMode = ProcessModeEnum.Inherit;
}
