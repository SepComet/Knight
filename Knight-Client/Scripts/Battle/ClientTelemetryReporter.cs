#nullable enable
using System;
using System.Globalization;
using System.IO;
using System.Net.Http;
using System.Text;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;

namespace SepCore.Battle;

/// <summary>
/// 客户端弱网同步遥测上报负载（对齐服务端 POST /api/v1/debug/client-metrics 契约）。
/// 纯 C# 实现，不依赖 Godot 场景树，可直接单元测试。
/// </summary>
public readonly record struct ClientTelemetryPayload(
    string SessionId,
    ulong Uid,
    uint RoomId,
    double Fps,
    double RttMs,
    double AvgPosError,
    double ReconciliationsPerSec,
    bool PredictionEnabled,
    bool InterpolationEnabled);

/// <summary>可注入的异步遥测发送委托（返回 true 表示服务端接收成功）。</summary>
public delegate Task<bool> TelemetrySendAsync(Uri endpoint, string jsonPayload, CancellationToken cancellationToken);

/// <summary>
/// 客户端弱网同步遥测上报器（纯 C#，零 Godot 依赖）：
/// - 默认关闭，可通过 HUD F3 调试面板开关或环境变量 KNIGHT_TELEMETRY_ENABLED=1 开启；
/// - 固定节流为每 ReportIntervalSeconds（默认 1.0s）最多上报一次；
/// - 异步非阻塞发送（默认 2s 超时），并发在途请求直接丢弃，失败静默退避，绝不抛出异常或卡住主循环。
/// </summary>
public sealed class ClientTelemetryReporter : IDisposable
{
    public const string EnvEnabledKey = "KNIGHT_TELEMETRY_ENABLED";
    public const string EnvSessionIdKey = "KNIGHT_TELEMETRY_SESSION";
    public const string EndpointPath = "/api/v1/debug/client-metrics";
    public const double DefaultReportIntervalSeconds = 1.0;
    public const double DefaultTimeoutSeconds = 2.0;
    public const double DefaultFailureBackoffSeconds = 2.0;
    public const double DefaultMaxBackoffSeconds = 10.0;
    public const int MaxSessionIdLength = 64;

    private static readonly HttpClient SharedHttpClient = new()
    {
        Timeout = Timeout.InfiniteTimeSpan,
    };

    private readonly TelemetrySendAsync _sendAsync;
    private readonly double _timeoutSeconds;
    private readonly double _failureBackoffSeconds;
    private readonly double _maxBackoffSeconds;
    private readonly object _stateLock = new();
    private readonly CancellationTokenSource _disposeCts = new();

    private bool _enabled;
    private bool _hasAttempted;
    private double _lastAttemptSeconds;
    private double _nextAllowedSeconds;
    private int _consecutiveFailures;
    private int _inFlight;
    private int _sentCount;
    private int _failedCount;
    private int _droppedInFlightCount;
    private int _disposed;
    private volatile Task _lastSendTask = Task.CompletedTask;

    public Uri Endpoint { get; }
    public string SessionId { get; }
    public double ReportIntervalSeconds { get; }
    public bool IsInFlight => Volatile.Read(ref _inFlight) != 0;
    public int SentCount => Volatile.Read(ref _sentCount);
    public int FailedCount => Volatile.Read(ref _failedCount);
    public int DroppedInFlightCount => Volatile.Read(ref _droppedInFlightCount);

    public bool Enabled
    {
        get
        {
            lock (_stateLock)
                return _enabled;
        }
        set
        {
            lock (_stateLock)
            {
                if (_enabled == value)
                    return;
                _enabled = value;
                if (value)
                {
                    // 重新开启时清空历史退避状态，使下一次采样尽快上报。
                    _hasAttempted = false;
                    _consecutiveFailures = 0;
                }
            }
        }
    }

