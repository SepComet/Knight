#nullable enable
using System;
using Godot;
using SepCore.Runtime.UI;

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
                title.Modulate = model.IsVictory ? new Color("4ade80") : new Color("f87171");
        }

        var summary = GetNodeOrNull<Label>("%ResultSummaryLabel");
        if (summary != null)
        {
            summary.Text = model.SummaryText;
            summary.Visible = !string.IsNullOrEmpty(model.SummaryText);
        }

        RenderCoinsBreakdown(model);

        ClearResults();
        var parent = GetNode<Container>("%PlayerResults");
        var template = GetNode<PlayerResultItemView>("%PlayerResultTemplate");
        foreach (var player in model.Players)
        {
            var row = (PlayerResultItemView)template.Duplicate((int)(Node.DuplicateFlags.Groups | Node.DuplicateFlags.Scripts | Node.DuplicateFlags.UseInstantiation));
            row.UniqueNameInOwner = false;
            parent.AddChild(row);
            row.Render(player);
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
        _coinsTotalAnimatedLabel.Text = CoinsBreakdown.FormatAnimatedTotal(displayed);

        if (_rollElapsed >= GameResultModel.RollAnimationDurationSeconds)
        {
            _coinsTotalAnimatedLabel.Text = CoinsBreakdown.FormatAnimatedTotal(_rollTarget);
            _rolling = false;
        }
    }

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
            if (_rollTarget > 0)
            {
                _coinsTotalAnimatedLabel.Text = CoinsBreakdown.FormatAnimatedTotal(0);
                _rolling = true;
            }
            else
            {
                _coinsTotalAnimatedLabel.Text = CoinsBreakdown.FormatAnimatedTotal(0);
                _rolling = false;
            }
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
