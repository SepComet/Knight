#nullable enable
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using HttpClient = System.Net.Http.HttpClient;
using Godot;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Runtime.UI;
using SepCore.Runtime.Network;
using SepCore.UI.Auth;
using SepCore.UI.Auth.Services;
using SepCore.UI.Battle;
using SepCore.UI.Common;
using SepCore.UI.Rooms;
using SepCore.UI.Results;

namespace SepCore.UI;

/// <summary>Composition root for UI controllers, navigation, and account/room/progression services.</summary>
public partial class UiApplication : Node
{
    public UiApplication() { }
    public UiApplication(AccountSessionManager accounts) => Accounts = accounts;

    /// <summary>Controllers are registered once and persist across procedure re-entry.</summary>
    public static UiApplication Ensure(UIComponent ui)
    {
        var app = ui.GetNodeOrNull<UiApplication>("UiApplication");
        if (app != null) return app;
        app = new UiApplication { Name = "UiApplication" };
        ui.AddChild(app);
        return app;
    }

    public MainMenuController MainMenu { get; } = new();
    public LoginController Login { get; } = new();
    public RoomSelectionController Rooms { get; } = new();
    public WaitingRoomController Waiting { get; } = new();
    public GameHudController Hud { get; } = new();
    public TouchControlsController Controls { get; } = new();
    public GameResultController Results { get; } = new();
    public AccountSessionManager Accounts { get; private set; } = null!;
    public RoomStatePush? CurrentRoom => _roomSession?.Room;

    public event Action? SettingsRequested, QuitRequested;
    public event Action<GameStart>? GameStarted;
    private UIComponent _ui = null!;
    private RoomSessionClient _roomSession = null!;
    private bool _lobbyActive;
    private HttpClient? _authHttp;
    private MatchHistoryApi? _matchHistoryApi;
    private AccountHttpClient? _accountHttp;
    private CancellationTokenSource? _historyCts;
    private CancellationTokenSource? _profileCts;
    private CancellationTokenSource? _shopMutationCts;
    private CancellationTokenSource? _leaderboardCts;
    private bool _shopMutationInFlight;
    private bool _registeredDuringAttempt;

    public override void _Ready()
    {
        _ui = GetParent<UIComponent>();
        _ui.Register(UIFormType.LobbyForm, MainMenu);
        _ui.Register(UIFormType.LoginForm, Login);
        _ui.Register(UIFormType.RoomSelection, Rooms);
        _ui.Register(UIFormType.WaitingRoom, Waiting);
        _ui.Register(UIFormType.RoundHUDForm, Hud);
        _ui.Register(UIFormType.JoystickForm, Controls);
        _ui.Register(UIFormType.RoundSettlementForm, Results);
        if (Accounts == null) CreateAccountManager();
        Accounts!.Changed += OnAccountChanged;
        Accounts.LoginRequired += OnLoginRequired;
        Accounts.RegistrationCompleted += OnRegistered;
        Accounts.PersistenceWarning += OnPersistenceWarning;

        MainMenu.AccountRequested += OnAccountRequested;
        MainMenu.HistoryRequested += OpenMatchHistory;
        MainMenu.HistoryRefreshRequested += RefreshMatchHistory;
        MainMenu.HistoryCloseRequested += CloseMatchHistory;
        MainMenu.ShopRequested += OpenShop;
        MainMenu.ShopRefreshRequested += RefreshProfile;
        MainMenu.ShopCloseRequested += CloseShop;
        MainMenu.UnlockCharacterRequested += UnlockCharacter;
        MainMenu.UpgradeCharacterRequested += UpgradeCharacter;
        MainMenu.LeaderboardRequested += () => OpenLeaderboard(MainMenu.LeaderboardType);
        MainMenu.LeaderboardTypeChanged += OpenLeaderboard;
        MainMenu.LeaderboardRefreshRequested += RefreshLeaderboard;
        MainMenu.LeaderboardCloseRequested += CloseLeaderboard;

        Login.SubmissionRequested += OnLoginSubmitted;
        Login.Closed += Accounts.Cancel;
        OnAccountChanged();
        MainMenu.StartRequested += ShowRooms;
        MainMenu.SettingsRequested += () => SettingsRequested?.Invoke();
        MainMenu.QuitRequested += () => QuitRequested?.Invoke();
        Rooms.BackRequested += ShowMainMenu;

        _roomSession = new RoomSessionClient(NetworkComponent.Instance!.Client);
        Rooms.RoomActionRequested += OnRoomRequest;
        _roomSession.StateChanged += () =>
        {
            Rooms.SetBusy(_roomSession.IsBusy || _roomSession.IsListing);
            if (_roomSession.IsListing) Rooms.ShowMessage("正在获取房间列表…");
        };
        _roomSession.RoomsListed += rooms => Rooms.SetRooms(rooms);
        Rooms.RefreshRequested += _roomSession.RequestList;
        NetworkComponent.Instance.Client.Connected += OnConnected;
        _roomSession.Failed += message => { if (_lobbyActive) Rooms.ShowMessage(message); };
        _roomSession.RoomChanged += OnRoomChanged;
        _roomSession.RoomLeft += OnRoomLeft;
        _roomSession.GameStarted += OnGameStarted;
        _roomSession.RoomChatReceived += OnRoomChatReceived;

        Waiting.LeaveRequested += _roomSession.Leave;
        Waiting.ReadyChanged += _roomSession.SetReady;
        Waiting.StartRequested += _roomSession.StartGame;
        Waiting.LoadoutChanged += _roomSession.SetLoadout;
        Waiting.ChatSubmitted += _roomSession.SendRoomChat;

        Results.ReturnRoomRequested += () => { if (_lobbyActive) ShowWaitingRoom(); };
        Results.ReturnMenuRequested += () => { if (_lobbyActive) ShowMainMenu(); };
        _ui.FormOpened += OnFormOpened;
    }

