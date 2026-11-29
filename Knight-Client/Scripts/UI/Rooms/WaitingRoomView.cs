#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Runtime.UI;

namespace SepCore.UI.Rooms;

public partial class WaitingRoomView : UIForm
{
    public event Action? LeaveRequested;
    public event Action<bool>? ReadyRequested;
    public event Action? StartRequested;
    public event Action<uint, uint>? LoadoutRequested;
    public event Action<string>? ChatSubmitted;

    private OptionButton? _characterSelector;
    private OptionButton? _weaponSelector;
    private LineEdit? _chatInput;
    private ScrollContainer? _chatScroll;
    private bool _suppressLoadoutEvents;

    public override void _Ready()
    {
        GetNode<Button>("%LeaveRoomButton").Pressed += () => LeaveRequested?.Invoke();
        GetNode<Button>("%ReadyButton").Pressed += () => ReadyRequested?.Invoke(true);
        GetNode<Button>("%CancelReadyButton").Pressed += () => ReadyRequested?.Invoke(false);
        GetNode<Button>("%StartGameButton").Pressed += () => StartRequested?.Invoke();

        _characterSelector = GetNodeOrNull<OptionButton>("%CharacterSelector");
        if (_characterSelector != null)
            _characterSelector.ItemSelected += OnLoadoutSelectionChanged;

        _weaponSelector = GetNodeOrNull<OptionButton>("%WeaponSelector");
        if (_weaponSelector != null)
            _weaponSelector.ItemSelected += OnLoadoutSelectionChanged;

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
        GetNode<Label>("%RoomCodeLabel").Text = string.IsNullOrEmpty(model.RoomCode) ? "—" : $"房间号：{model.RoomCode}";
        var hasLocal = false;
        foreach (var player in model.Players) hasLocal |= player.Id == model.LocalPlayerId;
        GetNode<Button>("%ReadyButton").Visible = !model.LocalReady;
        GetNode<Button>("%ReadyButton").Disabled = !hasLocal;
        GetNode<Button>("%CancelReadyButton").Visible = model.LocalReady;
        var start = GetNode<Button>("%StartGameButton");
        start.Visible = model.IsHost;
        start.Disabled = !model.CanStart;

        RenderLoadoutSelectors(model, hasLocal);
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
            label.AddThemeFontSizeOverride("font_size", 14);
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

    private void RenderLoadoutSelectors(WaitingRoomModel model, bool hasLocal)
    {
        _suppressLoadoutEvents = true;
        try
        {
            if (_characterSelector != null)
            {
                _characterSelector.Clear();
                var selectedIdx = 0;
                for (var i = 0; i < GameCatalog.Characters.Count; i++)
                {
                    var ch = GameCatalog.Characters[i];
                    var owned = model.IsCharacterOwned(ch.Id);
                    var lv = model.GetOwnedCharacterLevel(ch.Id);
                    var label = owned ? $"{ch.DisplayName} (Lv.{lv})" : $"{ch.DisplayName} (未解锁)";
                    _characterSelector.AddItem(label, (int)ch.Id);
                    _characterSelector.SetItemDisabled(i, !owned);
                    if (ch.Id == model.LocalCharacterId)
                        selectedIdx = i;
                }
                _characterSelector.Selected = selectedIdx;
                _characterSelector.Disabled = !hasLocal;
            }

            if (_weaponSelector != null)
            {
                _weaponSelector.Clear();
                var selectedIdx = 0;
                for (var i = 0; i < GameCatalog.Weapons.Count; i++)
                {
                    var wp = GameCatalog.Weapons[i];
                    _weaponSelector.AddItem(wp.DisplayName, (int)wp.Id);
                    if (wp.Id == model.LocalWeaponId)
                        selectedIdx = i;
                }
                _weaponSelector.Selected = selectedIdx;
                _weaponSelector.Disabled = !hasLocal;
            }
        }
        finally
        {
            _suppressLoadoutEvents = false;
        }
    }

    private void OnLoadoutSelectionChanged(long _)
    {
        if (_suppressLoadoutEvents || _characterSelector == null || _weaponSelector == null)
            return;

        var charId = (uint)Math.Max(1, _characterSelector.GetSelectedId());
        var weaponId = (uint)Math.Max(1, _weaponSelector.GetSelectedId());
        LoadoutRequested?.Invoke(charId, weaponId);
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

    public override void OnClose()
    {
        ClearPlayers();
        LeaveRequested = null;
        ReadyRequested = null;
        StartRequested = null;
        LoadoutRequested = null;
        ChatSubmitted = null;
    }

    public override void OnPause() => ProcessMode = ProcessModeEnum.Disabled;
    public override void OnResume() => ProcessMode = ProcessModeEnum.Inherit;
}
