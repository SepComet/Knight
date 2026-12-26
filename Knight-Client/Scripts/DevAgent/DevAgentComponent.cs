#nullable enable
using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Threading;
using System.Threading.Tasks;
using Godot;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Procedure;
using SepCore.Runtime.Component;
using SepCore.Runtime.Network;
using SepCore.Runtime.UI;
using SepCore.UI;

namespace SepCore.DevAgent;

/// <summary>
/// Lightweight dev-only localhost HTTP control autoload for multi-instance automated testing.
/// Disabled with zero overhead when <c>--dev-agent-port</c> is not provided.
/// </summary>
public partial class DevAgentComponent : GlobalComponent
{
    private const int MaxUiItemsPerCategory = 64;
    private static readonly TimeSpan MainThreadTimeout = TimeSpan.FromSeconds(5);
    private static readonly TimeSpan ScreenshotTimeout = TimeSpan.FromSeconds(10);

    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        PropertyNameCaseInsensitive = true,
        DefaultIgnoreCondition = JsonIgnoreCondition.Never,
    };

    private DevAgentConfig _config = new(0, "");
    private HttpListener? _listener;
    private CancellationTokenSource? _cts;
    private readonly ConcurrentQueue<Action> _mainThreadQueue = new();
    private volatile bool _shuttingDown;

    public override void _Ready()
    {
        _config = DevAgentConfig.Parse(OS.GetCmdlineUserArgs());
        if (!_config.IsEnabled)
        {
            SetProcess(false);
            return;
        }

        ProcessMode = ProcessModeEnum.Always;
        _shuttingDown = false;
        _cts = new CancellationTokenSource();

        var prefix = $"http://127.0.0.1:{_config.Port}/";
        try
        {
            _listener = new HttpListener();
            _listener.Prefixes.Add(prefix);
            _listener.Start();
            GD.Print($"[DevAgent] Listening on {prefix} (instance_id={_config.InstanceId})");
            _ = Task.Run(() => AcceptLoopAsync(_cts.Token));
        }
        catch (Exception ex)
        {
            GD.PushError($"[DevAgent] Failed to start listener on {prefix}: {ex.Message}");
            StopServer();
            SetProcess(false);
        }
    }

    public override void _Process(double delta)
    {
        while (_mainThreadQueue.TryDequeue(out var action))
        {
            action();
        }
    }

    public override void _ExitTree()
    {
        StopServer();
    }

    private void StopServer()
    {
        _shuttingDown = true;

        var cts = Interlocked.Exchange(ref _cts, null);
        if (cts != null)
        {
            try { cts.Cancel(); }
            catch (ObjectDisposedException) { }
            cts.Dispose();
        }

        var listener = Interlocked.Exchange(ref _listener, null);
        if (listener != null)
        {
            try
            {
                if (listener.IsListening)
                    listener.Stop();
            }
            catch (ObjectDisposedException) { }
            catch (HttpListenerException) { }

            try { listener.Close(); }
            catch (ObjectDisposedException) { }
        }

        while (_mainThreadQueue.TryDequeue(out _))
        {
        }
    }

    private async Task AcceptLoopAsync(CancellationToken ct)
    {
        while (!ct.IsCancellationRequested && !_shuttingDown)
        {
            var listener = _listener;
            if (listener == null || !listener.IsListening)
                break;

            HttpListenerContext context;
            try
            {
                context = await listener.GetContextAsync().WaitAsync(ct).ConfigureAwait(false);
            }
            catch (OperationCanceledException)
            {
                break;
            }
            catch (HttpListenerException)
            {
                break;
            }
            catch (ObjectDisposedException)
            {
                break;
            }
            catch (Exception ex)
            {
                if (!_shuttingDown)
                    GD.PushWarning($"[DevAgent] Accept error: {ex.Message}");
                continue;
            }

            _ = Task.Run(() => HandleRequestAsync(context, ct), CancellationToken.None);
        }
    }

    private async Task HandleRequestAsync(HttpListenerContext context, CancellationToken ct)
    {
        var method = context.Request.HttpMethod.ToUpperInvariant();
        var path = (context.Request.Url?.AbsolutePath ?? "/").TrimEnd('/');
        if (string.IsNullOrEmpty(path))
            path = "/";

        try
        {
            switch (path)
            {
                case "/health":
                    if (method != "GET")
                    {
                        await WriteJsonAsync(context.Response, 405, new ErrorResponse(false, "Method not allowed")).ConfigureAwait(false);
                        return;
                    }
                    await WriteJsonAsync(context.Response, 200, new HealthResponse(true, _config.InstanceId, System.Environment.ProcessId)).ConfigureAwait(false);
                    return;

                case "/state":
                    if (method != "GET")
                    {
                        await WriteJsonAsync(context.Response, 405, new ErrorResponse(false, "Method not allowed")).ConfigureAwait(false);
                        return;
                    }
                    var state = await RunOnMainThreadAsync(CaptureStateOnMainThread, MainThreadTimeout, ct).ConfigureAwait(false);
                    await WriteJsonAsync(context.Response, 200, state).ConfigureAwait(false);
                    return;

                case "/action":
                case "/act":
                    if (method != "POST")
                    {
                        await WriteJsonAsync(context.Response, 405, new ErrorResponse(false, "Method not allowed")).ConfigureAwait(false);
                        return;
                    }
                    await HandleActionAsync(context, ct).ConfigureAwait(false);
                    return;

                case "/screenshot":
                    if (method != "POST")
                    {
                        await WriteJsonAsync(context.Response, 405, new ErrorResponse(false, "Method not allowed")).ConfigureAwait(false);
                        return;
                    }
                    await HandleScreenshotAsync(context, ct).ConfigureAwait(false);
                    return;

                default:
                    await WriteJsonAsync(context.Response, 404, new ErrorResponse(false, $"Unknown endpoint: {path}")).ConfigureAwait(false);
                    return;
            }
        }
        catch (TimeoutException)
        {
            await TryWriteErrorAsync(context.Response, 504, "Main thread execution timed out").ConfigureAwait(false);
        }
        catch (OperationCanceledException)
        {
            await TryWriteErrorAsync(context.Response, 503, "DevAgent is shutting down").ConfigureAwait(false);
        }
        catch (Exception ex)
        {
            await TryWriteErrorAsync(context.Response, 500, ex.Message).ConfigureAwait(false);
        }
    }

    private async Task HandleActionAsync(HttpListenerContext context, CancellationToken ct)
    {
        var body = await ReadBodyAsync(context.Request).ConfigureAwait(false);
        ActionRequest? req;
        try
        {
            req = string.IsNullOrWhiteSpace(body)
                ? null
                : JsonSerializer.Deserialize<ActionRequest>(body, JsonOptions);
        }
        catch (JsonException ex)
        {
            await WriteJsonAsync(context.Response, 400, new ErrorResponse(false, $"Invalid JSON: {ex.Message}")).ConfigureAwait(false);
            return;
        }

        if (req == null || string.IsNullOrWhiteSpace(req.Type))
        {
            await WriteJsonAsync(context.Response, 400, new ErrorResponse(false, "Missing required field: type")).ConfigureAwait(false);
            return;
        }

        var actionType = req.Type.Trim().ToLowerInvariant();
        if (actionType == "quit")
        {
            await WriteJsonAsync(context.Response, 200, new ActionResult(true, "quit", null, null, null, null, null)).ConfigureAwait(false);
            _mainThreadQueue.Enqueue(() => GetTree()?.Quit(0));
            return;
        }

        var (statusCode, payload) = await RunOnMainThreadAsync(
            () => ExecuteActionOnMainThread(actionType, req),
            MainThreadTimeout,
            ct).ConfigureAwait(false);

        await WriteJsonAsync(context.Response, statusCode, payload).ConfigureAwait(false);
    }

    private async Task HandleScreenshotAsync(HttpListenerContext context, CancellationToken ct)
    {
        var body = await ReadBodyAsync(context.Request).ConfigureAwait(false);
        ScreenshotRequest? req = null;
        if (!string.IsNullOrWhiteSpace(body))
        {
            try
            {
                req = JsonSerializer.Deserialize<ScreenshotRequest>(body, JsonOptions);
            }
            catch (JsonException ex)
            {
                await WriteJsonAsync(context.Response, 400, new ErrorResponse(false, $"Invalid JSON: {ex.Message}")).ConfigureAwait(false);
                return;
            }
        }

        var targetPath = string.IsNullOrWhiteSpace(req?.Path)
            ? Path.Combine(
                Path.GetTempPath(),
                $"knight_devagent_{(string.IsNullOrEmpty(_config.InstanceId) ? "client" : _config.InstanceId)}_{DateTimeOffset.UtcNow.ToUnixTimeMilliseconds()}.png")
            : Path.GetFullPath(req.Path.Trim());

        var parentDir = Path.GetDirectoryName(targetPath);
        if (!string.IsNullOrEmpty(parentDir))
            Directory.CreateDirectory(parentDir);

        var (statusCode, payload) = await RunOnMainThreadAsync(
            () => CaptureScreenshotOnMainThread(targetPath),
            ScreenshotTimeout,
            ct).ConfigureAwait(false);

        await WriteJsonAsync(context.Response, statusCode, payload).ConfigureAwait(false);
    }

    private Task<T> RunOnMainThreadAsync<T>(Func<T> work, TimeSpan timeout, CancellationToken ct)
    {
        if (_shuttingDown)
            return Task.FromCanceled<T>(ct.IsCancellationRequested ? ct : new CancellationToken(true));

        var tcs = new TaskCompletionSource<T>(TaskCreationOptions.RunContinuationsAsynchronously);
        _mainThreadQueue.Enqueue(() =>
        {
            if (_shuttingDown)
            {
                tcs.TrySetCanceled();
                return;
            }

            try
            {
                tcs.TrySetResult(work());
            }
            catch (Exception ex)
            {
                tcs.TrySetException(ex);
            }
        });

        return tcs.Task.WaitAsync(timeout, ct);
    }

    // ---------------------------------------------------------------- Main-Thread Handlers

    private StateResponse CaptureStateOnMainThread()
    {
        var tree = GetTree();
        var currentScene = tree?.CurrentScene;
        var scenePath = currentScene?.SceneFilePath ?? "";
        var procedureName = ProcedureComponent.Instance?.CurrentProcedureType?.Name ?? "";

        var netClient = NetworkComponent.Instance?.Client;
        var networkState = new NetworkStateDto(
            netClient?.State.ToString() ?? "Disconnected",
            netClient?.Uid ?? 0UL,
            netClient?.Name ?? "");

        RoomStateDto? roomState = null;
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp?.CurrentRoom is { } room)
        {
            var members = new List<RoomMemberDto>(room.Members.Count);
            foreach (var m in room.Members)
            {
                members.Add(new RoomMemberDto(
                    m.Uid,
                    m.Name,
                    m.Ready,
                    m.CharacterId > 0 ? m.CharacterId : GameCatalog.DefaultCharacterId,
                    m.WeaponId > 0 ? m.WeaponId : GameCatalog.DefaultWeaponId,
                    m.CharacterLevel > 0 ? m.CharacterLevel : 1u));
            }

            var chatMessages = uiApp.Waiting.Model.ChatMessages;
            RoomChatMessageDto? latestChat = null;
            if (chatMessages.Count > 0)
            {
                var last = chatMessages[^1];
                latestChat = new RoomChatMessageDto(last.SenderUid, last.SenderName, last.Content, last.TimestampMs);
            }

            roomState = new RoomStateDto(
                room.RoomId,
                room.State.ToString(),
                room.OwnerUid,
                uiApp.Waiting.Model.LocalCharacterId,
                uiApp.Waiting.Model.LocalWeaponId,
                chatMessages.Count,
                latestChat,
                members);
        }

        BattleStateDto? battleState = null;
        if (currentScene is BattleWorld world && world.ActiveSession is { } session)
        {
            var entities = new List<BattleEntityDto>(session.Entities.Count);
            var pickups = new List<BattlePickupDto>();
            var shopStands = new List<BattleShopStandDto>();
            var destructibles = new List<BattleDestructibleDto>();
            var enemyCount = 0;
            var bossCount = 0;
            var pickupCount = 0;
            var localHp = 0;
            var localMaxHp = 0;
            var localSkillCdRem = 0f;
            var localSkillCdTotal = 0f;
            uint localStatusFlags = 0;

            foreach (var entity in session.Entities.Values.OrderBy(e => e.EntityId))
            {
                Vector2 godotPos;
                if (world.EntityViews.TryGetValue(entity.EntityId, out var view) && GodotObject.IsInstanceValid(view.Node))
                    godotPos = view.Node.GlobalPosition;
                else
                    godotPos = world.ActiveMap.WorldToGodot(entity.PosX, entity.PosY);

                if (entity.Type == EntityType.EntityEnemy && entity.Hp > 0) enemyCount++;
                else if (entity.Type == EntityType.EntityBoss && entity.Hp > 0) bossCount++;
                else if (entity.Type == EntityType.EntityPickup)
                {
                    pickupCount++;
                    pickups.Add(new BattlePickupDto(
                        entity.EntityId,
                        entity.ConfigId,
                        entity.PosX,
                        entity.PosY,
                        entity.State.ToString(),
                        GameCatalog.IsAutoMagnetResourcePickup(entity.ConfigId)));
                }
                else if (entity.Type == EntityType.EntityShopStand)
                {
                    shopStands.Add(new BattleShopStandDto(
                        entity.EntityId,
                        entity.PosX,
                        entity.PosY,
                        entity.ShopItemConfigId,
                        entity.ShopPrice));
                }
                else if (entity.Type == EntityType.EntityDestructible)
                {
                    destructibles.Add(new BattleDestructibleDto(
                        entity.EntityId,
                        entity.PosX,
                        entity.PosY,
                        entity.ConfigId,
                        entity.Hp,
                        entity.MaxHp));
                }

                if (entity.EntityId == world.LocalPlayerEntityId)
                {
                    localHp = entity.Hp;
                    localMaxHp = entity.MaxHp;
                    localSkillCdRem = entity.SkillCdRemaining;
                    localSkillCdTotal = entity.SkillCdTotal;
                    localStatusFlags = entity.StatusFlags;
                }

                entities.Add(new BattleEntityDto(
                    entity.EntityId,
                    entity.PlayerUid,
                    entity.Type.ToString(),
                    entity.ConfigId,
                    entity.WeaponId,
                    entity.PosX,
                    entity.PosY,
                    godotPos.X,
                    godotPos.Y,
                    entity.Facing,
                    entity.State.ToString(),
                    entity.Hp,
                    entity.MaxHp,
                    entity.SkillCdRemaining,
                    entity.StatusFlags,
                    entity.Gold,
                    entity.SecondaryWeaponId,
                    entity.ShopPrice,
                    entity.ShopItemConfigId,
                    entity.EnhanceFlags,
                    entity.State == EntityAnimState.AnimDowned,
                    entity.DownedRatio,
                    entity.ReviveRatio,
                    entity.Type == EntityType.EntityField ? entity.FieldKind.ToString() : "",
                    entity.Type == EntityType.EntityField ? entity.FieldTier : 0u,
                    entity.ElementStatusMask,
                    entity.MarkMask,
                    entity.ChargeRatio,
                    entity.LinkedTargetId,
                    entity.BossMechFlags));
            }

            var netSyncSnapshot = world.GetNetSyncSnapshot();
            var netSyncDto = new NetSyncStateDto(
                netSyncSnapshot.PredictionEnabled,
                netSyncSnapshot.InterpolationEnabled,
                netSyncSnapshot.Expanded,
                netSyncSnapshot.Fps,
                netSyncSnapshot.RttMs,
                netSyncSnapshot.LossRate,
                netSyncSnapshot.ReconciliationsPerSecond,
                netSyncSnapshot.AveragePositionError);

            MatchResultDto? matchResultDto = null;
            if (session.LastGameResult is { } gr)
            {
                var pResults = new List<MatchPlayerResultDto>(gr.Results.Count);
                foreach (var pr in gr.Results)
                {
                    pResults.Add(new MatchPlayerResultDto(
                        pr.Uid,
                        pr.Kills,
                        pr.DamageDealt,
                        pr.DamageTaken,
                        pr.Alive,
                        pr.CoinsEarned,
                        pr.CoinsProgress,
                        pr.CoinsKills,
                        pr.CoinsGoldConvert,
                        pr.CoinsBonus,
                        pr.GoldRemaining));
                }
                matchResultDto = new MatchResultDto(gr.MatchId, gr.Outcome.ToString(), gr.DurationSec, pResults);
            }

            var floorNodes = new List<FloorNodeDto>();
            if (session.CurrentFloorLayout is { } floorLayout)
            {
                foreach (var node in floorLayout.Nodes)
                {
                    floorNodes.Add(new FloorNodeDto(
                        node.NodeId,
                        node.GridX,
                        node.GridY,
                        node.MapId,
                        node.Role,
                        node.DoorsMask,
                        node.Visited,
                        node.Cleared));
                }
            }

            var resultShown = UIComponent.Instance?.FindView(UIFormType.RoundSettlementForm) != null;
            PickupRejectStateDto? lastPickupReject = world.LastPickupRejectSeq > 0
                ? new PickupRejectStateDto(
                    world.LastPickupRejectSeq,
                    world.LastPickupRejectReason.ToString(),
                    world.LastPickupRejectMessage,
                    world.LastPickupRejectItemConfigId,
                    world.LastPickupRejectTargetEntityId)
                : null;

            var comboCounts = new Dictionary<string, int>(world.ComboEventCounts);
            var recentCombos = new List<ComboEventDto>(world.RecentComboEvents.Count);
            foreach (var ce in world.RecentComboEvents)
            {
                recentCombos.Add(new ComboEventDto(
                    ce.Kind,
                    ce.PosX,
                    ce.PosY,
                    ce.Radius,
                    ce.ActorId,
                    ce.TargetId));
            }

            battleState = new BattleStateDto(
                session.CurrentMapId,
                session.CurrentRoomIndex,
                session.TotalRooms,
                session.MajorStage,
                session.MinorStage,
                session.TotalMinorStages,
                session.CurrentNodeId,
                session.CurrentDoorsMask,
                session.CurrentRoomRole,
                session.CurrentTransitionSeq,
                session.DungeonSeed,
                session.MapSequence.ToList(),
                session.DoorOpen,
                enemyCount,
                bossCount,
                pickupCount,
                localHp,
                localMaxHp,
                localSkillCdRem,
                localSkillCdTotal,
                localStatusFlags,
                world.LocalCharacterId,
                world.LocalWeaponId,
                world.LocalSecondaryWeaponId,
                world.LocalGold,
                world.TouchUiVisible,
                world.PrimaryButtonMode,
                world.GroundBubbleVisible,
                world.GroundBubbleText,
                world.AutoAimTargetId,
                world.AutoAimTargetKindName,
                resultShown,
                matchResultDto,
                session.LastSnapshotTick,
                session.LastAckedInputSeq,
                world.LocalPlayerEntityId,
                floorNodes,
                pickups,
                shopStands,
                destructibles,
                lastPickupReject,
                entities,
                netSyncDto,
                world.LocalPlayerDowned,
                world.LocalDownedRatio,
                world.LocalReviveRatio,
                world.WaveWarningCount,
                world.LastWaveIndex,
                world.LastWaveTotalWaves,
                comboCounts,
                recentCombos,
                world.LocalChargeRatio,
                world.BeamEventCount,
                world.LastBeamHitCount,
                world.TelegraphEventCount,
                world.LastTelegraphKind,
                session.MajorStage,
                session.MinorStage,
                world.TalentSelectActive,
                world.TalentOfferSeq,
                world.TalentOptions.ToList(),
                world.TalentSelectedCount,
                world.TalentTotalVoters,
                world.TalentRemainingSec,
                world.OwnedTalents.ToList());
        }

        MatchHistoryStateDto? matchHistoryState = null;
        ProfileStateDto? profileState = null;
        ShopStateDto? shopState = null;
        LeaderboardStateDto? leaderboardState = null;
        var activeModal = "";
        if (uiApp != null)
        {
            var entries = new List<MatchHistoryEntryDto>(uiApp.MainMenu.MatchHistory.Count);
            foreach (var e in uiApp.MainMenu.MatchHistory)
            {
                entries.Add(new MatchHistoryEntryDto(
                    e.MatchId, e.Outcome, e.DurationSec, e.Seed,
                    e.Kills, e.DamageDealt, e.DamageTaken, e.Alive, e.FinishedAt));
            }
            matchHistoryState = new MatchHistoryStateDto(
                uiApp.MainMenu.HistoryVisible,
                uiApp.MainMenu.HistoryLoading,
                uiApp.MainMenu.HistoryMessage,
                entries);

            var ownedChars = new List<OwnedCharacterDto>(uiApp.MainMenu.OwnedCharacters.Count);
            foreach (var ch in uiApp.MainMenu.OwnedCharacters)
                ownedChars.Add(new OwnedCharacterDto(ch.CharacterId, ch.Level));
            profileState = new ProfileStateDto(uiApp.MainMenu.Coins, ownedChars);

            shopState = new ShopStateDto(
                uiApp.MainMenu.ShopVisible,
                uiApp.MainMenu.ShopLoading,
                uiApp.MainMenu.ShopMessage);

            var lbEntries = new List<LeaderboardEntryDto>(uiApp.MainMenu.LeaderboardEntries.Count);
            foreach (var le in uiApp.MainMenu.LeaderboardEntries)
            {
                lbEntries.Add(new LeaderboardEntryDto(
                    le.Rank,
                    le.MatchId,
                    le.DurationSec,
                    le.Players.ToList(),
                    le.Uid,
                    le.Name,
                    le.TotalKills,
                    le.Matches));
            }
            leaderboardState = new LeaderboardStateDto(
                uiApp.MainMenu.LeaderboardVisible,
                uiApp.MainMenu.LeaderboardType,
                uiApp.MainMenu.LeaderboardLoading,
                uiApp.MainMenu.LeaderboardMessage,
                lbEntries.Count,
                lbEntries);

            activeModal = uiApp.MainMenu.ActiveModalName;
        }

        var uiState = CollectUiState(tree?.Root);
        return new StateResponse(
            true,
            _config.InstanceId,
            scenePath,
            procedureName,
            activeModal,
            networkState,
            profileState,
            shopState,
            leaderboardState,
            roomState,
            battleState,
            matchHistoryState,
            uiState);
    }

    private (int StatusCode, object Payload) ExecuteActionOnMainThread(string actionType, ActionRequest req)
    {
        return actionType switch
        {
            "click_button" => ExecuteClickButton(req),
            "set_text" => ExecuteSetText(req),
            "set_input" => ExecuteSetInput(req),
            "clear_input" => ExecuteClearInput(),
            "set_touch_ui" => ExecuteSetTouchUi(req),
            "swap_weapon" => ExecuteSwapWeapon(),
            "select_talent" => ExecuteSelectTalent(req),
            "set_prediction" => ExecuteSetPrediction(req),
            "set_interpolation" => ExecuteSetInterpolation(req),
            "toggle_net_debug" => ExecuteToggleNetDebug(req),
            "inject_prediction_offset" => ExecuteInjectPredictionOffset(req),
            "open_match_history" => ExecuteMatchHistoryAction(open: true, refresh: false),
            "refresh_match_history" => ExecuteMatchHistoryAction(open: true, refresh: true),
            "close_match_history" => ExecuteMatchHistoryAction(open: false, refresh: false),
            "open_shop" => ExecuteOpenShop(),
            "unlock_character" => ExecuteUnlockCharacter(req),
            "upgrade_character" => ExecuteUpgradeCharacter(req),
            "open_leaderboard" => ExecuteOpenLeaderboard(req),
            "set_loadout" => ExecuteSetLoadout(req),
            "send_chat" => ExecuteSendChat(req),
            "close_modal" => ExecuteCloseModal(),
            _ => (400, new ErrorResponse(false, $"Unsupported action type: {actionType}")),
        };
    }

    private (int StatusCode, object Payload) ExecuteClickButton(ActionRequest req)
    {
        var hasName = !string.IsNullOrWhiteSpace(req.Name);
        var hasText = !string.IsNullOrWhiteSpace(req.Text);
        if (!hasName && !hasText)
            return (400, new ErrorResponse(false, "click_button requires name or text"));

        var buttons = new List<BaseButton>();
        CollectVisibleNodes(GetTree()?.Root, buttons, b => !b.Disabled);

        BaseButton? matched = null;
        if (hasName)
        {
            var targetName = req.Name!.Trim();
            matched = buttons.FirstOrDefault(b =>
                string.Equals(b.Name.ToString(), targetName, StringComparison.Ordinal)
                && (!hasText || MatchesButtonText(b, req.Text!.Trim(), exactOnly: false)));
        }
        else if (hasText)
        {
            var targetText = req.Text!.Trim();
            matched = buttons.FirstOrDefault(b => MatchesButtonText(b, targetText, exactOnly: true))
                ?? buttons.FirstOrDefault(b => MatchesButtonText(b, targetText, exactOnly: false));
        }

        if (matched == null)
            return (404, new ErrorResponse(false, $"No visible enabled button matched (name='{req.Name}', text='{req.Text}')"));

        if (matched.ToggleMode)
            matched.ButtonPressed = !matched.ButtonPressed;
        matched.EmitSignal(BaseButton.SignalName.Pressed);

        return (200, new ActionResult(
            true,
            "click_button",
            matched.Name.ToString(),
            GetButtonText(matched),
            matched.GetPath().ToString(),
            null,
            null));
    }

    private (int StatusCode, object Payload) ExecuteSetText(ActionRequest req)
    {
        var hasName = !string.IsNullOrWhiteSpace(req.Name);
        var hasPlaceholder = !string.IsNullOrWhiteSpace(req.Placeholder);
        if (!hasName && !hasPlaceholder)
            return (400, new ErrorResponse(false, "set_text requires name or placeholder"));

        var value = req.Text ?? "";
        var inputs = new List<Control>();
        CollectVisibleNodes(GetTree()?.Root, inputs, n => n is LineEdit or TextEdit);

        Control? matched = null;
        if (hasName)
        {
            var targetName = req.Name!.Trim();
            matched = inputs.FirstOrDefault(c => string.Equals(c.Name.ToString(), targetName, StringComparison.Ordinal));
        }
        else if (hasPlaceholder)
        {
            var targetPlaceholder = req.Placeholder!.Trim();
            matched = inputs.FirstOrDefault(c => MatchesPlaceholder(c, targetPlaceholder, exactOnly: true))
                ?? inputs.FirstOrDefault(c => MatchesPlaceholder(c, targetPlaceholder, exactOnly: false));
        }

        if (matched == null)
            return (404, new ErrorResponse(false, $"No visible text input matched (name='{req.Name}', placeholder='{req.Placeholder}')"));

        if (matched is LineEdit lineEdit)
        {
            lineEdit.Text = value;
            lineEdit.EmitSignal(LineEdit.SignalName.TextChanged, value);
        }
        else if (matched is TextEdit textEdit)
        {
            textEdit.Text = value;
            textEdit.EmitSignal(TextEdit.SignalName.TextChanged);
        }

        return (200, new ActionResult(
            true,
            "set_text",
            matched.Name.ToString(),
            value,
            matched.GetPath().ToString(),
            null,
            null));
    }

    private (int StatusCode, object Payload) ExecuteSetInput(ActionRequest req)
    {
        var localInput = FindActiveLocalInput();
        if (localInput == null)
            return (404, new ErrorResponse(false, "No active LocalPlayerInput found in current scene"));

        var move = new Vector2(req.MoveX ?? 0f, req.MoveY ?? 0f);
        float? aimRadians = req.AimDeg.HasValue && float.IsFinite(req.AimDeg.Value)
            ? Mathf.DegToRad(req.AimDeg.Value)
            : null;
        double? durationSeconds = req.DurationMs is > 0
            ? req.DurationMs.Value / 1000.0
            : null;

        localInput.SetSyntheticInput(
            move,
            aimRadians,
            req.Attack ?? false,
            req.Interact ?? false,
            durationSeconds,
            req.Skill ?? false,
            req.SwapWeapon ?? false);

        return (200, new ActionResult(true, "set_input", null, null, null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteClearInput()
    {
        var localInput = FindActiveLocalInput();
        localInput?.ClearSyntheticInput();
        return (200, new ActionResult(true, "clear_input", null, null, null, localInput != null, null));
    }

    private (int StatusCode, object Payload) ExecuteSetTouchUi(ActionRequest req)
    {
        if (GetTree()?.CurrentScene is not BattleWorld world)
            return (404, new ErrorResponse(false, "Current scene is not BattleWorld"));

        var target = req.Enabled ?? !world.TouchUiVisible;
        var visible = world.SetTouchUiEnabled(target);
        return (200, new ActionResult(true, "set_touch_ui", null, null, null, null, null, visible, null));
    }

    private (int StatusCode, object Payload) ExecuteSwapWeapon()
    {
        var localInput = FindActiveLocalInput();
        if (localInput == null)
            return (404, new ErrorResponse(false, "No active LocalPlayerInput found in current scene"));

        localInput.RequestSwitchWeapon();
        return (200, new ActionResult(true, "swap_weapon", null, null, null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteSelectTalent(ActionRequest req)
    {
        if (GetTree()?.CurrentScene is not BattleWorld world)
            return (404, new ErrorResponse(false, "Current scene is not BattleWorld"));

        if (!req.TalentId.HasValue && !req.Index.HasValue)
            return (400, new ErrorResponse(false, "select_talent requires talent_id or index"));

        if (!world.TrySubmitTalentSelection(req.TalentId, req.Index, out var selectedTalentId, out var offerSeq, out var error))
            return (409, new ErrorResponse(false, error));

        return (200, new ActionResult(
            true,
            "select_talent",
            TalentCatalog.Get(selectedTalentId).Name,
            selectedTalentId.ToString(),
            null,
            null,
            null,
            TalentId: selectedTalentId,
            OfferSeq: offerSeq));
    }

    private (int StatusCode, object Payload) ExecuteSetPrediction(ActionRequest req)
    {
        if (GetTree()?.CurrentScene is not BattleWorld world)
            return (404, new ErrorResponse(false, "Current scene is not BattleWorld"));

        var target = req.Enabled ?? !world.PredictionEnabled;
        world.SetPredictionEnabled(target);
        return (200, new ActionResult(true, "set_prediction", null, null, null, null, null, target, null));
    }

    private (int StatusCode, object Payload) ExecuteSetInterpolation(ActionRequest req)
    {
        if (GetTree()?.CurrentScene is not BattleWorld world)
            return (404, new ErrorResponse(false, "Current scene is not BattleWorld"));

        var target = req.Enabled ?? !world.InterpolationEnabled;
        world.SetInterpolationEnabled(target);
        return (200, new ActionResult(true, "set_interpolation", null, null, null, null, null, target, null));
    }

    private (int StatusCode, object Payload) ExecuteToggleNetDebug(ActionRequest req)
    {
        if (GetTree()?.CurrentScene is not BattleWorld world)
            return (404, new ErrorResponse(false, "Current scene is not BattleWorld"));

        bool expanded;
        if (req.Expanded.HasValue)
        {
            world.SetHudDebugExpanded(req.Expanded.Value);
            expanded = world.HudDebugExpanded;
        }
        else if (req.Enabled.HasValue)
        {
            world.SetHudDebugExpanded(req.Enabled.Value);
            expanded = world.HudDebugExpanded;
        }
        else
        {
            expanded = world.ToggleHudDebugExpanded();
        }

        return (200, new ActionResult(true, "toggle_net_debug", null, null, null, null, null, null, expanded));
    }

    private (int StatusCode, object Payload) ExecuteInjectPredictionOffset(ActionRequest req)
    {
        if (GetTree()?.CurrentScene is not BattleWorld world)
            return (404, new ErrorResponse(false, "Current scene is not BattleWorld"));

        var dx = req.Dx ?? 0f;
        var dy = req.Dy ?? 0f;
        if (!float.IsFinite(dx) || !float.IsFinite(dy))
            return (400, new ErrorResponse(false, "dx and dy must be finite numbers"));

        if (!world.InjectPredictionOffset(dx, dy))
            return (409, new ErrorResponse(false, "Cannot inject prediction offset (prediction disabled or local player unavailable)"));

        return (200, new ActionResult(true, "inject_prediction_offset", null, null, null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteMatchHistoryAction(bool open, bool refresh)
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));

        if (!open)
        {
            uiApp.CloseMatchHistory();
            return (200, new ActionResult(true, "close_match_history", null, null, null, null, null));
        }

        if (refresh)
            uiApp.RefreshMatchHistory();
        else
            uiApp.OpenMatchHistory();

        return (200, new ActionResult(true, refresh ? "refresh_match_history" : "open_match_history", null, null, null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteOpenShop()
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));
        uiApp.OpenShop();
        return (200, new ActionResult(true, "open_shop", null, null, null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteUnlockCharacter(ActionRequest req)
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));
        var charId = req.CharacterId ?? 0u;
        if (charId == 0u)
            return (400, new ErrorResponse(false, "unlock_character requires positive character_id"));
        uiApp.UnlockCharacter(charId);
        return (200, new ActionResult(true, "unlock_character", null, charId.ToString(), null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteUpgradeCharacter(ActionRequest req)
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));
        var charId = req.CharacterId ?? 0u;
        if (charId == 0u)
            return (400, new ErrorResponse(false, "upgrade_character requires positive character_id"));
        uiApp.UpgradeCharacter(charId);
        return (200, new ActionResult(true, "upgrade_character", null, charId.ToString(), null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteOpenLeaderboard(ActionRequest req)
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));
        var boardType = !string.IsNullOrWhiteSpace(req.BoardType) ? req.BoardType!
            : (!string.IsNullOrWhiteSpace(req.Text) ? req.Text! : "speedrun");
        uiApp.OpenLeaderboard(boardType);
        return (200, new ActionResult(true, "open_leaderboard", null, boardType, null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteSetLoadout(ActionRequest req)
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));
        var charId = req.CharacterId ?? uiApp.Waiting.Model.LocalCharacterId;
        var defaultWeaponId = SepCore.Battle.GameCatalog.GetCharacter(charId).DefaultWeaponId;
        var weaponId = req.WeaponId ?? (defaultWeaponId > 0 ? defaultWeaponId : uiApp.Waiting.Model.LocalWeaponId);
        uiApp.SetLoadout(charId, weaponId);
        return (200, new ActionResult(true, "set_loadout", null, $"{charId}:{weaponId}", null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteSendChat(ActionRequest req)
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));
        var content = !string.IsNullOrWhiteSpace(req.Content) ? req.Content! : (req.Text ?? "");
        if (string.IsNullOrWhiteSpace(content))
            return (400, new ErrorResponse(false, "send_chat requires content or text"));
        uiApp.SendRoomChat(content);
        return (200, new ActionResult(true, "send_chat", null, content, null, null, null));
    }

    private (int StatusCode, object Payload) ExecuteCloseModal()
    {
        var uiApp = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (uiApp == null)
            return (404, new ErrorResponse(false, "UiApplication not available"));
        uiApp.CloseAllModals();
        return (200, new ActionResult(true, "close_modal", null, null, null, null, null));
    }

    private (int StatusCode, object Payload) CaptureScreenshotOnMainThread(string targetPath)
    {
        var texture = GetViewport()?.GetTexture();
        if (texture == null)
            return (500, new ErrorResponse(false, "Viewport texture is unavailable"));

        using var image = texture.GetImage();
        if (image == null)
            return (500, new ErrorResponse(false, "Failed to capture viewport image"));

        // project.godot 开启 viewport/hdr_2d=true，GetTexture() 返回线性 HDR 缓冲。
        // 直接 SavePng 会跳过屏幕显示时的 sRGB 编码，导致暗部/中间调明显偏暗。
        // LinearToSrgb() 仅支持 Rgb8/Rgba8，故先降为 8-bit 线性再做 sRGB 编码，
        // 使截图亮度与肉眼所见一致（也避免视觉体检把深色 UI 误判为黑屏）。
        var fmt = image.GetFormat();
        if (fmt != Image.Format.Rgb8 && fmt != Image.Format.Rgba8)
            image.Convert(Image.Format.Rgba8);
        image.LinearToSrgb();

        var err = image.SavePng(targetPath);
        if (err != Godot.Error.Ok)
            return (500, new ErrorResponse(false, $"SavePng failed: {err}"));

        return (200, new ScreenshotResponse(true, targetPath, image.GetWidth(), image.GetHeight()));
    }

    private LocalPlayerInput? FindActiveLocalInput()
    {
        var currentScene = GetTree()?.CurrentScene;
        if (currentScene is BattleWorld world && world.LocalInput != null && GodotObject.IsInstanceValid(world.LocalInput))
            return world.LocalInput;

        return currentScene != null ? FindFirstNode<LocalPlayerInput>(currentScene) : null;
    }

    private static T? FindFirstNode<T>(Node root) where T : Node
    {
        if (root is T match)
            return match;

        var count = root.GetChildCount();
        for (var i = 0; i < count; i++)
        {
            var found = FindFirstNode<T>(root.GetChild(i));
            if (found != null)
                return found;
        }

        return null;
    }

    private static UiStateDto CollectUiState(Node? root)
    {
        var buttons = new List<UiButtonDto>();
        var inputs = new List<UiInputDto>();
        var labels = new List<UiLabelDto>();

        if (root != null)
            TraverseVisibleUi(root, buttons, inputs, labels);

        return new UiStateDto(buttons, inputs, labels);
    }

    private static void TraverseVisibleUi(
        Node node,
        List<UiButtonDto> buttons,
        List<UiInputDto> inputs,
        List<UiLabelDto> labels)
    {
        if (!IsNodeVisibleBranch(node))
            return;

        if (node is BaseButton btn && buttons.Count < MaxUiItemsPerCategory)
        {
            buttons.Add(new UiButtonDto(
                btn.Name.ToString(),
                GetButtonText(btn),
                btn.GetPath().ToString(),
                btn.Disabled));
        }
        else if (node is LineEdit lineEdit && inputs.Count < MaxUiItemsPerCategory)
        {
            inputs.Add(new UiInputDto(
                lineEdit.Name.ToString(),
                lineEdit.PlaceholderText,
                lineEdit.Text,
                lineEdit.GetPath().ToString()));
        }
        else if (node is TextEdit textEdit && inputs.Count < MaxUiItemsPerCategory)
        {
            inputs.Add(new UiInputDto(
                textEdit.Name.ToString(),
                textEdit.PlaceholderText,
                textEdit.Text,
                textEdit.GetPath().ToString()));
        }
        else if (node is Label label && labels.Count < MaxUiItemsPerCategory)
        {
            labels.Add(new UiLabelDto(
                label.Name.ToString(),
                label.Text));
        }

        var count = node.GetChildCount();
        for (var i = 0; i < count; i++)
            TraverseVisibleUi(node.GetChild(i), buttons, inputs, labels);
    }

    private static void CollectVisibleNodes<T>(Node? node, List<T> results, Func<T, bool> predicate)
        where T : Node
    {
        if (node == null || !IsNodeVisibleBranch(node))
            return;

        if (node is T typed && predicate(typed))
            results.Add(typed);

        var count = node.GetChildCount();
        for (var i = 0; i < count; i++)
            CollectVisibleNodes(node.GetChild(i), results, predicate);
    }

    private static bool IsNodeVisibleBranch(Node node)
    {
        if (node is CanvasItem canvasItem && !canvasItem.Visible)
            return false;
        if (node is CanvasLayer canvasLayer && !canvasLayer.Visible)
            return false;
        if (node is Window window && !window.Visible)
            return false;
        return true;
    }

    private static string GetButtonText(BaseButton button)
        => button is Button b ? b.Text ?? "" : "";

    private static bool MatchesButtonText(BaseButton button, string target, bool exactOnly)
    {
        var text = GetButtonText(button);
        if (string.IsNullOrEmpty(text))
            return false;

        return exactOnly
            ? string.Equals(text, target, StringComparison.Ordinal)
            : text.Contains(target, StringComparison.OrdinalIgnoreCase);
    }

    private static bool MatchesPlaceholder(Control control, string target, bool exactOnly)
    {
        var placeholder = control switch
        {
            LineEdit le => le.PlaceholderText ?? "",
            TextEdit te => te.PlaceholderText ?? "",
            _ => "",
        };

        if (string.IsNullOrEmpty(placeholder))
            return false;

        return exactOnly
            ? string.Equals(placeholder, target, StringComparison.Ordinal)
            : placeholder.Contains(target, StringComparison.OrdinalIgnoreCase);
    }

    // ---------------------------------------------------------------- HTTP I/O Helpers

    private static async Task<string> ReadBodyAsync(HttpListenerRequest request)
    {
        if (!request.HasEntityBody)
            return "";

        using var reader = new StreamReader(request.InputStream, request.ContentEncoding ?? Encoding.UTF8);
        return await reader.ReadToEndAsync().ConfigureAwait(false);
    }

    private static async Task WriteJsonAsync(HttpListenerResponse response, int statusCode, object payload)
    {
        var bytes = JsonSerializer.SerializeToUtf8Bytes(payload, JsonOptions);
        response.StatusCode = statusCode;
        response.ContentType = "application/json; charset=utf-8";
        response.ContentLength64 = bytes.Length;
        await response.OutputStream.WriteAsync(bytes).ConfigureAwait(false);
        response.OutputStream.Close();
    }

    private static async Task TryWriteErrorAsync(HttpListenerResponse response, int statusCode, string message)
    {
        try
        {
            await WriteJsonAsync(response, statusCode, new ErrorResponse(false, message)).ConfigureAwait(false);
        }
        catch
        {
            // Client already disconnected or response already closed.
        }
    }

    // ---------------------------------------------------------------- DTOs

    private sealed record ErrorResponse(
        [property: JsonPropertyName("ok")] bool Ok,
        [property: JsonPropertyName("error")] string Error);

    private sealed record HealthResponse(
        [property: JsonPropertyName("ok")] bool Ok,
        [property: JsonPropertyName("instance_id")] string InstanceId,
        [property: JsonPropertyName("pid")] int Pid);

    private sealed record NetworkStateDto(
        [property: JsonPropertyName("state")] string State,
        [property: JsonPropertyName("uid")] ulong Uid,
        [property: JsonPropertyName("name")] string Name);

    private sealed record RoomMemberDto(
        [property: JsonPropertyName("uid")] ulong Uid,
        [property: JsonPropertyName("name")] string Name,
        [property: JsonPropertyName("ready")] bool Ready,
        [property: JsonPropertyName("character_id")] uint CharacterId,
        [property: JsonPropertyName("weapon_id")] uint WeaponId,
        [property: JsonPropertyName("character_level")] uint CharacterLevel);

    private sealed record RoomChatMessageDto(
        [property: JsonPropertyName("sender_uid")] ulong SenderUid,
        [property: JsonPropertyName("sender_name")] string SenderName,
        [property: JsonPropertyName("content")] string Content,
        [property: JsonPropertyName("timestamp_ms")] long TimestampMs);

    private sealed record RoomStateDto(
        [property: JsonPropertyName("room_id")] uint RoomId,
        [property: JsonPropertyName("state")] string State,
        [property: JsonPropertyName("owner_uid")] ulong OwnerUid,
        [property: JsonPropertyName("local_character_id")] uint LocalCharacterId,
        [property: JsonPropertyName("local_weapon_id")] uint LocalWeaponId,
        [property: JsonPropertyName("chat_count")] int ChatCount,
        [property: JsonPropertyName("latest_chat")] RoomChatMessageDto? LatestChat,
        [property: JsonPropertyName("members")] List<RoomMemberDto> Members);

    private sealed record OwnedCharacterDto(
        [property: JsonPropertyName("character_id")] uint CharacterId,
        [property: JsonPropertyName("level")] int Level);

    private sealed record ProfileStateDto(
        [property: JsonPropertyName("coins")] int Coins,
        [property: JsonPropertyName("owned_characters")] List<OwnedCharacterDto> OwnedCharacters);

    private sealed record ShopStateDto(
        [property: JsonPropertyName("open")] bool Open,
        [property: JsonPropertyName("loading")] bool Loading,
        [property: JsonPropertyName("message")] string Message);

    private sealed record LeaderboardEntryDto(
        [property: JsonPropertyName("rank")] int Rank,
        [property: JsonPropertyName("match_id")] string MatchId,
        [property: JsonPropertyName("duration_sec")] int DurationSec,
        [property: JsonPropertyName("players")] List<string> Players,
        [property: JsonPropertyName("uid")] ulong Uid,
        [property: JsonPropertyName("name")] string Name,
        [property: JsonPropertyName("total_kills")] int TotalKills,
        [property: JsonPropertyName("matches")] int Matches);

    private sealed record LeaderboardStateDto(
        [property: JsonPropertyName("open")] bool Open,
        [property: JsonPropertyName("type")] string Type,
        [property: JsonPropertyName("loading")] bool Loading,
        [property: JsonPropertyName("message")] string Message,
        [property: JsonPropertyName("count")] int Count,
        [property: JsonPropertyName("entries")] List<LeaderboardEntryDto> Entries);

    private sealed record BattleEntityDto(
        [property: JsonPropertyName("entity_id")] uint EntityId,
        [property: JsonPropertyName("player_uid")] ulong PlayerUid,
        [property: JsonPropertyName("type")] string Type,
        [property: JsonPropertyName("config_id")] uint ConfigId,
        [property: JsonPropertyName("weapon_id")] uint WeaponId,
        [property: JsonPropertyName("world_x")] float WorldX,
        [property: JsonPropertyName("world_y")] float WorldY,
        [property: JsonPropertyName("godot_x")] float GodotX,
        [property: JsonPropertyName("godot_y")] float GodotY,
        [property: JsonPropertyName("facing")] float Facing,
        [property: JsonPropertyName("state")] string State,
        [property: JsonPropertyName("hp")] int Hp,
        [property: JsonPropertyName("max_hp")] int MaxHp,
        [property: JsonPropertyName("skill_cd_remaining")] float SkillCdRemaining,
        [property: JsonPropertyName("status_flags")] uint StatusFlags,
        [property: JsonPropertyName("gold")] uint Gold = 0,
        [property: JsonPropertyName("secondary_weapon_id")] uint SecondaryWeaponId = 0,
        [property: JsonPropertyName("shop_price")] uint ShopPrice = 0,
        [property: JsonPropertyName("shop_item_config_id")] uint ShopItemConfigId = 0,
        [property: JsonPropertyName("enhance_flags")] uint EnhanceFlags = 0,
        [property: JsonPropertyName("downed")] bool Downed = false,
        [property: JsonPropertyName("downed_ratio")] float DownedRatio = 0f,
        [property: JsonPropertyName("revive_ratio")] float ReviveRatio = 0f,
        [property: JsonPropertyName("field_kind")] string FieldKind = "",
        [property: JsonPropertyName("field_tier")] uint FieldTier = 0,
        [property: JsonPropertyName("element_status_mask")] uint ElementStatusMask = 0,
        [property: JsonPropertyName("mark_mask")] uint MarkMask = 0,
        [property: JsonPropertyName("charge_ratio")] float ChargeRatio = 0f,
        [property: JsonPropertyName("linked_target_id")] uint LinkedTargetId = 0,
        [property: JsonPropertyName("boss_mech_flags")] uint BossMechFlags = 0);

    private sealed record ComboEventDto(
        [property: JsonPropertyName("kind")] string Kind,
        [property: JsonPropertyName("pos_x")] float PosX,
        [property: JsonPropertyName("pos_y")] float PosY,
        [property: JsonPropertyName("radius")] float Radius,
        [property: JsonPropertyName("actor_id")] uint ActorId,
        [property: JsonPropertyName("target_id")] uint TargetId);

    private sealed record NetSyncStateDto(
        [property: JsonPropertyName("prediction_enabled")] bool PredictionEnabled,
        [property: JsonPropertyName("interpolation_enabled")] bool InterpolationEnabled,
        [property: JsonPropertyName("hud_debug_expanded")] bool HudDebugExpanded,
        [property: JsonPropertyName("fps")] float Fps,
        [property: JsonPropertyName("rtt_ms")] float RttMs,
        [property: JsonPropertyName("loss_rate")] float LossRate,
        [property: JsonPropertyName("reconciliations_per_sec")] float ReconciliationsPerSec,
        [property: JsonPropertyName("avg_pos_error")] float AvgPosError);

    private sealed record MatchPlayerResultDto(
        [property: JsonPropertyName("uid")] ulong Uid,
        [property: JsonPropertyName("kills")] uint Kills,
        [property: JsonPropertyName("damage_dealt")] int DamageDealt,
        [property: JsonPropertyName("damage_taken")] int DamageTaken,
        [property: JsonPropertyName("alive")] bool Alive,
        [property: JsonPropertyName("coins_earned")] uint CoinsEarned,
        [property: JsonPropertyName("coins_progress")] uint CoinsProgress = 0,
        [property: JsonPropertyName("coins_kills")] uint CoinsKills = 0,
        [property: JsonPropertyName("coins_gold_convert")] uint CoinsGoldConvert = 0,
        [property: JsonPropertyName("coins_bonus")] uint CoinsBonus = 0,
        [property: JsonPropertyName("gold_remaining")] uint GoldRemaining = 0);

    private sealed record MatchResultDto(
        [property: JsonPropertyName("match_id")] ulong MatchId,
        [property: JsonPropertyName("outcome")] string Outcome,
        [property: JsonPropertyName("duration_sec")] uint DurationSec,
        [property: JsonPropertyName("results")] List<MatchPlayerResultDto> Results);

    private sealed record FloorNodeDto(
        [property: JsonPropertyName("node_id")] uint NodeId,
        [property: JsonPropertyName("grid_x")] int GridX,
        [property: JsonPropertyName("grid_y")] int GridY,
        [property: JsonPropertyName("map_id")] uint MapId,
        [property: JsonPropertyName("role")] uint Role,
        [property: JsonPropertyName("doors_mask")] uint DoorsMask,
        [property: JsonPropertyName("visited")] bool Visited,
        [property: JsonPropertyName("cleared")] bool Cleared);

    private sealed record BattlePickupDto(
        [property: JsonPropertyName("entity_id")] uint EntityId,
        [property: JsonPropertyName("config_id")] uint ConfigId,
        [property: JsonPropertyName("pos_x")] float PosX,
        [property: JsonPropertyName("pos_y")] float PosY,
        [property: JsonPropertyName("state")] string State,
        [property: JsonPropertyName("auto_magnet")] bool AutoMagnet);

    private sealed record PickupRejectStateDto(
        [property: JsonPropertyName("seq")] uint Seq,
        [property: JsonPropertyName("reason")] string Reason,
        [property: JsonPropertyName("message")] string Message,
        [property: JsonPropertyName("item_config_id")] uint ItemConfigId,
        [property: JsonPropertyName("target_entity_id")] uint TargetEntityId);

    private sealed record BattleShopStandDto(
        [property: JsonPropertyName("entity_id")] uint EntityId,
        [property: JsonPropertyName("world_x")] float WorldX,
        [property: JsonPropertyName("world_y")] float WorldY,
        [property: JsonPropertyName("config_id")] uint ConfigId,
        [property: JsonPropertyName("price")] uint Price);

    private sealed record BattleDestructibleDto(
        [property: JsonPropertyName("entity_id")] uint EntityId,
        [property: JsonPropertyName("world_x")] float WorldX,
        [property: JsonPropertyName("world_y")] float WorldY,
        [property: JsonPropertyName("config_id")] uint ConfigId,
        [property: JsonPropertyName("hp")] int Hp,
        [property: JsonPropertyName("max_hp")] int MaxHp);

    private sealed record BattleStateDto(
        [property: JsonPropertyName("map_id")] uint MapId,
        [property: JsonPropertyName("room_index")] uint RoomIndex,
        [property: JsonPropertyName("total_rooms")] uint TotalRooms,
        [property: JsonPropertyName("major_stage")] uint MajorStage,
        [property: JsonPropertyName("minor_stage")] uint MinorStage,
        [property: JsonPropertyName("total_minor_stages")] uint TotalMinorStages,
        [property: JsonPropertyName("current_node_id")] uint CurrentNodeId,
        [property: JsonPropertyName("doors_mask")] uint DoorsMask,
        [property: JsonPropertyName("room_role")] uint RoomRole,
        [property: JsonPropertyName("transition_seq")] uint TransitionSeq,
        [property: JsonPropertyName("dungeon_seed")] ulong DungeonSeed,
        [property: JsonPropertyName("map_sequence")] List<uint> MapSequence,
        [property: JsonPropertyName("door_open")] bool DoorOpen,
        [property: JsonPropertyName("enemy_count")] int EnemyCount,
        [property: JsonPropertyName("boss_count")] int BossCount,
        [property: JsonPropertyName("pickup_count")] int PickupCount,
        [property: JsonPropertyName("local_hp")] int LocalHp,
        [property: JsonPropertyName("local_max_hp")] int LocalMaxHp,
        [property: JsonPropertyName("local_skill_cd_remaining")] float LocalSkillCdRemaining,
        [property: JsonPropertyName("local_skill_cd_total")] float LocalSkillCdTotal,
        [property: JsonPropertyName("local_status_flags")] uint LocalStatusFlags,
        [property: JsonPropertyName("local_character_id")] uint LocalCharacterId,
        [property: JsonPropertyName("local_weapon_id")] uint LocalWeaponId,
        [property: JsonPropertyName("secondary_weapon_id")] uint SecondaryWeaponId,
        [property: JsonPropertyName("gold")] uint Gold,
        [property: JsonPropertyName("touch_ui_visible")] bool TouchUiVisible,
        [property: JsonPropertyName("primary_button_mode")] string PrimaryButtonMode,
        [property: JsonPropertyName("ground_bubble_visible")] bool GroundBubbleVisible,
        [property: JsonPropertyName("ground_bubble_text")] string GroundBubbleText,
        [property: JsonPropertyName("auto_aim_target_id")] uint AutoAimTargetId,
        [property: JsonPropertyName("auto_aim_target_kind")] string AutoAimTargetKind,
        [property: JsonPropertyName("result_shown")] bool ResultShown,
        [property: JsonPropertyName("match_result")] MatchResultDto? MatchResult,
        [property: JsonPropertyName("last_tick")] uint LastTick,
        [property: JsonPropertyName("last_input_seq")] uint LastInputSeq,
        [property: JsonPropertyName("local_entity_id")] uint LocalEntityId,
        [property: JsonPropertyName("floor_nodes")] List<FloorNodeDto> FloorNodes,
        [property: JsonPropertyName("pickups")] List<BattlePickupDto> Pickups,
        [property: JsonPropertyName("shop_stands")] List<BattleShopStandDto> ShopStands,
        [property: JsonPropertyName("destructibles")] List<BattleDestructibleDto> Destructibles,
        [property: JsonPropertyName("last_pickup_reject")] PickupRejectStateDto? LastPickupReject,
        [property: JsonPropertyName("entities")] List<BattleEntityDto> Entities,
        [property: JsonPropertyName("net_sync")] NetSyncStateDto NetSync,
        [property: JsonPropertyName("downed")] bool Downed = false,
        [property: JsonPropertyName("downed_ratio")] float DownedRatio = 0f,
        [property: JsonPropertyName("revive_ratio")] float ReviveRatio = 0f,
        [property: JsonPropertyName("wave_warning_count")] int WaveWarningCount = 0,
        [property: JsonPropertyName("last_wave_index")] uint LastWaveIndex = 0,
        [property: JsonPropertyName("last_wave_total_waves")] uint LastWaveTotalWaves = 0,
        [property: JsonPropertyName("combo_event_counts")] Dictionary<string, int>? ComboEventCounts = null,
        [property: JsonPropertyName("recent_combo_events")] List<ComboEventDto>? RecentComboEvents = null,
        [property: JsonPropertyName("charge_ratio")] float ChargeRatio = 0f,
        [property: JsonPropertyName("beam_event_count")] int BeamEventCount = 0,
        [property: JsonPropertyName("last_beam_hit_count")] uint LastBeamHitCount = 0,
        [property: JsonPropertyName("telegraph_event_count")] int TelegraphEventCount = 0,
        [property: JsonPropertyName("last_telegraph_kind")] string LastTelegraphKind = "",
        [property: JsonPropertyName("stage_major")] uint StageMajor = 1,
        [property: JsonPropertyName("stage_minor")] uint StageMinor = 1,
        [property: JsonPropertyName("talent_select_active")] bool TalentSelectActive = false,
        [property: JsonPropertyName("talent_offer_seq")] uint TalentOfferSeq = 0,
        [property: JsonPropertyName("talent_options")] List<uint>? TalentOptions = null,
        [property: JsonPropertyName("talent_selected_count")] uint TalentSelectedCount = 0,
        [property: JsonPropertyName("talent_total_voters")] uint TalentTotalVoters = 0,
        [property: JsonPropertyName("talent_remaining_sec")] float TalentRemainingSec = 0f,
        [property: JsonPropertyName("owned_talents")] List<uint>? OwnedTalents = null);

    private sealed record MatchHistoryEntryDto(
        [property: JsonPropertyName("match_id")] string MatchId,
        [property: JsonPropertyName("outcome")] int Outcome,
        [property: JsonPropertyName("duration_sec")] int DurationSec,
        [property: JsonPropertyName("seed")] string Seed,
        [property: JsonPropertyName("kills")] int Kills,
        [property: JsonPropertyName("damage_dealt")] int DamageDealt,
        [property: JsonPropertyName("damage_taken")] int DamageTaken,
        [property: JsonPropertyName("alive")] bool Alive,
        [property: JsonPropertyName("finished_at")] string FinishedAt);

    private sealed record MatchHistoryStateDto(
        [property: JsonPropertyName("open")] bool Open,
        [property: JsonPropertyName("loading")] bool Loading,
        [property: JsonPropertyName("message")] string Message,
        [property: JsonPropertyName("entries")] List<MatchHistoryEntryDto> Entries);

    private sealed record UiButtonDto(
        [property: JsonPropertyName("name")] string Name,
        [property: JsonPropertyName("text")] string Text,
        [property: JsonPropertyName("path")] string Path,
        [property: JsonPropertyName("disabled")] bool Disabled);

    private sealed record UiInputDto(
        [property: JsonPropertyName("name")] string Name,
        [property: JsonPropertyName("placeholder")] string Placeholder,
        [property: JsonPropertyName("text")] string Text,
        [property: JsonPropertyName("path")] string Path);

    private sealed record UiLabelDto(
        [property: JsonPropertyName("name")] string Name,
        [property: JsonPropertyName("text")] string Text);

    private sealed record UiStateDto(
        [property: JsonPropertyName("visible_buttons")] List<UiButtonDto> VisibleButtons,
        [property: JsonPropertyName("visible_inputs")] List<UiInputDto> VisibleInputs,
        [property: JsonPropertyName("visible_labels")] List<UiLabelDto> VisibleLabels);

    private sealed record StateResponse(
        [property: JsonPropertyName("ok")] bool Ok,
        [property: JsonPropertyName("instance_id")] string InstanceId,
        [property: JsonPropertyName("scene")] string Scene,
        [property: JsonPropertyName("procedure")] string Procedure,
        [property: JsonPropertyName("active_modal")] string ActiveModal,
        [property: JsonPropertyName("network")] NetworkStateDto Network,
        [property: JsonPropertyName("profile")] ProfileStateDto? Profile,
        [property: JsonPropertyName("shop")] ShopStateDto? Shop,
        [property: JsonPropertyName("leaderboard")] LeaderboardStateDto? Leaderboard,
        [property: JsonPropertyName("room")] RoomStateDto? Room,
        [property: JsonPropertyName("battle")] BattleStateDto? Battle,
        [property: JsonPropertyName("match_history")] MatchHistoryStateDto? MatchHistory,
        [property: JsonPropertyName("ui")] UiStateDto Ui);

    private sealed class ActionRequest
    {
        [JsonPropertyName("type")] public string? Type { get; set; }
        [JsonPropertyName("name")] public string? Name { get; set; }
        [JsonPropertyName("text")] public string? Text { get; set; }
        [JsonPropertyName("content")] public string? Content { get; set; }
        [JsonPropertyName("placeholder")] public string? Placeholder { get; set; }
        [JsonPropertyName("board_type")] public string? BoardType { get; set; }
        [JsonPropertyName("character_id")] public uint? CharacterId { get; set; }
        [JsonPropertyName("weapon_id")] public uint? WeaponId { get; set; }
        [JsonPropertyName("move_x")] public float? MoveX { get; set; }
        [JsonPropertyName("move_y")] public float? MoveY { get; set; }
        [JsonPropertyName("aim_deg")] public float? AimDeg { get; set; }
        [JsonPropertyName("attack")] public bool? Attack { get; set; }
        [JsonPropertyName("interact")] public bool? Interact { get; set; }
        [JsonPropertyName("skill")] public bool? Skill { get; set; }
        [JsonPropertyName("swap_weapon")] public bool? SwapWeapon { get; set; }
        [JsonPropertyName("duration_ms")] public int? DurationMs { get; set; }
        [JsonPropertyName("enabled")] public bool? Enabled { get; set; }
        [JsonPropertyName("expanded")] public bool? Expanded { get; set; }
        [JsonPropertyName("dx")] public float? Dx { get; set; }
        [JsonPropertyName("dy")] public float? Dy { get; set; }
        [JsonPropertyName("talent_id")] public uint? TalentId { get; set; }
        [JsonPropertyName("index")] public int? Index { get; set; }
    }

    private sealed record ActionResult(
        [property: JsonPropertyName("ok")] bool Ok,
        [property: JsonPropertyName("action")] string Action,
        [property: JsonPropertyName("name"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] string? Name,
        [property: JsonPropertyName("text"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] string? Text,
        [property: JsonPropertyName("path"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] string? Path,
        [property: JsonPropertyName("cleared"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] bool? Cleared,
        [property: JsonPropertyName("error"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] string? Error,
        [property: JsonPropertyName("enabled"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] bool? Enabled = null,
        [property: JsonPropertyName("expanded"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] bool? Expanded = null,
        [property: JsonPropertyName("talent_id"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] uint? TalentId = null,
        [property: JsonPropertyName("offer_seq"), JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingNull)] uint? OfferSeq = null);

    private sealed class ScreenshotRequest
    {
        [JsonPropertyName("path")] public string? Path { get; set; }
    }

    private sealed record ScreenshotResponse(
        [property: JsonPropertyName("ok")] bool Ok,
        [property: JsonPropertyName("path")] string Path,
        [property: JsonPropertyName("width")] int Width,
        [property: JsonPropertyName("height")] int Height);
}
