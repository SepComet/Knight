#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Runtime.Fsm;
using SepCore.Runtime.Luban;
using SepCore.Runtime.Network;

namespace SepCore.Procedure;

/// <summary>
/// 启动流程:引擎级组件均以 autoload 就绪,此处完成数据装配。
/// 完成后指定首次目标(大厅)并转入加载流程。
/// </summary>
public sealed class ProcedureLaunch : ProcedureBase
{
    public override void OnEnter(Fsm<ProcedureComponent> fsm)
    {
        var luban = LubanComponent.Instance
            ?? throw new InvalidOperationException("LubanComponent 未就绪,无法启动流程");
        if (!luban.IsLoaded)
            luban.LoadTables(); // 失败直接抛:数据装配属严重问题,不允许静默

        var tables = luban.Tables
            ?? throw new InvalidOperationException("LubanComponent.Tables 未就绪,无法装配业务数据目录");
        GameCatalog.ApplyTables(tables);

        // 房间布局烘焙产物：预测碰撞 / 点位唯一来源，并在握手时上送 layout_hash（PROTO_VERSION 13）
        if (!FileAccess.FileExists(RoomLayoutCatalog.GodotResourcePath))
            throw new InvalidOperationException($"缺少房间布局数据 {RoomLayoutCatalog.GodotResourcePath}");
        var layouts = RoomLayoutCatalog.Parse(FileAccess.GetFileAsString(RoomLayoutCatalog.GodotResourcePath));
        RoomLayoutCatalog.Apply(layouts);
        var network = NetworkComponent.Instance
            ?? throw new InvalidOperationException("NetworkComponent 未就绪,无法注入房间布局哈希");
        network.Client.RoomLayoutHash = layouts.LayoutHash;
    }

    public override void OnUpdate(Fsm<ProcedureComponent> fsm, float delta)
    {
        // 首次目标固定为大厅;谁切到 ProcedureChangeScene 谁负责指定目标场景与目标流程
        var flow = fsm.Owner;
        flow.Context.NextScene = SceneType.Menu;
        flow.Context.NextProcedure = typeof(ProcedureLobby);
        fsm.ChangeState<ProcedureLoading>();
    }
}
