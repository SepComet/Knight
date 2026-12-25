#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Runtime.UI;
using SepCore.UI.Common;

namespace SepCore.UI.Rooms;

public partial class WaitingRoomView : UIForm
{
    public event Action? LeaveRequested;
    public event Action<bool>? ReadyRequested;
    public event Action? StartRequested;
    public event Action<uint, uint>? LoadoutRequested;
    public event Action<string>? ChatSubmitted;

    private Container? _characterTiles;
    private Container? _weaponTiles;
    private ScrollContainer? _weaponScroll;
    private Button? _selectedWeaponTile;
    private uint _lastScrolledWeaponId;
    private bool _hasScrolledWeaponInitially;
    private LineEdit? _chatInput;
    private ScrollContainer? _chatScroll;

    public override void _Ready()
    {
        GetNode<Button>("%LeaveRoomButton").Pressed += () => LeaveRequested?.Invoke();
        GetNode<Button>("%ReadyButton").Pressed += () => ReadyRequested?.Invoke(true);
        GetNode<Button>("%CancelReadyButton").Pressed += () => ReadyRequested?.Invoke(false);
        GetNode<Button>("%StartGameButton").Pressed += () => StartRequested?.Invoke();

        _characterTiles = GetNodeOrNull<Container>("%CharacterTiles");
        _weaponTiles = GetNodeOrNull<Container>("%WeaponTiles");
        _weaponScroll = GetNode<ScrollContainer>("%WeaponScroll");
        _chatInput = GetNodeOrNull<LineEdit>("%ChatInput");
        if (_chatInput != null)
            _chatInput.TextSubmitted += _ => SubmitChat();

        _chatScroll = GetNodeOrNull<ScrollContainer>("%ChatScroll");

        var sendBtn = GetNodeOrNull<Button>("%ChatSendButton");
        if (sendBtn != null)
            sendBtn.Pressed += SubmitChat;
    }

    public override void OnOpen(object? userData) { }

    public void Render(WaitingRoomModel model)
    {
        ClearPlayers();
        var parent = GetNode<Container>("%Players");
        var template = GetNode<WaitingPlayerItemView>("%PlayerTemplate");
        foreach (var player in model.Players)
        {
            var row = (WaitingPlayerItemView)template.Duplicate((int)(Node.DuplicateFlags.Groups | Node.DuplicateFlags.Scripts | Node.DuplicateFlags.UseInstantiation));
            row.UniqueNameInOwner = false;
            parent.AddChild(row);
            row.Render(player);
            row.Show();
        }
        GetNode<Label>("%RoomCodeLabel").Text = string.IsNullOrEmpty(model.RoomCode) ? "#------" : $"#{model.RoomCode}";
        var hasLocal = false;
        foreach (var player in model.Players) hasLocal |= player.Id == model.LocalPlayerId;
        GetNode<Button>("%ReadyButton").Visible = !model.LocalReady;
        GetNode<Button>("%ReadyButton").Disabled = !hasLocal;
        GetNode<Button>("%CancelReadyButton").Visible = model.LocalReady;
        var start = GetNode<Button>("%StartGameButton");
        start.Visible = model.IsHost;
        start.Disabled = !model.CanStart;

        RenderLoadoutTiles(model, hasLocal);
        RenderChat(model);
    }

    public void RenderChat(WaitingRoomModel model)
    {
        var list = GetNodeOrNull<VBoxContainer>("%ChatMessagesList");
        if (list == null)
            return;

        foreach (var child in list.GetChildren())
        {
            list.RemoveChild(child);
            child.QueueFree();
        }

        foreach (var msg in model.ChatMessages)
        {
            var label = new Label
            {
                Text = $"[{msg.SenderName}] {msg.Content}",
                AutowrapMode = TextServer.AutowrapMode.WordSmart,
            };
            label.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
            list.AddChild(label);
        }

        CallDeferred(MethodName.ScrollChatToBottom);
    }

