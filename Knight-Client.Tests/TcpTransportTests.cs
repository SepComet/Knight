using System;
using System.Buffers.Binary;
using System.Diagnostics;
using System.IO;
using System.Net;
using System.Net.Sockets;
using System.Threading;
using System.Threading.Tasks;
using SepCore.Definition;
using SepCore.Runtime.Network;
using Xunit;

namespace SepCore.Tests;

public class TcpTransportTests
{
    [Theory]
    [InlineData(false)] // Protobuf
    [InlineData(true)]  // JSON
    public async Task NetworkClient_TcpHandshakeAndMessage_WorksForProtobufAndJson(bool useJson)
    {
        IEnvelopeCodec codec = useJson ? JsonEnvelopeCodec.Instance : ProtobufEnvelopeCodec.Instance;

        using var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var port = (ushort)((IPEndPoint)listener.LocalEndpoint).Port;

        using var cts = new CancellationTokenSource(TimeSpan.FromSeconds(5));
        var serverTask = Task.Run(async () =>
        {
            using var serverClient = await listener.AcceptTcpClientAsync(cts.Token);
            serverClient.NoDelay = true;
            await using var stream = serverClient.GetStream();

            // 1. Read HandshakeReq
            var reqBytes = await ReadFrameAsync(stream, cts.Token);
            var reqEnv = codec.Decode(reqBytes);
            Assert.Equal(MsgId.MsgHandshakeReq, reqEnv.MsgId);
            Assert.Equal("tcp-token", reqEnv.HandshakeReq.Token);

            // 2. Send HandshakeAck
            var ackBytes = codec.Encode(MsgId.MsgHandshakeAck, new HandshakeAck
            {
                Uid = 42,
                Name = "TcpHero",
            });
            await WriteFrameAsync(stream, ackBytes, cts.Token);

            // 3. Read LeaveRoom echo/ack check
            var leaveBytes = await ReadFrameAsync(stream, cts.Token);
            var leaveEnv = codec.Decode(leaveBytes);
            Assert.Equal(MsgId.MsgLeaveRoom, leaveEnv.MsgId);
        }, cts.Token);

        var client = new NetworkClient(
            new NetworkClientConfig(),
            () => new TcpTransportClient(),
            codec);

        var connected = false;
        client.Connected += () => connected = true;
        client.Connect("127.0.0.1", port, "tcp-token");

        var sw = Stopwatch.StartNew();
        while (!connected && sw.Elapsed < TimeSpan.FromSeconds(3))
        {
            client.Update(0.016f);
            await Task.Delay(5, cts.Token);
        }

        Assert.True(connected, "TCP NetworkClient failed to complete handshake");
        Assert.Equal(NetworkState.Connected, client.State);
        Assert.Equal(42UL, client.Uid);
        Assert.Equal("TcpHero", client.Name);

        client.Send(new LeaveRoom());
        await serverTask;

        var stats = client.GetTransportStats();
        Assert.True(stats.BytesSent > 0);
        Assert.True(stats.BytesReceived > 0);

        client.Disconnect();
        Assert.Equal(NetworkState.Disconnected, client.State);
    }

    private static async Task<byte[]> ReadFrameAsync(Stream stream, CancellationToken token)
    {
        var hdr = new byte[4];
        await stream.ReadExactlyAsync(hdr, token);
        var len = BinaryPrimitives.ReadUInt32BigEndian(hdr);
        var buf = new byte[len];
        if (len > 0)
            await stream.ReadExactlyAsync(buf, token);
        return buf;
    }

    private static async Task WriteFrameAsync(Stream stream, byte[] payload, CancellationToken token)
    {
        var hdr = new byte[4];
        BinaryPrimitives.WriteUInt32BigEndian(hdr, (uint)payload.Length);
        await stream.WriteAsync(hdr, token);
        if (payload.Length > 0)
            await stream.WriteAsync(payload, token);
    }
}
