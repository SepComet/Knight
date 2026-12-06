#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.UI.Auth.Services;
using SepCore.UI.Progression;
using SepCore.UI.Results;

namespace SepCore.UI.Common;

public partial class MainMenuView : ScreenView
{
    public event Action? StartRequested, SettingsRequested, QuitRequested, AccountRequested;
    public event Action? HistoryRequested, HistoryRefreshRequested, HistoryCloseRequested;
    public event Action? ShopRequested, ShopRefreshRequested, ShopCloseRequested;
    public event Action<uint>? UnlockCharacterRequested, UpgradeCharacterRequested;
    public event Action? LeaderboardRequested, LeaderboardRefreshRequested, LeaderboardCloseRequested;
    public event Action<string>? LeaderboardTypeChanged;

    private TextureRect? _accountIcon;
    private Control? _profileChip;
    private Label? _accountNameLabel;
    private CurrencyBadge? _lobbyCoinsBadge;
    private ColorRect? _modalDimmer;
    private bool _historyVisible;
    private bool _shopVisible;
    private bool _leaderboardVisible;

    public override void _Ready()
    {
        SetupBackdropAndShowcase();
        SetupTopRightBar();
        SetupHistoryHeaderAndDimmer();

        GetNode<Button>("%AccountButton").Pressed += () => AccountRequested?.Invoke();
        GetNode<Button>("%StartButton").Pressed += () => StartRequested?.Invoke();
        GetNode<Button>("%SettingsButton").Pressed += () => SettingsRequested?.Invoke();
        GetNode<Button>("%QuitButton").Pressed += () => QuitRequested?.Invoke();

        var historyBtn = GetNodeOrNull<Button>("%HistoryButton");
        if (historyBtn != null)
            historyBtn.Pressed += () => HistoryRequested?.Invoke();

        var refreshBtn = GetNodeOrNull<Button>("%MatchHistoryRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Pressed += () => HistoryRefreshRequested?.Invoke();

        var closeBtn = GetNodeOrNull<Button>("%MatchHistoryCloseButton");
        if (closeBtn != null)
            closeBtn.Pressed += () => HistoryCloseRequested?.Invoke();

        var shopBtn = GetNodeOrNull<Button>("%ShopButton");
        if (shopBtn != null)
            shopBtn.Pressed += () => ShopRequested?.Invoke();

        var leaderboardBtn = GetNodeOrNull<Button>("%LeaderboardButton");
        if (leaderboardBtn != null)
            leaderboardBtn.Pressed += () => LeaderboardRequested?.Invoke();

        var shopPanel = GetNodeOrNull<CharacterShopView>("%CharacterShopPanel");
        if (shopPanel != null)
        {
            shopPanel.UnlockRequested += id => UnlockCharacterRequested?.Invoke(id);
            shopPanel.UpgradeRequested += id => UpgradeCharacterRequested?.Invoke(id);
            shopPanel.RefreshRequested += () => ShopRefreshRequested?.Invoke();
            shopPanel.CloseRequested += () => ShopCloseRequested?.Invoke();
        }

        var leaderboardPanel = GetNodeOrNull<LeaderboardView>("%LeaderboardPanel");
        if (leaderboardPanel != null)
        {
            leaderboardPanel.TypeChanged += type => LeaderboardTypeChanged?.Invoke(type);
            leaderboardPanel.RefreshRequested += () => LeaderboardRefreshRequested?.Invoke();
            leaderboardPanel.CloseRequested += () => LeaderboardCloseRequested?.Invoke();
        }
    }

    public void RenderAccount(bool authenticated, string name, bool busy, int coins = 0)
    {
        GetNode<Label>("%AccountLabel").Text = busy ? "登录中…" : authenticated ? $"{name} · 退出登录" : "登录";
        var account = GetNode<Button>("%AccountButton");
        account.Disabled = busy;
        account.TooltipText = busy ? "登录中…" : authenticated ? $"已登录：{name}（点击退出登录）" : "登录 / 注册";

        if (_accountIcon != null)
            _accountIcon.Modulate = authenticated ? UiPalette.StatusReady : UiPalette.TextPrimary;

        if (_profileChip != null)
            _profileChip.Visible = authenticated;
        if (_accountNameLabel != null)
            _accountNameLabel.Text = authenticated ? name : "";
        if (_lobbyCoinsBadge != null && authenticated)
            _lobbyCoinsBadge.SetBalance(CurrencyKind.BlueCoin, coins);

        GetNode<Button>("%StartButton").Disabled = busy || !authenticated;

        var historyBtn = GetNodeOrNull<Button>("%HistoryButton");
        if (historyBtn != null)
            historyBtn.Disabled = busy || !authenticated;

        var shopBtn = GetNodeOrNull<Button>("%ShopButton");
        if (shopBtn != null)
            shopBtn.Disabled = busy || !authenticated;

        var coinsLabel = GetNodeOrNull<Label>("%CoinsLabel");
        if (coinsLabel != null)
            coinsLabel.Visible = false;
    }

    public void RenderMatchHistory(bool visible, bool loading, string statusMessage, IReadOnlyList<MatchHistoryEntry> entries)
    {
        _historyVisible = visible;
        UpdateModalDimmer();

        var panel = GetNodeOrNull<Control>("%MatchHistoryPanel");
        if (panel == null)
            return;

        panel.Visible = visible;
        if (!visible)
            return;

        var statusLabel = GetNodeOrNull<Label>("%MatchHistoryStatusLabel");
        if (statusLabel != null)
        {
            if (loading)
                statusLabel.Text = "正在加载…";
            else if (!string.IsNullOrWhiteSpace(statusMessage))
                statusLabel.Text = statusMessage;
            else if (entries.Count == 0)
                statusLabel.Text = "暂无战绩记录";
            else
                statusLabel.Text = $"共 {entries.Count} 条对局记录";
        }

        var refreshBtn = GetNodeOrNull<Button>("%MatchHistoryRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Disabled = loading;

        var list = GetNodeOrNull<VBoxContainer>("%MatchHistoryList");
        if (list == null)
            return;

        foreach (var child in list.GetChildren())
        {
            list.RemoveChild(child);
            child.QueueFree();
        }

        for (var i = 0; i < entries.Count; i++)
        {
            var entry = entries[i];
            var row = new BorderlessListRow(i, interactive: false, showBottomDivider: i < entries.Count - 1, minHeight: 46f);

            var outcomeLabel = new Label
            {
                Text = entry.IsVictory ? "胜利" : "阵亡",
                CustomMinimumSize = new Vector2(54f, 0f),
                VerticalAlignment = VerticalAlignment.Center,
            };
            outcomeLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
            outcomeLabel.Modulate = entry.IsVictory ? UiPalette.StatusReady : UiPalette.StatusDanger;
            row.ContentRow.AddChild(outcomeLabel);

            var matchIdLabel = new Label
            {
                Text = $"#{entry.MatchId}",
                CustomMinimumSize = new Vector2(72f, 0f),
                VerticalAlignment = VerticalAlignment.Center,
            };
            matchIdLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
            matchIdLabel.Modulate = UiPalette.TextSecondary;
            row.ContentRow.AddChild(matchIdLabel);

            var durationLabel = new Label
            {
                Text = entry.FormattedDuration,
                CustomMinimumSize = new Vector2(84f, 0f),
                VerticalAlignment = VerticalAlignment.Center,
            };
            durationLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
            row.ContentRow.AddChild(durationLabel);

            var killsBadge = new StatBadge(UiStatKind.Attack, $"{entry.Kills}", iconSizePx: 18, fontSizePx: UiPalette.FontBody);
            killsBadge.CustomMinimumSize = new Vector2(78f, 0f);
            row.ContentRow.AddChild(killsBadge);

            var dmgBadge = new StatBadge(UiStatKind.Energy, $"{entry.DamageDealt:N0}", iconSizePx: 18, fontSizePx: UiPalette.FontBody);
            dmgBadge.CustomMinimumSize = new Vector2(118f, 0f);
            row.ContentRow.AddChild(dmgBadge);

            var takenBadge = new StatBadge(UiStatKind.Shield, $"{entry.DamageTaken:N0}", iconSizePx: 18, fontSizePx: UiPalette.FontBody);
            takenBadge.CustomMinimumSize = new Vector2(104f, 0f);
            row.ContentRow.AddChild(takenBadge);

            var aliveLabel = new Label
            {
                Text = entry.Alive ? "存活" : "倒地",
                SizeFlagsHorizontal = SizeFlags.ExpandFill,
                HorizontalAlignment = HorizontalAlignment.Right,
                VerticalAlignment = VerticalAlignment.Center,
            };
            aliveLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
            aliveLabel.Modulate = entry.Alive ? UiPalette.StatusReady : UiPalette.TextSecondary;
            row.ContentRow.AddChild(aliveLabel);

            list.AddChild(row);
        }
    }

    public void RenderShop(
        bool visible,
        bool loading,
        string statusMessage,
        int coins,
        IReadOnlyList<OwnedCharacterData> ownedCharacters)
    {
        _shopVisible = visible;
        UpdateModalDimmer();

        var shopPanel = GetNodeOrNull<CharacterShopView>("%CharacterShopPanel");
        shopPanel?.Render(visible, loading, statusMessage, coins, ownedCharacters);
    }

    public void RenderLeaderboard(
        bool visible,
        string boardType,
        bool loading,
        string statusMessage,
        IReadOnlyList<LeaderboardEntryData> entries)
    {
        _leaderboardVisible = visible;
        UpdateModalDimmer();

        var leaderboardPanel = GetNodeOrNull<LeaderboardView>("%LeaderboardPanel");
        leaderboardPanel?.Render(visible, boardType, loading, statusMessage, entries);
    }

    private void SetupBackdropAndShowcase()
    {
        var backdrop = GetNodeOrNull<Control>("%BackdropFx");
        if (backdrop != null)
            backdrop.AddChild(new DungeonBackdropNode());

        var crest = GetNodeOrNull<Control>("%TitleCrest");
        if (crest != null)
            crest.AddChild(new TitleCrestNode());
    }

    private void SetupTopRightBar()
    {
        _accountIcon = GetNodeOrNull<TextureRect>("%AccountButton/Panel/Icon")
            ?? GetNodeOrNull<Button>("%AccountButton")?.GetNodeOrNull<TextureRect>("Panel/Icon");
        _profileChip = GetNodeOrNull<Control>("%ProfileChip");
        _accountNameLabel = GetNodeOrNull<Label>("%AccountNameLabel");

        var coinsSlot = GetNodeOrNull<Control>("%LobbyCoinsSlot");
        if (coinsSlot != null && _lobbyCoinsBadge == null)
        {
            _lobbyCoinsBadge = new CurrencyBadge(CurrencyKind.BlueCoin, iconSizePx: 22, fontSizePx: UiPalette.FontBody);
            coinsSlot.AddChild(_lobbyCoinsBadge);
            _lobbyCoinsBadge.SetBalance(CurrencyKind.BlueCoin, 0);
        }
    }

    private void SetupHistoryHeaderAndDimmer()
    {
        AttachGhostIcon("%MatchHistoryRefreshButton", UiIcons.RefreshPath);
        AttachGhostIcon("%MatchHistoryCloseButton", UiIcons.ClosePath);

        _modalDimmer = GetNodeOrNull<ColorRect>("%ModalDimmer");
        if (_modalDimmer != null)
            _modalDimmer.GuiInput += OnModalDimmerGuiInput;
    }

    private void AttachGhostIcon(string buttonPath, string iconResPath)
    {
        var btn = GetNodeOrNull<Button>(buttonPath);
        if (btn == null || btn.GetNodeOrNull<Control>("GhostIconCenter") != null)
            return;

        btn.Text = "";
        var center = new CenterContainer
        {
            Name = "GhostIconCenter",
            MouseFilter = MouseFilterEnum.Ignore,
        };
        center.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        center.AddChild(UiIcons.CreatePixelIcon(iconResPath, 20));
        btn.AddChild(center);
    }

    private void OnModalDimmerGuiInput(InputEvent @event)
    {
        if (@event is not InputEventMouseButton { ButtonIndex: MouseButton.Left, Pressed: true })
            return;

        if (_shopVisible) ShopCloseRequested?.Invoke();
        if (_leaderboardVisible) LeaderboardCloseRequested?.Invoke();
        if (_historyVisible) HistoryCloseRequested?.Invoke();
        _modalDimmer?.AcceptEvent();
    }

    private void UpdateModalDimmer()
    {
        if (_modalDimmer != null)
            _modalDimmer.Visible = _historyVisible || _shopVisible || _leaderboardVisible;
    }

    private sealed partial class TitleCrestNode : Control
    {
        private float _time;

        public override void _Ready()
        {
            SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
            MouseFilter = MouseFilterEnum.Ignore;
        }

        public override void _Process(double delta)
        {
            _time += (float)Math.Clamp(delta, 0.0, 0.1);
            QueueRedraw();
        }

        public override void _Draw()
        {
            var c = Size * 0.5f;
            var gold = new Color("f5b942");
            var goldDark = new Color("b45309");
            var steel = new Color("cbd5e1");
            var dark = new Color("0f172a");

            for (var s = -1; s <= 1; s += 2)
            {
                var p0 = c + new Vector2(-18f * s, 18f);
                var p1 = c + new Vector2(18f * s, -20f);
                DrawLine(p0, p1, dark, 7f);
                DrawLine(p0, p1, steel, 3.5f);
                var guard = c + new Vector2(-11f * s, 11f);
                DrawLine(guard + new Vector2(-5f, -5f * s), guard + new Vector2(5f, 5f * s), gold, 3.5f);
            }

            var shield = new[]
            {
                c + new Vector2(-15f, -15f),
                c + new Vector2(15f, -15f),
                c + new Vector2(15f, 3f),
                c + new Vector2(0f, 19f),
                c + new Vector2(-15f, 3f),
            };
            DrawColoredPolygon(shield, dark);
            var inner = new[]
            {
                c + new Vector2(-12f, -12f),
                c + new Vector2(12f, -12f),
                c + new Vector2(12f, 2f),
                c + new Vector2(0f, 15f),
                c + new Vector2(-12f, 2f),
            };
            DrawColoredPolygon(inner, new Color("1e293b"));
            DrawPolyline(new[] { inner[0], inner[1], inner[2], inner[3], inner[4], inner[0] }, gold, 2.2f);

            var pulse = 0.85f + 0.15f * MathF.Sin(_time * 3.5f);
            DrawRect(new Rect2(c.X - 4f, c.Y - 6f, 8f, 10f), goldDark);
            DrawRect(new Rect2(c.X - 3f, c.Y - 5f, 6f, 8f), new Color(1f, 0.65f * pulse + 0.25f, 0.2f, 1f));
        }
    }

    private sealed partial class DungeonBackdropNode : Control
    {
        private sealed class CampfireActor
        {
            public Sprite2D Body = null!;
            public Sprite2D Shadow = null!;
            public Vector2 OffsetFromFire;
            public float BaseScale;
            public float Phase;
        }

        private ColorRect? _glowRect;
        private TextureRect? _logsRect;
        private ColorRect? _flameRect;
        private CpuParticles2D? _embers;
        private Shader? _rimShader;
        private readonly List<CampfireActor> _actors = new();
        private float _time;

        public override void _Ready()
        {
            SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
            MouseFilter = MouseFilterEnum.Ignore;

            _glowRect = new ColorRect
            {
                Size = new Vector2(680f, 520f),
                MouseFilter = MouseFilterEnum.Ignore,
                ShowBehindParent = true,
            };
            if (ResourceLoader.Exists("res://Shaders/CampfireGlow.gdshader"))
            {
                var glowShader = GD.Load<Shader>("res://Shaders/CampfireGlow.gdshader");
                if (glowShader != null)
                    _glowRect.Material = new ShaderMaterial { Shader = glowShader };
            }
            AddChild(_glowRect);

            if (ResourceLoader.Exists("res://Shaders/SilhouetteRim.gdshader"))
                _rimShader = GD.Load<Shader>("res://Shaders/SilhouetteRim.gdshader");

            AddActor("res://Textures/Ninja Adventure - Asset Pack/Actor/Character/NinjaMageBlack/SeparateAnim/Idle.png",
                frame: 0, offset: new Vector2(42f, -14f), scale: 3.8f, lightDir: new Vector2(-0.6f, 0.8f), phase: 0.0f);
            AddActor("res://Textures/Ninja Adventure - Asset Pack/Actor/Character/Knight/SeparateAnim/Idle.png",
                frame: 3, offset: new Vector2(-80f, 12f), scale: 4.1f, lightDir: new Vector2(1.0f, 0.1f), phase: 1.4f);
            AddActor("res://Textures/Ninja Adventure - Asset Pack/Actor/Character/Hunter/SeparateAnim/Idle.png",
                frame: 2, offset: new Vector2(86f, 14f), scale: 4.0f, lightDir: new Vector2(-1.0f, 0.1f), phase: 2.7f);

            Texture2D? logsTex = null;
            const string logsPath = "res://Textures/UI/CampfireLogs.svg";
            if (ResourceLoader.Exists(logsPath))
                logsTex = GD.Load<Texture2D>(logsPath);
            if (logsTex == null)
            {
                var abs = ProjectSettings.GlobalizePath(logsPath);
                if (System.IO.File.Exists(abs))
                {
                    var img = new Image();
                    if (img.LoadSvgFromBuffer(System.IO.File.ReadAllBytes(abs)) == Error.Ok)
                        logsTex = ImageTexture.CreateFromImage(img);
                }
            }
            if (logsTex != null)
            {
                _logsRect = new TextureRect
                {
                    Texture = logsTex,
                    Size = new Vector2(68f, 34f),
                    ExpandMode = TextureRect.ExpandModeEnum.IgnoreSize,
                    StretchMode = TextureRect.StretchModeEnum.KeepAspectCentered,
                    MouseFilter = MouseFilterEnum.Ignore,
                };
                AddChild(_logsRect);
            }

            _flameRect = new ColorRect
            {
                Size = new Vector2(88f, 108f),
                MouseFilter = MouseFilterEnum.Ignore,
            };
            if (ResourceLoader.Exists("res://Shaders/CampfireFlame.gdshader"))
            {
                var flameShader = GD.Load<Shader>("res://Shaders/CampfireFlame.gdshader");
                if (flameShader != null)
                    _flameRect.Material = new ShaderMaterial { Shader = flameShader };
            }
            AddChild(_flameRect);

            _embers = new CpuParticles2D
            {
                EmissionShape = CpuParticles2D.EmissionShapeEnum.Sphere,
                EmissionSphereRadius = 14f,
                Direction = new Vector2(0f, -1f),
                Spread = 32f,
                Gravity = new Vector2(0f, -16f),
                InitialVelocityMin = 24f,
                InitialVelocityMax = 58f,
                Lifetime = 2.6f,
                Amount = 22,
                ScaleAmountMin = 2.0f,
                ScaleAmountMax = 4.0f,
                Color = new Color("fb923c"),
            };
            var ramp = new Gradient();
            ramp.SetColor(0, new Color(1f, 0.86f, 0.45f, 0.95f));
            ramp.AddPoint(0.4f, new Color(1f, 0.55f, 0.16f, 0.85f));
            ramp.SetColor(1, new Color(0.85f, 0.22f, 0.08f, 0f));
            _embers.ColorRamp = ramp;
            AddChild(_embers);
        }

        private void AddActor(string texPath, int frame, Vector2 offset, float scale, Vector2 lightDir, float phase)
        {
            if (!ResourceLoader.Exists(texPath))
                return;
            var tex = GD.Load<Texture2D>(texPath);
            if (tex == null)
                return;

            var shadow = new Sprite2D
            {
                Texture = tex,
                Hframes = 4,
                Vframes = 1,
                Frame = frame,
                Offset = new Vector2(0f, -8f),
                TextureFilter = TextureFilterEnum.Nearest,
                Modulate = new Color(0.02f, 0.03f, 0.06f, 0.52f),
            };
            AddChild(shadow);

            var body = new Sprite2D
            {
                Texture = tex,
                Hframes = 4,
                Vframes = 1,
                Frame = frame,
                Offset = new Vector2(0f, -8f),
                TextureFilter = TextureFilterEnum.Nearest,
                Scale = new Vector2(scale, scale),
            };
            if (_rimShader != null)
            {
                var mat = new ShaderMaterial { Shader = _rimShader };
                mat.SetShaderParameter("light_dir", lightDir);
                mat.SetShaderParameter("frame_uv_min", new Vector2(frame * 0.25f, 0f));
                mat.SetShaderParameter("frame_uv_max", new Vector2((frame + 1) * 0.25f, 1f));
                body.Material = mat;
            }
            else
            {
                body.Modulate = new Color(0.04f, 0.05f, 0.09f, 1f);
            }
            AddChild(body);

            _actors.Add(new CampfireActor
            {
                Body = body,
                Shadow = shadow,
                OffsetFromFire = offset,
                BaseScale = scale,
                Phase = phase,
            });
        }

        public override void _Process(double delta)
        {
            _time += (float)Math.Clamp(delta, 0.0, 0.1);
            if (Size.X > 0f && Size.Y > 0f)
            {
                var firePos = new Vector2(Size.X * 0.72f, Size.Y * 0.72f);
                if (_glowRect != null)
                    _glowRect.Position = firePos - new Vector2(_glowRect.Size.X * 0.5f, _glowRect.Size.Y * 0.56f);
                if (_logsRect != null)
                    _logsRect.Position = firePos - new Vector2(_logsRect.Size.X * 0.5f, _logsRect.Size.Y * 0.58f);
                if (_flameRect != null)
                    _flameRect.Position = firePos - new Vector2(_flameRect.Size.X * 0.5f, _flameRect.Size.Y - 6f);
                if (_embers != null)
                    _embers.Position = firePos + new Vector2(0f, -12f);

                var flicker = 0.94f + 0.06f * MathF.Sin(_time * 8.2f);
                foreach (var actor in _actors)
                {
                    var footPos = firePos + actor.OffsetFromFire;
                    var breath = MathF.Sin(_time * 2.5f + actor.Phase);
                    var sx = actor.BaseScale * (1f - breath * 0.025f);
                    var sy = actor.BaseScale * (1f + breath * 0.04f);
                    actor.Body.Position = footPos;
                    actor.Body.Scale = new Vector2(sx, sy);

                    var away = (footPos - firePos).Normalized();
                    var shadowLen = actor.BaseScale * 0.58f * flicker;
                    actor.Shadow.Transform = new Transform2D(
                        new Vector2(sx, 0f),
                        -away * shadowLen,
                        footPos + new Vector2(0f, -1f)
                    );
                }
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var w = Size.X;
            var h = Size.Y;
            if (w <= 0f || h <= 0f)
                return;

            const int steps = 16;
            var scrimWidth = w * 0.48f;
            var sliceW = scrimWidth / steps;
            for (var i = 0; i < steps; i++)
            {
                var t = i / (float)steps;
                var alpha = 0.55f * (1f - t) * (1f - t);
                DrawRect(new Rect2(i * sliceW, 0f, sliceW + 1f, h), new Color(0.04f, 0.06f, 0.11f, alpha));
            }
        }
    }
}
