#nullable enable
using System;
using System.Threading;
using HttpClient = System.Net.Http.HttpClient;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Runtime.Fsm;
using SepCore.Runtime.Sound;
using SepCore.Runtime.UI;
using SepCore.UI;
using SepCore.UI.Auth.Services;

namespace SepCore.Procedure;

/// <summary>
/// 大厅常驻流程:进入时装配控制器并打开主菜单，退出时清理界面。
/// 进入/返回大厅与登录成功时非阻塞同步服务端 <c>/api/v1/catalog</c> 热更配置（支持 ETag/304）。
/// 大厅内部的主菜单/房间选择/等待房间导航由 UiApplication 连接 MVC 控制器。
/// 业务切场景:写 Context.NextScene / NextProcedure → fsm.ChangeState&lt;ProcedureChangeScene&gt;。
/// </summary>
public sealed class ProcedureLobby : ProcedureBase
{
    private static readonly HttpClient SharedCatalogHttp = new() { Timeout = TimeSpan.FromSeconds(5) };

    private Fsm<ProcedureComponent>? _fsm;
    private AccountSessionManager? _accounts;
    private bool _wasAuthenticated;
    private CancellationTokenSource? _catalogSyncCts;

    public override void OnEnter(Fsm<ProcedureComponent> fsm)
    {
        _fsm = fsm;
        var ui = UIComponent.Instance
            ?? throw new InvalidOperationException("UIComponent 未就绪,无法进入大厅流程");
        var app = UiApplication.Ensure(ui);
        app.QuitRequested += OnQuitRequested;
        app.GameStarted += OnGameStarted;

        _accounts = app.Accounts;
        _wasAuthenticated = _accounts?.IsAuthenticated == true;
        if (_accounts != null)
            _accounts.Changed += OnAccountChanged;

        app.EnterLobby();
        SoundComponent.Instance?.PlayMusic(MusicId.Menu);
        TriggerCatalogSync("lobby_enter");
        Godot.GD.Print("[Procedure] 进入大厅流程");
    }

    public override void OnExit(Fsm<ProcedureComponent> fsm)
    {
        _fsm = null;
        CancelCatalogSync();
        if (_accounts != null)
        {
            _accounts.Changed -= OnAccountChanged;
            _accounts = null;
        }
        _wasAuthenticated = false;

        var ui = UIComponent.Instance;
        var app = ui?.GetNodeOrNull<UiApplication>("UiApplication");
        if (app != null)
        {
            app.QuitRequested -= OnQuitRequested;
            app.GameStarted -= OnGameStarted;
            app.LeaveLobby();
        }
        ui?.CloseAll();
    }

    private void OnAccountChanged()
    {
        var isAuthenticated = _accounts?.IsAuthenticated == true;
        if (isAuthenticated && !_wasAuthenticated)
        {
            _wasAuthenticated = true;
            TriggerCatalogSync("login");
        }
        else if (!isAuthenticated)
        {
            _wasAuthenticated = false;
        }
    }

    private async void TriggerCatalogSync(string reason)
    {
        CancelCatalogSync();
        var cts = new CancellationTokenSource();
        _catalogSyncCts = cts;

        try
        {
            var baseUrl = Godot.ProjectSettings.GetSetting("network/http_base_url", "http://127.0.0.1:37780/").AsString();
            if (!Uri.TryCreate(baseUrl, UriKind.Absolute, out var baseUri))
                return;

            var api = new AccountHttpClient(SharedCatalogHttp, baseUri);
            var outcome = await api.SyncCatalogAsync(cts.Token);
            if (cts.IsCancellationRequested)
                return;

            if (outcome.Updated)
            {
                var rt = GameCatalog.RuntimeParams;
                Godot.GD.Print(
                    $"[CatalogSync] ({reason}) 已同步服务端配置 v{outcome.ConfigVersion} " +
                    $"(min_players={rt.MinPlayers}, coin_multiplier={rt.CoinMultiplier:0.##})");
            }
            else if (outcome.NotModified)
            {
                Godot.GD.Print($"[CatalogSync] ({reason}) 服务端配置未变更 (304, v{outcome.ConfigVersion})");
            }
        }
        catch (OperationCanceledException)
        {
            // Leaving lobby or superseded by a newer refresh.
        }
        catch (Exception ex)
        {
            Godot.GD.PushWarning($"[CatalogSync] ({reason}) 同步失败，继续使用本地基线：{ex.Message}");
        }
        finally
        {
            if (ReferenceEquals(_catalogSyncCts, cts))
                _catalogSyncCts = null;
            cts.Dispose();
        }
    }

    private void CancelCatalogSync()
    {
        var cts = _catalogSyncCts;
        _catalogSyncCts = null;
        if (cts == null)
            return;
        try
        {
            cts.Cancel();
        }
        catch (ObjectDisposedException)
        {
            // Already disposed.
        }
    }

    private void OnGameStarted(GameStart gameStart)
    {
        if (_fsm == null)
            return;

        var ctx = _fsm.Owner.Context;
        ctx.PendingRoomClosed = false;
        ctx.PendingTransitionDisconnectReason = null;
        ctx.PendingGameStart = gameStart.Clone();
        ctx.RoomMemberNames.Clear();

        var app = UIComponent.Instance?.GetNodeOrNull<UiApplication>("UiApplication");
        if (app != null)
        {
            foreach (var kv in app.GetRoomMemberNames())
                ctx.RoomMemberNames[kv.Key] = kv.Value;
        }

        ctx.NextScene = SceneType.Main;
        ctx.NextProcedure = typeof(ProcedureBattle);
        _fsm.ChangeState<ProcedureChangeScene>();
    }

    private static void OnQuitRequested()
        => ProcedureComponent.Instance!.GetTree().Quit();
}