    public ClientTelemetryReporter(
        Uri baseUri,
        HttpClient? httpClient = null,
        bool? initialEnabled = null,
        string? sessionId = null,
        double reportIntervalSeconds = DefaultReportIntervalSeconds,
        double timeoutSeconds = DefaultTimeoutSeconds,
        double failureBackoffSeconds = DefaultFailureBackoffSeconds,
        double maxBackoffSeconds = DefaultMaxBackoffSeconds)
        : this(
            BuildEndpointUri(baseUri),
            CreateHttpSender(httpClient ?? SharedHttpClient),
            initialEnabled ?? ResolveDefaultEnabledFromEnvironment(),
            sessionId ?? ResolveSessionIdFromEnvironment(),
            reportIntervalSeconds,
            timeoutSeconds,
            failureBackoffSeconds,
            maxBackoffSeconds)
    {
    }

    public ClientTelemetryReporter(
        Uri endpoint,
        TelemetrySendAsync sendAsync,
        bool initialEnabled = false,
        string? sessionId = null,
        double reportIntervalSeconds = DefaultReportIntervalSeconds,
        double timeoutSeconds = DefaultTimeoutSeconds,
        double failureBackoffSeconds = DefaultFailureBackoffSeconds,
        double maxBackoffSeconds = DefaultMaxBackoffSeconds)
    {
        if (endpoint == null)
            throw new ArgumentNullException(nameof(endpoint));
        if (!endpoint.IsAbsoluteUri || (endpoint.Scheme != "http" && endpoint.Scheme != "https"))
            throw new ArgumentException("Telemetry endpoint must be an absolute HTTP(S) URI.", nameof(endpoint));
        if (!double.IsFinite(reportIntervalSeconds) || reportIntervalSeconds <= 0.0)
            throw new ArgumentOutOfRangeException(nameof(reportIntervalSeconds), "Report interval must be positive and finite.");
        if (!double.IsFinite(timeoutSeconds) || timeoutSeconds <= 0.0)
            throw new ArgumentOutOfRangeException(nameof(timeoutSeconds), "Timeout must be positive and finite.");
        if (!double.IsFinite(failureBackoffSeconds) || failureBackoffSeconds < 0.0)
            throw new ArgumentOutOfRangeException(nameof(failureBackoffSeconds), "Failure backoff must be non-negative and finite.");
        if (!double.IsFinite(maxBackoffSeconds) || maxBackoffSeconds < failureBackoffSeconds)
            throw new ArgumentOutOfRangeException(nameof(maxBackoffSeconds), "Max backoff must be >= failure backoff.");

        Endpoint = endpoint;
        _sendAsync = sendAsync ?? throw new ArgumentNullException(nameof(sendAsync));
        _enabled = initialEnabled;
        SessionId = SanitizeSessionId(string.IsNullOrWhiteSpace(sessionId) ? GenerateSessionId() : sessionId);
        ReportIntervalSeconds = reportIntervalSeconds;
        _timeoutSeconds = timeoutSeconds;
        _failureBackoffSeconds = failureBackoffSeconds;
        _maxBackoffSeconds = maxBackoffSeconds;
    }

    public static Uri BuildEndpointUri(Uri baseUri)
    {
        if (baseUri == null)
            throw new ArgumentNullException(nameof(baseUri));
        if (!baseUri.IsAbsoluteUri || (baseUri.Scheme != "http" && baseUri.Scheme != "https"))
            throw new ArgumentException("Base URI must be an absolute HTTP(S) URI.", nameof(baseUri));
        return new Uri(baseUri, EndpointPath);
    }