    public async void EnterLobby()
    {
        try
        {
            _lobbyActive = true;
            if (_roomSession.Room is { } room && room.State == RoomSessionState.RoomWaiting)
                OnRoomChanged(room);
            else
                ShowMainMenu();
            await Accounts.InitializeAsync();
            if (!GodotObject.IsInstanceValid(this))
                return;
            if (_lobbyActive && Accounts.IsAuthenticated)
                RefreshProfile();
        }
        catch (Exception ex)
        {
            GD.PushWarning($"[UiApplication] EnterLobby 异常：{ex.Message}");
        }
    }

    public void LeaveLobby()
    {
        _lobbyActive = false;
        CancelHistoryRequest();
        CancelProfileRequest();
        CancelShopMutationRequest();
        CancelLeaderboardRequest();
        _shopMutationInFlight = false;
        Accounts.Cancel();
        if (_roomSession.IsBusy || _roomSession.IsListing)
            NetworkComponent.Instance!.Client.Disconnect("退出大厅，取消房间请求");
    }

    /// <summary>主动清理本地房间缓存并通知服务端离房（用于结算页返回大厅/房间时避免旧 RoomRunning 残留）。</summary>
    public void LeaveRoomSession()
    {
        _roomSession.Leave();
    }

    public void SetLoadout(uint characterId, uint weaponId)
    {
        _roomSession.SetLoadout(characterId, weaponId);
    }

    public void SendRoomChat(string content)
    {
        _roomSession.SendRoomChat(content);
    }

    // ---------------------------------------------------------------- Modals: Match History

    public void OpenMatchHistory()
    {
        if (!_lobbyActive)
            return;
        if (!Accounts.IsAuthenticated || Accounts.Session == null)
        {
            OpenLoginDialog();
            return;
        }
        CloseShop();
        CloseLeaderboard();
        if (_ui.FindView(UIFormType.LobbyForm) == null)
            ShowMainMenu();
        MainMenu.SetMatchHistory(true, true, "", MainMenu.MatchHistory);
        _ = FetchMatchHistoryAsync();
    }

    public void RefreshMatchHistory()
    {
        if (!_lobbyActive || !Accounts.IsAuthenticated || Accounts.Session == null)
            return;
        MainMenu.SetMatchHistory(true, true, "", MainMenu.MatchHistory);
        _ = FetchMatchHistoryAsync();
    }

    public void CloseMatchHistory()
    {
        CancelHistoryRequest();
        MainMenu.SetMatchHistory(false, false, "", MainMenu.MatchHistory);
    }

    // ---------------------------------------------------------------- Modals: Character Shop & Profile

    public void OpenShop()
    {
        if (!_lobbyActive)
            return;
        if (!Accounts.IsAuthenticated || Accounts.Session == null)
        {
            OpenLoginDialog();
            return;
        }
        CloseMatchHistory();
        CloseLeaderboard();
        if (_ui.FindView(UIFormType.LobbyForm) == null)
            ShowMainMenu();
        MainMenu.SetShop(true, true, "");
        _ = FetchProfileAsync(updateShopState: true);
    }