    private void ScrollChatToBottom()
    {
        var scroll = _chatScroll ?? GetNodeOrNull<ScrollContainer>("%ChatScroll");
        if (scroll == null || !IsInstanceValid(scroll))
            return;
        var vBar = scroll.GetVScrollBar();
        if (vBar != null)
            scroll.ScrollVertical = (int)Math.Ceiling(vBar.MaxValue);
    }

    private void RenderLoadoutTiles(WaitingRoomModel model, bool hasLocal)
    {
        if (_characterTiles != null)
        {
            ClearContainer(_characterTiles);
            var activeWeaponId = model.LocalWeaponId > 0 ? model.LocalWeaponId : GameCatalog.DefaultWeaponId;
            foreach (var ch in GameCatalog.Characters)
            {
                var owned = model.IsCharacterOwned(ch.Id);
                var lv = model.GetOwnedCharacterLevel(ch.Id);
                var selected = ch.Id == model.LocalCharacterId;
                var displayWeaponId = selected ? activeWeaponId : (ch.DefaultWeaponId > 0 ? ch.DefaultWeaponId : GameCatalog.DefaultWeaponId);
                var targetWeaponId = activeWeaponId;
                var tile = BuildCharacterTile(ch, displayWeaponId, owned, lv, selected, hasLocal && owned,
                    () => LoadoutRequested?.Invoke(ch.Id, targetWeaponId));
                _characterTiles.AddChild(tile);
            }
        }

        if (_weaponTiles != null)
        {
            ClearContainer(_weaponTiles);
            _selectedWeaponTile = null;
            var activeWeaponId = model.LocalWeaponId > 0 ? model.LocalWeaponId : GameCatalog.DefaultWeaponId;
            var activeCharId = model.LocalCharacterId > 0 ? model.LocalCharacterId : GameCatalog.DefaultCharacterId;
            foreach (var wp in GameCatalog.Weapons)
            {
                var selected = wp.Id == activeWeaponId;
                var tile = BuildWeaponTile(wp, selected, hasLocal,
                    () => LoadoutRequested?.Invoke(activeCharId, wp.Id));
                _weaponTiles.AddChild(tile);
                if (selected)
                    _selectedWeaponTile = tile;
            }

            if (_selectedWeaponTile != null && (!_hasScrolledWeaponInitially || _lastScrolledWeaponId != activeWeaponId))
            {
                _hasScrolledWeaponInitially = true;
                _lastScrolledWeaponId = activeWeaponId;
                CallDeferred(MethodName.ScrollSelectedWeaponIntoView);
            }
        }
    }

    private void ScrollSelectedWeaponIntoView()
    {
        var scroll = _weaponScroll ?? GetNodeOrNull<ScrollContainer>("%WeaponScroll");
        if (scroll == null || !IsInstanceValid(scroll) || _selectedWeaponTile == null || !IsInstanceValid(_selectedWeaponTile))
            return;
        scroll.EnsureControlVisible(_selectedWeaponTile);
    }