    /// <summary>解析 KNIGHT_TELEMETRY_ENABLED 环境变量（默认 false；1/true/yes/on 返回 true）。</summary>
    public static bool ResolveDefaultEnabledFromEnvironment(Func<string, string?>? getEnvVar = null)
    {
        var raw = (getEnvVar ?? Environment.GetEnvironmentVariable)(EnvEnabledKey);
        if (string.IsNullOrWhiteSpace(raw))
            return false;

        var trimmed = raw.Trim();
        return trimmed == "1"
            || trimmed.Equals("true", StringComparison.OrdinalIgnoreCase)
            || trimmed.Equals("yes", StringComparison.OrdinalIgnoreCase)
            || trimmed.Equals("on", StringComparison.OrdinalIgnoreCase);
    }

    /// <summary>解析可选 KNIGHT_TELEMETRY_SESSION 环境变量，未配置时生成短会话标识。</summary>
    public static string ResolveSessionIdFromEnvironment(Func<string, string?>? getEnvVar = null)
    {
        var raw = (getEnvVar ?? Environment.GetEnvironmentVariable)(EnvSessionIdKey);
        return string.IsNullOrWhiteSpace(raw) ? GenerateSessionId() : SanitizeSessionId(raw);
    }

    /// <summary>将遥测负载序列化为严格对齐 POST /api/v1/debug/client-metrics 的 JSON。</summary>
    public static string SerializePayload(ClientTelemetryPayload payload)
    {
        using var stream = new MemoryStream(256);
        using (var writer = new Utf8JsonWriter(stream))
        {
            writer.WriteStartObject();
            writer.WriteString("session_id", SanitizeSessionId(payload.SessionId));
            writer.WriteString("uid", payload.Uid.ToString(CultureInfo.InvariantCulture));
            writer.WriteNumber("room_id", payload.RoomId);
            writer.WriteNumber("fps", ClampFinite(payload.Fps, 0.0, 1000.0));
            writer.WriteNumber("rtt_ms", ClampFinite(payload.RttMs, 0.0, 60000.0));
            writer.WriteNumber("avg_pos_error", ClampFinite(payload.AvgPosError, 0.0, 1000.0));
            writer.WriteNumber("reconciliations_per_sec", ClampFinite(payload.ReconciliationsPerSec, 0.0, 1000.0));
            writer.WriteBoolean("prediction_enabled", payload.PredictionEnabled);
            writer.WriteBoolean("interpolation_enabled", payload.InterpolationEnabled);
            writer.WriteEndObject();
        }
        return Encoding.UTF8.GetString(stream.ToArray());
    }

    /// <summary>快速检查当前时刻是否满足节流与开启条件（用于避免每帧无谓采样）。</summary>
    public bool CanAttempt(double nowSeconds)
    {
        if (Volatile.Read(ref _disposed) != 0 || !double.IsFinite(nowSeconds))
            return false;

        lock (_stateLock)
        {
            if (!_enabled)
                return false;
            if (_hasAttempted && nowSeconds >= _lastAttemptSeconds && nowSeconds < _nextAllowedSeconds)
                return false;
        }
        return true;
    }

    /// <summary>
    /// 尝试上报一条遥测样本。
    /// 若关闭、未到节流窗口、处于失败退避期或已有在途请求，则立即返回 false 且不阻塞调用方。
    /// </summary>
    public bool TryReport(double nowSeconds, ClientTelemetryPayload payload)
    {
        if (Volatile.Read(ref _disposed) != 0 || !double.IsFinite(nowSeconds))
            return false;

        lock (_stateLock)
        {
            if (!_enabled)
                return false;
            if (_hasAttempted && nowSeconds >= _lastAttemptSeconds && nowSeconds < _nextAllowedSeconds)
                return false;
        }

        if (Interlocked.CompareExchange(ref _inFlight, 1, 0) != 0)
        {
            Interlocked.Increment(ref _droppedInFlightCount);
            return false;
        }

        lock (_stateLock)
        {
            // 双重校验防止并发释放或关闭
            if (!_enabled || Volatile.Read(ref _disposed) != 0)
            {
                Interlocked.Exchange(ref _inFlight, 0);
                return false;
            }
            _hasAttempted = true;
            _lastAttemptSeconds = nowSeconds;
            _nextAllowedSeconds = nowSeconds + ReportIntervalSeconds;
        }

        var normalized = string.IsNullOrWhiteSpace(payload.SessionId)
            ? payload with { SessionId = SessionId }
            : payload;
        var json = SerializePayload(normalized);
        _lastSendTask = SendSafeAsync(json, nowSeconds);
        return true;
    }

