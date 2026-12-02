#nullable enable
using System;

namespace SepCore.Runtime.Network;

/// <summary>
/// 客户端底层传输抽象：隔离 KCP 与 TCP 实现，供 <see cref="NetworkClient"/> 驱动连接与收发。
/// 约定所有事件均在 <see cref="Tick"/> 调用线程上同步触发。
/// </summary>
public interface ITransportClient
{
    string TransportName { get; }

    event Action? Connected;
    event Action<ArraySegment<byte>>? DataReceived;
    event Action<string>? Disconnected;
    event Action<string>? ErrorOccurred;

    void Connect(string host, ushort port);
    void Disconnect();
    void Send(ArraySegment<byte> data);
    void Tick(float delta);
    NetworkTransportStats GetStats();
}
