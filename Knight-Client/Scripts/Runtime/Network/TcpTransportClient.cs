#nullable enable
using System;
using System.Buffers.Binary;
using System.Collections.Concurrent;
using System.IO;
using System.Net.Sockets;
using System.Threading;
using System.Threading.Tasks;

namespace SepCore.Runtime.Network;

/// <summary>
/// 基于 TCP + 4 字节大端长度前缀分帧的传输实现，用于与 KCP 进行延迟/带宽对照实验。
/// 后台线程负责 socket 收发，所有事件通过队列封送到 <see cref="Tick"/> 调用线程同步派发。
/// </summary>
public sealed class TcpTransportClient : ITransportClient
{
    public const int MaxFrameSize = 1 << 20; // 1 MiB，与服务端 tcp.MaxFrameSize 对齐

    public string TransportName => "tcp";

    public event Action? Connected;
    public event Action<ArraySegment<byte>>? DataReceived;
    public event Action<string>? Disconnected;
    public event Action<string>? ErrorOccurred;

    private readonly ConcurrentQueue<Action> _events = new();
    private TcpClient? _tcp;
    private NetworkStream? _stream;
    private BlockingCollection<byte[]>? _sendQueue;
    private CancellationTokenSource? _cts;
    private int _generation;
    private long _bytesSent;
    private long _bytesReceived;

    public void Connect(string host, ushort port)
    {
        DisconnectInternal(emitEvent: false);

        var gen = Interlocked.Increment(ref _generation);
        Interlocked.Exchange(ref _bytesSent, 0);
        Interlocked.Exchange(ref _bytesReceived, 0);
        while (_events.TryDequeue(out _)) { }

        var cts = new CancellationTokenSource();
        var sendQueue = new BlockingCollection<byte[]>(256);
        var tcp = new TcpClient { NoDelay = true };

        _cts = cts;
        _sendQueue = sendQueue;
        _tcp = tcp;

        _ = Task.Run(() => RunConnectionAsync(gen, host, port, tcp, sendQueue, cts));
    }

    public void Disconnect()
    {
        var hadConn = _tcp != null || _cts != null;
        DisconnectInternal(emitEvent: false);
        if (hadConn)
            Disconnected?.Invoke("tcp disconnected");
    }

    public void Send(ArraySegment<byte> data)
    {
        var sendQueue = _sendQueue;
        var cts = _cts;
        if (sendQueue == null || cts == null || cts.IsCancellationRequested)
            return;

        if (data.Count > MaxFrameSize)
            throw new ArgumentOutOfRangeException(nameof(data), $"Frame too large: {data.Count} > {MaxFrameSize}");

        var copy = new byte[data.Count];
        data.AsSpan().CopyTo(copy);

        try
        {
            if (!sendQueue.TryAdd(copy))
            {
                EnqueueEvent(_generation, () => ErrorOccurred?.Invoke("tcp send queue full"));
                DisconnectInternal(emitEvent: true);
            }
        }
        catch (ObjectDisposedException) { }
        catch (InvalidOperationException) { }
    }

    public void Tick(float delta)
    {
        while (_events.TryDequeue(out var action))
            action();
    }

    public NetworkTransportStats GetStats()
    {
        return new NetworkTransportStats(
            RttMs: 0f,
            LossRate: 0f,
            SegmentsSent: 0,
            Retransmits: 0,
            BytesSent: (ulong)Interlocked.Read(ref _bytesSent),
            BytesReceived: (ulong)Interlocked.Read(ref _bytesReceived));
    }

    private async Task RunConnectionAsync(
        int gen,
        string host,
        ushort port,
        TcpClient tcp,
        BlockingCollection<byte[]> sendQueue,
        CancellationTokenSource cts)
    {
        var token = cts.Token;
        try
        {
            await tcp.ConnectAsync(host, port, token).ConfigureAwait(false);
            tcp.NoDelay = true;
            var stream = tcp.GetStream();
            _stream = stream;

            EnqueueEvent(gen, () => Connected?.Invoke());

            var writeTask = Task.Run(() => WriteLoop(gen, stream, sendQueue, token), token);
            await ReadLoopAsync(gen, stream, token).ConfigureAwait(false);
            sendQueue.CompleteAdding();
            await writeTask.ConfigureAwait(false);
        }
        catch (OperationCanceledException)
        {
            // 主动断开
        }
        catch (Exception e)
        {
            EnqueueEvent(gen, () => ErrorOccurred?.Invoke($"tcp:{e.Message}"));
        }
        finally
        {
            if (Volatile.Read(ref _generation) == gen && !cts.IsCancellationRequested)
                DisconnectInternal(emitEvent: true);
        }
    }

    private async Task ReadLoopAsync(int gen, NetworkStream stream, CancellationToken token)
    {
        var header = new byte[4];
        while (!token.IsCancellationRequested)
        {
            if (!await ReadExactAsync(stream, header, token).ConfigureAwait(false))
                return;

            var length = BinaryPrimitives.ReadUInt32BigEndian(header);
            if (length > MaxFrameSize)
                throw new InvalidDataException($"Frame too large: {length} > {MaxFrameSize}");

            var payload = new byte[length];
            if (length > 0 && !await ReadExactAsync(stream, payload, token).ConfigureAwait(false))
                return;

            Interlocked.Add(ref _bytesReceived, 4L + length);
            EnqueueEvent(gen, () => DataReceived?.Invoke(new ArraySegment<byte>(payload)));
        }
    }

    private void WriteLoop(int gen, NetworkStream stream, BlockingCollection<byte[]> sendQueue, CancellationToken token)
    {
        var header = new byte[4];
        try
        {
            foreach (var payload in sendQueue.GetConsumingEnumerable(token))
            {
                BinaryPrimitives.WriteUInt32BigEndian(header, (uint)payload.Length);
                Interlocked.Add(ref _bytesSent, 4L + payload.Length);
                stream.Write(header, 0, 4);
                if (payload.Length > 0)
                    stream.Write(payload, 0, payload.Length);
            }
        }
        catch (OperationCanceledException) { }
        catch (Exception e)
        {
            if (!token.IsCancellationRequested)
                EnqueueEvent(gen, () => ErrorOccurred?.Invoke($"tcp write:{e.Message}"));
        }
    }

    private static async Task<bool> ReadExactAsync(Stream stream, byte[] buffer, CancellationToken token)
    {
        var offset = 0;
        while (offset < buffer.Length)
        {
            var n = await stream.ReadAsync(buffer.AsMemory(offset, buffer.Length - offset), token).ConfigureAwait(false);
            if (n == 0)
                return false;
            offset += n;
        }
        return true;
    }

    private void EnqueueEvent(int gen, Action action)
    {
        _events.Enqueue(() =>
        {
            if (Volatile.Read(ref _generation) == gen)
                action();
        });
    }

    private void DisconnectInternal(bool emitEvent)
    {
        var gen = Interlocked.Increment(ref _generation);
        var cts = Interlocked.Exchange(ref _cts, null);
        var sendQueue = Interlocked.Exchange(ref _sendQueue, null);
        var stream = Interlocked.Exchange(ref _stream, null);
        var tcp = Interlocked.Exchange(ref _tcp, null);

        try { cts?.Cancel(); } catch { }
        try { sendQueue?.CompleteAdding(); } catch { }
        try { stream?.Dispose(); } catch { }
        try { tcp?.Dispose(); } catch { }
        try { cts?.Dispose(); } catch { }
        try { sendQueue?.Dispose(); } catch { }

        if (emitEvent)
            _events.Enqueue(() => Disconnected?.Invoke("tcp disconnected"));
    }
}