    public void RefreshProfile()
    {
        if (!Accounts.IsAuthenticated || Accounts.Session == null)
            return;
        if (MainMenu.ShopVisible)
            MainMenu.SetShop(true, true, "");
        _ = FetchProfileAsync(updateShopState: MainMenu.ShopVisible);
    }

    public void CloseShop()
    {
        MainMenu.SetShop(false, false, "");
    }

    public void UnlockCharacter(uint characterId)
    {
        if (!Accounts.IsAuthenticated || Accounts.Session == null || _shopMutationInFlight)
            return;
        _shopMutationInFlight = true;
        MainMenu.SetShop(MainMenu.ShopVisible, true, "");
        _ = UnlockCharacterAsync(characterId);
    }

    public void UpgradeCharacter(uint characterId)
    {
        if (!Accounts.IsAuthenticated || Accounts.Session == null || _shopMutationInFlight)
            return;
        _shopMutationInFlight = true;
        MainMenu.SetShop(MainMenu.ShopVisible, true, "");
        _ = UpgradeCharacterAsync(characterId);
    }

    // ---------------------------------------------------------------- Modals: Leaderboard

    public void OpenLeaderboard(string boardType = "speedrun")
    {
        if (!_lobbyActive)
            return;
        var normalized = string.Equals(boardType, "kills", StringComparison.OrdinalIgnoreCase) ? "kills" : "speedrun";
        CloseMatchHistory();
        CloseShop();
        if (_ui.FindView(UIFormType.LobbyForm) == null)
            ShowMainMenu();
        MainMenu.SetLeaderboard(true, normalized, true, "", MainMenu.LeaderboardEntries);
        _ = FetchLeaderboardAsync(normalized);
    }

    public void RefreshLeaderboard()
    {
        if (!_lobbyActive)
            return;
        var boardType = MainMenu.LeaderboardType;
        MainMenu.SetLeaderboard(true, boardType, true, "", MainMenu.LeaderboardEntries);
        _ = FetchLeaderboardAsync(boardType);
    }

    public void CloseLeaderboard()
    {
        CancelLeaderboardRequest();
        MainMenu.SetLeaderboard(false, MainMenu.LeaderboardType, false, "", MainMenu.LeaderboardEntries);
    }

    public void CloseAllModals()
    {
        CloseMatchHistory();
        CloseShop();
        CloseLeaderboard();
    }

