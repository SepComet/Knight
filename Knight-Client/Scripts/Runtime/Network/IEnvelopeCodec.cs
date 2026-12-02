#nullable enable
using System;
using System.Text;
using Google.Protobuf;
using SepCore.Definition;

namespace SepCore.Runtime.Network;

/// <summary>
/// Envelope 序列化编解码抽象：用于在 Protobuf 二进制与 JSON 之间切换对照实验。
/// </summary>
public interface IEnvelopeCodec
{
    string FormatName { get; }
    byte[] Encode(MsgId msgId, IMessage message);
    Envelope Decode(ReadOnlySpan<byte> data);
}

/// <summary>默认 Protobuf 二进制编解码器。</summary>
public sealed class ProtobufEnvelopeCodec : IEnvelopeCodec
{
    public static readonly ProtobufEnvelopeCodec Instance = new();

    public string FormatName => "protobuf";

    public byte[] Encode(MsgId msgId, IMessage message) => EnvelopeCodec.Encode(msgId, message);

    public Envelope Decode(ReadOnlySpan<byte> data) => EnvelopeCodec.Decode(data);
}

/// <summary>Protobuf JSON 编解码器（与服务端 google.golang.org/protobuf/encoding/protojson 对齐）。</summary>
public sealed class JsonEnvelopeCodec : IEnvelopeCodec
{
    public static readonly JsonEnvelopeCodec Instance = new();

    private static readonly JsonFormatter Formatter = new(JsonFormatter.Settings.Default);
    private static readonly JsonParser Parser = new(JsonParser.Settings.Default);

    public string FormatName => "json";

    public byte[] Encode(MsgId msgId, IMessage message)
    {
        var envelope = EnvelopeCodec.Wrap(msgId, message);
        var json = Formatter.Format(envelope);
        return Encoding.UTF8.GetBytes(json);
    }

    public Envelope Decode(ReadOnlySpan<byte> data)
    {
        Envelope envelope;
        try
        {
            var json = Encoding.UTF8.GetString(data);
            envelope = Parser.Parse<Envelope>(json);
        }
        catch (Exception e) when (e is InvalidProtocolBufferException or InvalidJsonException or FormatException)
        {
            throw new EnvelopeViolationException($"JSON Envelope 解析失败:{e.Message}", e);
        }

        return EnvelopeCodec.Validate(envelope);
    }
}
