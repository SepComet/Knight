#nullable enable
using System;
using kcp2k;

namespace SepCore.Runtime.Network;

/// <summary>
/// 基于 kcp2k 的可靠 UDP 传输实现。
/// KCP 初始参数按协议固定：nodelay=1, interval=10, resend=2, nc=1；断线判定超时 10s。
/// </summary>
public sealed class KcpTransportClient : ITransportClient
{
    public string TransportName => "kcp";

    public event Action? Connected;
    public event Action<ArraySegment<byte>>? DataReceived;
    public event Action<string>? Disconnected;
    public event Action<string>? ErrorOccurred;

    private KcpClient? _client;
    private double _elapsedSeconds;
    private ulong _bytesSent;
    private ulong _bytesReceived;
    private readonly KcpLossRateEstimator _lossEstimator = new();

    public void Connect(string host, ushort port)
    {
        _elapsedSeconds = 0.0;
        _bytesSent = 0;
        _bytesReceived = 0;
        _lossEstimator.Reset();

        _client = new KcpClient(
            OnConnected: () => Connected?.Invoke(),
            OnData: (segment, _) =>
            {
                _bytesReceived += (ulong)segment.Count;
                DataReceived?.Invoke(segment);
            },
            OnDisconnected: () =>
            {
                _client = null;
                _lossEstimator.Reset();
                Disconnected?.Invoke("kcp disconnected");
            },
            OnError: (error, message) => ErrorOccurred?.Invoke($"{error}:{message}"),
            config: new KcpConfig(
                NoDelay: true,            // nodelay=1
                Interval: 10,             // interval=10
                FastResend: 2,            // resend=2
                CongestionWindow: false,  // nc=1(关闭拥塞控制)
                Timeout: 10_000));        // 10s 无入包判定断线(协议 §4.2)

        _client.Connect(host, port);
    }

    public void Disconnect()
    {
        var client = _client;
        if (client == null)
            return;
        client.Disconnect();
        _client = null;
        _lossEstimator.Reset();
    }

    public void Send(ArraySegment<byte> data)
    {
        var client = _client;
        if (client == null)
            return;
        _bytesSent += (ulong)data.Count;
        client.Send(data, KcpChannel.Reliable);
    }

    public void Tick(float delta)
    {
        var client = _client;
        if (client == null)
            return;

        client.Tick();

        if (float.IsFinite(delta) && delta > 0f)
            _elapsedSeconds += delta;

        _lossEstimator.Sample(_elapsedSeconds, client.TotalSegmentsSent, client.TotalRetransmits);
    }

    public NetworkTransportStats GetStats()
    {
        var client = _client;
        if (client == null)
            return default;

        var srtt = client.SmoothedRttMs;
        var rttMs = srtt > 0 ? (float)srtt : (float)client.rttInMilliseconds;
        return new NetworkTransportStats(
            rttMs,
            _lossEstimator.CurrentLossRate,
            client.TotalSegmentsSent,
            client.TotalRetransmits,
            _bytesSent,
            _bytesReceived);
    }
}