    private static Button BuildWeaponTile(
        WeaponCatalogEntry weapon,
        bool selected,
        bool enabled,
        Action onSelect)
    {
        var meleeTag = weapon.IsMelee ? " [近]" : "";
        var tooltip = $"{weapon.DisplayName}{meleeTag} · {weapon.StatsSummary}";
        var btn = CreateTileButton(
            $"SelectWeapon_{weapon.Id}",
            selected,
            enabled,
            new Vector2(138f, 56f),
            tooltip);
        btn.Pressed += onSelect;

        var margin = new MarginContainer { MouseFilter = MouseFilterEnum.Ignore };
        margin.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        margin.AddThemeConstantOverride("margin_left", 8);
        margin.AddThemeConstantOverride("margin_right", 8);
        margin.AddThemeConstantOverride("margin_top", 4);
        margin.AddThemeConstantOverride("margin_bottom", 4);

        var row = new HBoxContainer
        {
            Alignment = BoxContainer.AlignmentMode.Center,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        row.AddThemeConstantOverride("separation", 6);
        row.AddChild(UiActorArt.CreateWeaponSprite(weapon.Id, widthPx: 32, heightPx: 20));

        var col = new VBoxContainer
        {
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            SizeFlagsVertical = SizeFlags.ShrinkCenter,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        col.AddThemeConstantOverride("separation", 2);

        var nameLabel = new Label
        {
            Text = $"{weapon.CompactName}{meleeTag}",
            ClipText = true,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        nameLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
        nameLabel.Modulate = selected ? UiPalette.TextWarmAccent : UiPalette.TextPrimary;
        col.AddChild(nameLabel);

        var costText = weapon.EnergyCost > 0 ? $"耗蓝 {weapon.EnergyCost}" : "0 耗蓝";
        var modeTag = weapon.ModeShortTag;
        var costLabel = new Label
        {
            Text = string.IsNullOrEmpty(modeTag) ? costText : $"{costText} · {modeTag}",
            ClipText = true,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        costLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontMicro);
        costLabel.Modulate = weapon.EnergyCost > 0 ? new Color("7dd3fc") : new Color("86efac");
        col.AddChild(costLabel);

        row.AddChild(col);
        margin.AddChild(row);
        btn.AddChild(margin);
        return btn;
    }

    private static Button BuildCharacterTile(
        CharacterCatalogEntry entry,
        uint defaultWeaponId,
        bool owned,
        int level,
        bool selected,
        bool enabled,
        Action onSelect)
    {
        var starterWeapon = GameCatalog.GetWeapon(defaultWeaponId);
        var btn = CreateTileButton(
            $"SelectChar_{entry.Id}",
            selected,
            enabled,
            new Vector2(208f, 88f),
            $"{entry.DisplayName} · {starterWeapon.DisplayName}");
        btn.Pressed += onSelect;

        var margin = new MarginContainer
        {
            MouseFilter = MouseFilterEnum.Ignore,
        };
        margin.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        margin.AddThemeConstantOverride("margin_left", 10);
        margin.AddThemeConstantOverride("margin_right", 10);
        margin.AddThemeConstantOverride("margin_top", 8);
        margin.AddThemeConstantOverride("margin_bottom", 8);

        var row = new HBoxContainer
        {
            Alignment = BoxContainer.AlignmentMode.Center,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        row.AddThemeConstantOverride("separation", 10);

        var portraitBox = new CenterContainer
        {
            CustomMinimumSize = new Vector2(48f, 48f),
            SizeFlagsVertical = SizeFlags.ShrinkCenter,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        portraitBox.AddChild(UiActorArt.CreateCharacterPortrait(entry.Id, owned, sizePx: 44));
        row.AddChild(portraitBox);

        var infoCol = new VBoxContainer
        {
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            SizeFlagsVertical = SizeFlags.ShrinkCenter,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        infoCol.AddThemeConstantOverride("separation", 6);

        var topRow = new VBoxContainer
        {
            MouseFilter = MouseFilterEnum.Ignore,
        };
        topRow.AddThemeConstantOverride("separation", 2);

        var nameLabel = new Label
        {
            Text = entry.DisplayName,
            VerticalAlignment = VerticalAlignment.Center,
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            ClipText = true,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        nameLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
        nameLabel.Modulate = owned ? (selected ? UiPalette.TextWarmAccent : UiPalette.TextPrimary) : UiPalette.TextMuted;
        topRow.AddChild(nameLabel);

        if (owned)
        {
            var stars = new StarLevelBar(iconSizePx: 12);
            stars.SizeFlagsHorizontal = SizeFlags.ShrinkBegin;
            stars.Render(level, GameCatalog.MaxCharacterLevel, unlocked: true, iconSizePx: 12);
            topRow.AddChild(stars);
        }
        else
        {
            var lockIcon = UiIcons.CreatePixelIcon(UiIcons.LockPath, 14);
            lockIcon.SizeFlagsHorizontal = SizeFlags.ShrinkBegin;
            topRow.AddChild(lockIcon);
        }
        infoCol.AddChild(topRow);

        var weaponRow = new HBoxContainer
        {
            MouseFilter = MouseFilterEnum.Ignore,
        };
        weaponRow.AddThemeConstantOverride("separation", 8);
        var weaponSprite = UiActorArt.CreateWeaponSprite(defaultWeaponId, widthPx: 40, heightPx: 20);
        if (!owned)
            weaponSprite.Modulate = new Color(1f, 1f, 1f, 0.45f);
        weaponRow.AddChild(weaponSprite);

        var weaponLabel = new Label
        {
            Text = starterWeapon.CompactName,
            VerticalAlignment = VerticalAlignment.Center,
            ClipText = true,
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        weaponLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
        weaponLabel.Modulate = owned ? UiPalette.TextSecondary : UiPalette.TextMuted;
        weaponRow.AddChild(weaponLabel);
        infoCol.AddChild(weaponRow);

        row.AddChild(infoCol);
        margin.AddChild(row);
        btn.AddChild(margin);
        return btn;
    }

    private static Button CreateTileButton(string name, bool selected, bool enabled, Vector2 minSize, string tooltip)
    {
        var btn = new Button
        {
            Name = name,
            Text = "",
            TooltipText = tooltip,
            CustomMinimumSize = minSize,
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            ClipContents = true,
            Disabled = !enabled,
            ToggleMode = true,
            ButtonPressed = selected,
            TextureFilter = TextureFilterEnum.Nearest,
        };

        var normal = new StyleBoxFlat
        {
            AntiAliasing = false,
            BgColor = selected ? UiPalette.RowSelected : UiPalette.RecessedSurface,
            BorderWidthLeft = 2,
            BorderWidthTop = 2,
            BorderWidthRight = 2,
            BorderWidthBottom = 2,
            BorderColor = selected ? UiPalette.RowSelectedBar : UiPalette.Divider,
            ContentMarginLeft = 6f,
            ContentMarginRight = 6f,
            ContentMarginTop = 6f,
            ContentMarginBottom = 6f,
        };
        var hover = (StyleBoxFlat)normal.Duplicate();
        hover.BgColor = selected ? UiPalette.RowSelected : UiPalette.RowHover;
        hover.BorderColor = selected ? UiPalette.RowSelectedBar : UiPalette.TextSecondary;

        var disabled = (StyleBoxFlat)normal.Duplicate();
        disabled.BgColor = new Color(0.06f, 0.08f, 0.12f, 0.72f);
        disabled.BorderColor = new Color(0.14f, 0.18f, 0.25f, 0.7f);

        btn.AddThemeStyleboxOverride("normal", normal);
        btn.AddThemeStyleboxOverride("hover", hover);
        btn.AddThemeStyleboxOverride("pressed", normal);
        btn.AddThemeStyleboxOverride("disabled", disabled);
        btn.AddThemeStyleboxOverride("focus", hover);
        return btn;
    }

    private void SubmitChat()
    {
        if (_chatInput == null)
            return;
        var text = _chatInput.Text.Trim();
        if (string.IsNullOrEmpty(text))
            return;
        _chatInput.Text = "";
        ChatSubmitted?.Invoke(text);
    }

    private void ClearPlayers()
    {
        var parent = GetNode<Container>("%Players");
        var template = GetNode<WaitingPlayerItemView>("%PlayerTemplate");
        foreach (var child in parent.GetChildren())
            if (child != template) { parent.RemoveChild(child); child.QueueFree(); }
    }

    private static void ClearContainer(Container container)
    {
        foreach (var child in container.GetChildren())
        {
            container.RemoveChild(child);
            child.QueueFree();
        }
    }

    public override void OnClose()
    {
        ClearPlayers();
        _selectedWeaponTile = null;
        _hasScrolledWeaponInitially = false;
        _lastScrolledWeaponId = 0;
        LeaveRequested = null;
        ReadyRequested = null;
        StartRequested = null;
        LoadoutRequested = null;
        ChatSubmitted = null;
    }

    public override void OnPause() => ProcessMode = ProcessModeEnum.Disabled;
    public override void OnResume() => ProcessMode = ProcessModeEnum.Inherit;
}