    private async Task FetchProfileAsync(bool updateShopState)
    {
        if (_accountHttp == null || Accounts.Session == null)
        {
            if (updateShopState && !_shopMutationInFlight)
                MainMenu.SetShop(MainMenu.ShopVisible, false, "角色档案服务未初始化");
            return;
        }

        CancelProfileRequest();
        var cts = new CancellationTokenSource();
        _profileCts = cts;
        var token = cts.Token;
        var session = Accounts.Session;

        try
        {
            var profile = await _accountHttp.GetProfileAsync(session.Uid, session.Token, token);
            if (!GodotObject.IsInstanceValid(this) || token.IsCancellationRequested)
                return;
            ApplyProfile(profile.Coins, profile.Characters);
            if (updateShopState && !_shopMutationInFlight)
                MainMenu.SetShop(MainMenu.ShopVisible, false, "");
        }
        catch (OperationCanceledException)
        {
        }
        catch (AccountHttpException ex)
        {
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && updateShopState && !_shopMutationInFlight)
                MainMenu.SetShop(MainMenu.ShopVisible, false, ex.Message);
        }
        catch (Exception ex)
        {
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && updateShopState && !_shopMutationInFlight)
                MainMenu.SetShop(MainMenu.ShopVisible, false, $"获取档案失败：{ex.Message}");
        }
    }

    private async Task UnlockCharacterAsync(uint characterId)
    {
        try
        {
            if (_accountHttp == null || Accounts.Session == null)
            {
                MainMenu.SetShop(MainMenu.ShopVisible, false, "角色商店服务未初始化");
                return;
            }

            CancelShopMutationRequest();
            var cts = new CancellationTokenSource();
            _shopMutationCts = cts;
            var token = cts.Token;
            var session = Accounts.Session;

            try
            {
                var result = await _accountHttp.UnlockCharacterAsync(session.Uid, session.Token, characterId, token);
                if (!GodotObject.IsInstanceValid(this) || token.IsCancellationRequested)
                    return;

                var updated = new List<OwnedCharacterData>(MainMenu.OwnedCharacters);
                updated.RemoveAll(c => c.CharacterId == result.Character.CharacterId);
                updated.Add(result.Character);
                ApplyProfile(result.Coins, updated);
                var charName = GameCatalog.GetCharacterName(result.Character.CharacterId);
                MainMenu.SetShop(MainMenu.ShopVisible, false, $"已解锁角色：{charName}");
            }
            catch (OperationCanceledException)
            {
            }
            catch (AccountHttpException ex)
            {
                if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested)
                    MainMenu.SetShop(MainMenu.ShopVisible, false, ex.Message);
            }
            catch (Exception ex)
            {
                if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested)
                    MainMenu.SetShop(MainMenu.ShopVisible, false, $"解锁失败：{ex.Message}");
            }
        }
        finally
        {
            if (GodotObject.IsInstanceValid(this))
                _shopMutationInFlight = false;
        }
    }

    private async Task UpgradeCharacterAsync(uint characterId)
    {
        try
        {
            if (_accountHttp == null || Accounts.Session == null)
            {
                MainMenu.SetShop(MainMenu.ShopVisible, false, "角色商店服务未初始化");
                return;
            }

            CancelShopMutationRequest();
            var cts = new CancellationTokenSource();
            _shopMutationCts = cts;
            var token = cts.Token;
            var session = Accounts.Session;

            try
            {
                var result = await _accountHttp.UpgradeCharacterAsync(session.Uid, session.Token, characterId, token);
                if (!GodotObject.IsInstanceValid(this) || token.IsCancellationRequested)
                    return;

                var updated = new List<OwnedCharacterData>(MainMenu.OwnedCharacters);
                var idx = updated.FindIndex(c => c.CharacterId == result.CharacterId);
                if (idx >= 0)
                    updated[idx] = updated[idx] with { Level = result.Level };
                else
                    updated.Add(new OwnedCharacterData(result.CharacterId, result.Level, 0, ""));

                ApplyProfile(result.Coins, updated);
                var charName = GameCatalog.GetCharacterName(result.CharacterId);
                MainMenu.SetShop(MainMenu.ShopVisible, false, $"{charName} 已升级至 Lv.{result.Level}");
            }
            catch (OperationCanceledException)
            {
            }
            catch (AccountHttpException ex)
            {
                if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested)
                    MainMenu.SetShop(MainMenu.ShopVisible, false, ex.Message);
            }
            catch (Exception ex)
            {
                if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested)
                    MainMenu.SetShop(MainMenu.ShopVisible, false, $"升级失败：{ex.Message}");
            }
        }
        finally
        {
            if (GodotObject.IsInstanceValid(this))
                _shopMutationInFlight = false;
        }
    }

    private async Task FetchLeaderboardAsync(string boardType)
    {
        if (_accountHttp == null)
        {
            MainMenu.SetLeaderboard(true, boardType, false, "排行榜服务未初始化", Array.Empty<LeaderboardEntryData>());
            return;
        }

        CancelLeaderboardRequest();
        var cts = new CancellationTokenSource();
        _leaderboardCts = cts;
        var token = cts.Token;

        try
        {
            var data = await _accountHttp.GetLeaderboardAsync(boardType, GameCatalog.Global.LeaderboardDefaultLimit, token);
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && _lobbyActive)
                MainMenu.SetLeaderboard(true, data.Type, false, "", data.Entries);
        }
        catch (OperationCanceledException)
        {
        }
        catch (AccountHttpException ex)
        {
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && _lobbyActive)
                MainMenu.SetLeaderboard(true, boardType, false, ex.Message, Array.Empty<LeaderboardEntryData>());
        }
        catch (Exception ex)
        {
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && _lobbyActive)
                MainMenu.SetLeaderboard(true, boardType, false, $"获取排行榜失败：{ex.Message}", Array.Empty<LeaderboardEntryData>());
        }
    }

    private void ApplyProfile(int coins, IReadOnlyList<OwnedCharacterData> ownedCharacters)
    {
        MainMenu.SetProfile(coins, ownedCharacters);
        Waiting.SetOwnedCharacters(ownedCharacters);
    }

    private async Task FetchMatchHistoryAsync()
    {
        if (_matchHistoryApi == null || Accounts.Session == null)
        {
            MainMenu.SetMatchHistory(true, false, "历史战绩服务未初始化", Array.Empty<MatchHistoryEntry>());
            return;
        }

        CancelHistoryRequest();
        var cts = new CancellationTokenSource();
        _historyCts = cts;
        var token = cts.Token;
        var session = Accounts.Session;

        try
        {
            var entries = await _matchHistoryApi.FetchAsync(session.Uid, session.Token, token);
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && _lobbyActive)
                MainMenu.SetMatchHistory(true, false, "", entries);
        }
        catch (OperationCanceledException)
        {
        }
        catch (MatchHistoryApiException ex)
        {
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && _lobbyActive)
                MainMenu.SetMatchHistory(true, false, ex.Message, Array.Empty<MatchHistoryEntry>());
        }
        catch (Exception ex)
        {
            if (GodotObject.IsInstanceValid(this) && !token.IsCancellationRequested && _lobbyActive)
                MainMenu.SetMatchHistory(true, false, $"获取历史战绩失败：{ex.Message}", Array.Empty<MatchHistoryEntry>());
        }
    }

    private void CancelHistoryRequest() => CancelCts(ref _historyCts);
    private void CancelProfileRequest() => CancelCts(ref _profileCts);
    private void CancelShopMutationRequest() => CancelCts(ref _shopMutationCts);
    private void CancelLeaderboardRequest() => CancelCts(ref _leaderboardCts);

    private static void CancelCts(ref CancellationTokenSource? field)
    {
        var cts = Interlocked.Exchange(ref field, null);
        if (cts != null)
        {
            try { cts.Cancel(); }
            catch (ObjectDisposedException) { }
            cts.Dispose();
        }
    }

    public override void _Process(double delta) => _roomSession.Update((float)delta);

    private void OnRoomRequest(RoomIntent intent)
    {
        if (_lobbyActive && Accounts.IsAuthenticated) _roomSession.Request(intent);
    }

    private void OnRoomChanged(RoomStatePush room)
    {
        var uid = NetworkComponent.Instance!.Client.Uid;
        Waiting.SetPlayers(room.RoomId.ToString(), uid.ToString(), room.OwnerUid == uid,
            room.Members.Select(member =>
            {
                var charId = member.CharacterId > 0 ? member.CharacterId : GameCatalog.DefaultCharacterId;
                var weaponId = member.WeaponId > 0 ? member.WeaponId : GameCatalog.DefaultWeaponId;
                var charLv = member.CharacterLevel > 0 ? (int)member.CharacterLevel : 1;
                return new WaitingPlayer(
                    Id: member.Uid.ToString(),
                    Name: member.Name,
                    Role: $"{GameCatalog.GetCharacterName(charId)} Lv.{charLv} · {GameCatalog.GetWeaponName(weaponId)}",
                    IsReady: member.Ready,
                    CharacterId: charId,
                    WeaponId: weaponId,
                    CharacterLevel: charLv);
            }));
        if (_lobbyActive && _ui.FindView(UIFormType.WaitingRoom) == null)
            ShowWaitingRoom();
    }

    private void OnRoomChatReceived(RoomChatPush push)
    {
        Waiting.AddChatMessage(new RoomChatMessage(
            push.SenderUid,
            push.SenderName,
            push.Content,
            push.TimestampMs));
    }

    private void OnRoomLeft()
    {
        Waiting.ClearChat();
        Waiting.SetPlayers("", "", false, Array.Empty<WaitingPlayer>());
        if (_lobbyActive && _ui.FindView(UIFormType.WaitingRoom) != null) ShowRooms();
    }

    private void OnGameStarted(GameStart gameStart)
    {
        if (!_lobbyActive) return;
        GameStarted?.Invoke(gameStart);
    }

    public IReadOnlyDictionary<ulong, string> GetRoomMemberNames()
    {
        var names = new Dictionary<ulong, string>();
        if (_roomSession.Room is { } room)
        {
            foreach (var member in room.Members)
                names[member.Uid] = member.Name;
        }
        return names;
    }

    public void ShowMainMenu() => Navigate(UIFormType.LobbyForm);
    public void ShowRooms()
    {
        if (!Accounts.IsAuthenticated) { OpenLoginDialog(); return; }
        Navigate(UIFormType.RoomSelection);
        _roomSession.RequestList();
    }

    private void OnConnected()
    {
        if (_lobbyActive && Accounts.IsAuthenticated && _ui.FindView(UIFormType.RoomSelection) != null)
            _roomSession.RequestList();
    }

    public void ShowWaitingRoom() => Navigate(UIFormType.WaitingRoom);

    private void CreateAccountManager()
    {
        var baseUri = new Uri(ProjectSettings.GetSetting("network/http_base_url", "http://127.0.0.1:37780/").AsString());
        var host = ProjectSettings.GetSetting("network/kcp_host", "127.0.0.1").AsString();
        var portNumber = ProjectSettings.GetSetting("network/kcp_port", 37777).AsInt32();
        if (portNumber is < 1 or > 65535) throw new InvalidOperationException("KCP 端口配置无效");
        var port = (ushort)portNumber;
        _authHttp = new HttpClient { Timeout = TimeSpan.FromSeconds(10) };
        _matchHistoryApi = new MatchHistoryApi(_authHttp, baseUri);
        _accountHttp = new AccountHttpClient(_authHttp, baseUri);
        Accounts = new AccountSessionManager(new AuthApi(_authHttp, baseUri),
            new JsonLoginStore(ProjectSettings.GlobalizePath(LoginCachePath.Resolve(OS.GetCmdlineUserArgs()))),
            NetworkComponent.Instance!.Client, host, port, $"{baseUri.AbsoluteUri}|{host}:{port}");
    }

    private void OnAccountChanged()
    {
        MainMenu.SetAccount(Accounts.IsAuthenticated, Accounts.Session?.Name ?? "", Accounts.IsBusy);
        Login.SetBusy(Accounts.IsBusy);
        if (Accounts.IsAuthenticated)
        {
            Login.SetRequired(false);
            Login.OnCloseRequest();
            RefreshProfile();
            if (_lobbyActive && _ui.FindView(UIFormType.RoomSelection) != null)
                _roomSession.RequestList();
        }
        else
        {
            ApplyProfile(0, Array.Empty<OwnedCharacterData>());
        }
    }

    private void OnLoginRequired()
    {
        if (!_lobbyActive) return;
        if (_ui.FindView(UIFormType.LobbyForm) == null) ShowMainMenu();
        OpenLoginDialog();
    }

    private void OpenLoginDialog()
    {
        if (!_lobbyActive) return;
        Login.SetRequired(false);
        _ui.Open(UIFormType.LoginForm, _registeredDuringAttempt ? AuthMode.Login : Login.Mode);
        Login.SetBusy(Accounts.IsBusy);
        Login.ShowMessage(Accounts.Message);
    }

    private async void OnLoginSubmitted(AuthSubmission submission)
    {
        try
        {
            _registeredDuringAttempt = false;
            await Accounts.SubmitAsync(submission);
        }
        catch (Exception ex)
        {
            GD.PushWarning($"[UiApplication] OnLoginSubmitted 异常：{ex.Message}");
        }
    }

    private void OnRegistered()
    {
        _registeredDuringAttempt = true;
        Login.ShowMessage("注册成功，正在登录…");
    }

    private void OnAccountRequested()
    {
        if (Accounts.IsAuthenticated)
        {
            if (!Accounts.Logout()) { OnPersistenceWarning(Accounts.Message); return; }
            _registeredDuringAttempt = false;
            CloseAllModals();
            ShowMainMenu();
        }
        OpenLoginDialog();
    }

    private static void OnPersistenceWarning(string message) => GD.PushWarning(message);

    private void Navigate(UIFormType id)
    {
        _ui.CloseAll();
        _ui.Open(id);
    }

    private void OnFormOpened(UIForm form)
    {
        // Result is in Overlay, so same-group pause policy cannot stop Input.
        if (form.Config.Id == UIFormType.RoundSettlementForm)
            _ui.CloseGroup("Input");
    }

    public override void _ExitTree()
    {
        CancelHistoryRequest();
        CancelProfileRequest();
        CancelShopMutationRequest();
        CancelLeaderboardRequest();
        _shopMutationInFlight = false;
        Accounts.Changed -= OnAccountChanged;
        Accounts.LoginRequired -= OnLoginRequired;
        Accounts.RegistrationCompleted -= OnRegistered;
        Accounts.PersistenceWarning -= OnPersistenceWarning;
        Accounts.Dispose();
        _authHttp?.Dispose();
        _ui.FormOpened -= OnFormOpened;
        _roomSession.Dispose();
        if (NetworkComponent.Instance != null)
            NetworkComponent.Instance.Client.Connected -= OnConnected;
    }
}