    /// <summary>重置节流与退避状态（例如切局或重绑会话时调用）。</summary>
    public void ResetThrottle()
    {
        lock (_stateLock)
        {
            _hasAttempted = false;
            _lastAttemptSeconds = 0.0;
            _nextAllowedSeconds = 0.0;
            _consecutiveFailures = 0;
        }
    }

    /// <summary>等待最近一次异步发送完成（仅供单元测试确定性等待）。</summary>
    public Task WaitForInFlightAsync() => _lastSendTask;

    public void Dispose()
    {
        if (Interlocked.Exchange(ref _disposed, 1) != 0)
            return;

        try
        {
            _disposeCts.Cancel();
        }
        catch
        {
            // 忽略释放阶段的取消异常
        }
        finally
        {
            _disposeCts.Dispose();
        }
    }

    private async Task SendSafeAsync(string json, double attemptSeconds)
    {
        try
        {
            using var cts = CancellationTokenSource.CreateLinkedTokenSource(_disposeCts.Token);
            cts.CancelAfter(TimeSpan.FromSeconds(_timeoutSeconds));
            var ok = await _sendAsync(Endpoint, json, cts.Token).ConfigureAwait(false);
            if (ok)
            {
                Interlocked.Increment(ref _sentCount);
                lock (_stateLock)
                    _consecutiveFailures = 0;
            }
            else
            {
                RecordFailure(attemptSeconds);
            }
        }
        catch
        {
            // 静默丢弃并退避，绝不向上抛出或阻塞主线程。
            RecordFailure(attemptSeconds);
        }
        finally
        {
            Interlocked.Exchange(ref _inFlight, 0);
        }
    }

    private void RecordFailure(double attemptSeconds)
    {
        Interlocked.Increment(ref _failedCount);
        if (_failureBackoffSeconds <= 0.0)
            return;

        lock (_stateLock)
        {
            _consecutiveFailures = Math.Min(_consecutiveFailures + 1, 8);
            var exponent = Math.Max(0, _consecutiveFailures - 1);
            var backoff = Math.Min(_maxBackoffSeconds, _failureBackoffSeconds * Math.Pow(2.0, exponent));
            var candidateNext = attemptSeconds + Math.Max(ReportIntervalSeconds, backoff);
            if (candidateNext > _nextAllowedSeconds)
                _nextAllowedSeconds = candidateNext;
        }
    }

    private static TelemetrySendAsync CreateHttpSender(HttpClient client)
    {
        return async (endpoint, jsonPayload, ct) =>
        {
            using var req = new HttpRequestMessage(HttpMethod.Post, endpoint)
            {
                Content = new StringContent(jsonPayload, Encoding.UTF8, "application/json"),
            };
            using var resp = await client.SendAsync(req, HttpCompletionOption.ResponseHeadersRead, ct).ConfigureAwait(false);
            return resp.IsSuccessStatusCode;
        };
    }

    private static string GenerateSessionId() => $"cli-{Guid.NewGuid().ToString("N")[..12]}";

    private static string SanitizeSessionId(string? value)
    {
        if (string.IsNullOrWhiteSpace(value))
            return string.Empty;

        var trimmed = value.Trim();
        return trimmed.Length <= MaxSessionIdLength ? trimmed : trimmed[..MaxSessionIdLength];
    }

    private static double ClampFinite(double value, double min, double max)
    {
        if (!double.IsFinite(value))
            return min;
        return Math.Clamp(value, min, max);
    }
}
