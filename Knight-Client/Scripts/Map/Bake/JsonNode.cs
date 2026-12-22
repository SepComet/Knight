#nullable enable
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text;

namespace SepCore.Map.Bake;

/// <summary>
/// 最小 JSON 节点模型 + 与 Python <c>json.dumps(ensure_ascii=False)</c> 逐字节一致的输出：
/// <list type="bullet">
/// <item><see cref="WriteIndented"/> = <c>indent=2</c>（空数组 <c>[]</c>、空对象 <c>{}</c>）。</item>
/// <item><see cref="WriteCompact"/> = <c>separators=(",", ":")</c>，用于 layout_hash。</item>
/// <item>浮点数按 Python repr：整数值输出 <c>4.0</c>，其余最短往返表示。</item>
/// </list>
/// 纯 C#，不依赖 Godot。
/// </summary>
public abstract class JsonNode
{
    public static JsonNode Int(long v) => new JsonInt(v);
    public static JsonNode Float(double v) => new JsonFloat(v);
    public static JsonNode Str(string v) => new JsonStr(v);
    public static JsonNode Bool(bool v) => new JsonBool(v);
    public static readonly JsonNode Null = new JsonNull();

    public string WriteIndented()
    {
        var sb = new StringBuilder();
        Write(sb, 0, true);
        return sb.ToString();
    }

    public string WriteCompact()
    {
        var sb = new StringBuilder();
        Write(sb, 0, false);
        return sb.ToString();
    }

    internal abstract void Write(StringBuilder sb, int depth, bool indent);

    internal static void NewLine(StringBuilder sb, int depth)
    {
        sb.Append('\n');
        sb.Append(' ', depth * 2);
    }
}

public sealed class JsonInt(long value) : JsonNode
{
    internal override void Write(StringBuilder sb, int depth, bool indent) =>
        sb.Append(value.ToString(CultureInfo.InvariantCulture));
}

public sealed class JsonFloat(double value) : JsonNode
{
    internal override void Write(StringBuilder sb, int depth, bool indent)
    {
        if (double.IsNaN(value) || double.IsInfinity(value))
            throw new InvalidOperationException("JSON 不支持 NaN / Infinity");
        if (value == Math.Floor(value) && Math.Abs(value) < 1e16)
        {
            sb.Append(((long)value).ToString(CultureInfo.InvariantCulture)).Append(".0");
            return;
        }
        sb.Append(value.ToString("R", CultureInfo.InvariantCulture));
    }
}

public sealed class JsonBool(bool value) : JsonNode
{
    internal override void Write(StringBuilder sb, int depth, bool indent) => sb.Append(value ? "true" : "false");
}

public sealed class JsonNull : JsonNode
{
    internal override void Write(StringBuilder sb, int depth, bool indent) => sb.Append("null");
}

public sealed class JsonStr(string value) : JsonNode
{
    internal override void Write(StringBuilder sb, int depth, bool indent)
    {
        sb.Append('"');
        foreach (var c in value)
        {
            switch (c)
            {
                case '"': sb.Append("\\\""); break;
                case '\\': sb.Append("\\\\"); break;
                case '\n': sb.Append("\\n"); break;
                case '\r': sb.Append("\\r"); break;
                case '\t': sb.Append("\\t"); break;
                case '\b': sb.Append("\\b"); break;
                case '\f': sb.Append("\\f"); break;
                default:
                    if (c < 0x20)
                        sb.Append("\\u").Append(((int)c).ToString("x4", CultureInfo.InvariantCulture));
                    else
                        sb.Append(c);
                    break;
            }
        }
        sb.Append('"');
    }
}

public sealed class JsonArr : JsonNode
{
    public List<JsonNode> Items { get; } = new();

    public JsonArr() { }

    public JsonArr(IEnumerable<JsonNode> items) => Items.AddRange(items);

    public JsonArr Add(JsonNode n)
    {
        Items.Add(n);
        return this;
    }

    internal override void Write(StringBuilder sb, int depth, bool indent)
    {
        if (Items.Count == 0)
        {
            sb.Append("[]");
            return;
        }
        sb.Append('[');
        for (var i = 0; i < Items.Count; i++)
        {
            if (i > 0)
                sb.Append(',');
            if (indent)
                NewLine(sb, depth + 1);
            Items[i].Write(sb, depth + 1, indent);
        }
        if (indent)
            NewLine(sb, depth);
        sb.Append(']');
    }
}

public sealed class JsonObj : JsonNode
{
    private readonly List<KeyValuePair<string, JsonNode>> _fields = new();

    public JsonObj Add(string key, JsonNode value)
    {
        _fields.Add(new KeyValuePair<string, JsonNode>(key, value));
        return this;
    }

    internal override void Write(StringBuilder sb, int depth, bool indent)
    {
        if (_fields.Count == 0)
        {
            sb.Append("{}");
            return;
        }
        sb.Append('{');
        for (var i = 0; i < _fields.Count; i++)
        {
            if (i > 0)
                sb.Append(',');
            if (indent)
                NewLine(sb, depth + 1);
            new JsonStr(_fields[i].Key).Write(sb, depth + 1, indent);
            sb.Append(indent ? ": " : ":");
            _fields[i].Value.Write(sb, depth + 1, indent);
        }
        if (indent)
            NewLine(sb, depth);
        sb.Append('}');
    }
}
