#nullable enable
using System;
using System.Collections.Generic;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;
using SepCore.Battle;
using SepCore.UI.Battle;
using Xunit;

namespace SepCore.Tests;

public sealed class ClientTelemetryReporterTests
{
    private static readonly Uri TestEndpoint = new("http://127.0.0.1:37780/api/v1/debug/client-metrics");

    private static ClientTelemetryPayload SamplePayload(string sessionId = "exp-01", bool prediction = true) => new(
        SessionId: sessionId,
        Uid: 9007199254740993UL,
        RoomId: 42u,
        Fps: 59.5,
        RttMs: 103.25,
        AvgPosError: 0.185,
        ReconciliationsPerSec: 2.5,
        PredictionEnabled: prediction,
        InterpolationEnabled: true);

    [Fact]
    public async Task DisabledByDefault_DoesNotSendUntilEnabled()
    {
        var sent = new List<string>();
        using var reporter = new ClientTelemetryReporter(
            TestEndpoint,
            (_, json, _) =>
            {
                sent.Add(json);
                return Task.FromResult(true);
            });

        Assert.False(reporter.Enabled);
        Assert.False(NetSyncDebugModel.Default.TelemetryEnabled);
        Assert.False(reporter.CanAttempt(0.0));
        Assert.False(reporter.TryReport(0.0, SamplePayload()));
        Assert.Empty(sent);

        reporter.Enabled = true;
        Assert.True(reporter.CanAttempt(0.0));
        Assert.True(reporter.TryReport(0.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();

        Assert.Single(sent);
        Assert.Equal(1, reporter.SentCount);
    }

    [Theory]
    [InlineData(null, false)]
    [InlineData("", false)]
    [InlineData("0", false)]
    [InlineData("false", false)]
    [InlineData("1", true)]
    [InlineData("true", true)]
    [InlineData("TRUE", true)]
    [InlineData("yes", true)]
    [InlineData("on", true)]
    public void ResolveDefaultEnabledFromEnvironment_ParsesExpectedValues(string? raw, bool expected)
    {
        var enabled = ClientTelemetryReporter.ResolveDefaultEnabledFromEnvironment(key =>
            key == ClientTelemetryReporter.EnvEnabledKey ? raw : null);
        Assert.Equal(expected, enabled);
    }

    [Fact]
    public async Task ThrottlesToOneSecondInterval()
    {
        var sendCount = 0;
        using var reporter = new ClientTelemetryReporter(
            TestEndpoint,
            (_, _, _) =>
            {
                Interlocked.Increment(ref sendCount);
                return Task.FromResult(true);
            },
            initialEnabled: true,
            reportIntervalSeconds: 1.0);

        Assert.True(reporter.TryReport(10.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(1, sendCount);

        // Within 1.0s window -> throttled.
        Assert.False(reporter.TryReport(10.2, SamplePayload()));
        Assert.False(reporter.TryReport(10.99, SamplePayload()));
        Assert.Equal(1, sendCount);

        // At 11.0s -> allowed again.
        Assert.True(reporter.TryReport(11.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(2, sendCount);

        // At 11.5s -> throttled; at 12.1s -> allowed.
        Assert.False(reporter.TryReport(11.5, SamplePayload()));
        Assert.True(reporter.TryReport(12.1, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(3, sendCount);
    }

    [Fact]
    public async Task SerializesExactJsonSchemaWithStringUidAndClampedMetrics()
    {
        string? capturedJson = null;
        Uri? capturedEndpoint = null;
        using var reporter = new ClientTelemetryReporter(
            ClientTelemetryReporter.BuildEndpointUri(new Uri("http://127.0.0.1:37780/")),
            (uri, json, _) =>
            {
                capturedEndpoint = uri;
                capturedJson = json;
                return Task.FromResult(true);
            },
            initialEnabled: true,
            sessionId: "netem-thesis-run");

        var payload = SamplePayload(sessionId: "  netem-thesis-run  ", prediction: true);
        Assert.True(reporter.TryReport(1.0, payload));
        await reporter.WaitForInFlightAsync();

        Assert.Equal(TestEndpoint, capturedEndpoint);
        Assert.NotNull(capturedJson);

        using var doc = JsonDocument.Parse(capturedJson!);
        var root = doc.RootElement;
        Assert.Equal("netem-thesis-run", root.GetProperty("session_id").GetString());
        Assert.Equal(JsonValueKind.String, root.GetProperty("uid").ValueKind);
        Assert.Equal("9007199254740993", root.GetProperty("uid").GetString());
        Assert.Equal(42u, root.GetProperty("room_id").GetUInt32());
        Assert.Equal(59.5, root.GetProperty("fps").GetDouble(), 3);
        Assert.Equal(103.25, root.GetProperty("rtt_ms").GetDouble(), 3);
        Assert.Equal(0.185, root.GetProperty("avg_pos_error").GetDouble(), 4);
        Assert.Equal(2.5, root.GetProperty("reconciliations_per_sec").GetDouble(), 3);
        Assert.True(root.GetProperty("prediction_enabled").GetBoolean());
        Assert.True(root.GetProperty("interpolation_enabled").GetBoolean());

        // Non-finite & negative metrics must be safely sanitized without throwing.
        var dirtyJson = ClientTelemetryReporter.SerializePayload(new ClientTelemetryPayload(
            SessionId: new string('x', 100),
            Uid: 0UL,
            RoomId: 0u,
            Fps: double.NaN,
            RttMs: double.PositiveInfinity,
            AvgPosError: -5.0,
            ReconciliationsPerSec: 99999.0,
            PredictionEnabled: false,
            InterpolationEnabled: false));
        using var dirtyDoc = JsonDocument.Parse(dirtyJson);
        var dirtyRoot = dirtyDoc.RootElement;
        Assert.Equal(64, dirtyRoot.GetProperty("session_id").GetString()!.Length);
        Assert.Equal("0", dirtyRoot.GetProperty("uid").GetString());
        Assert.Equal(0.0, dirtyRoot.GetProperty("fps").GetDouble());
        Assert.Equal(0.0, dirtyRoot.GetProperty("rtt_ms").GetDouble());
        Assert.Equal(0.0, dirtyRoot.GetProperty("avg_pos_error").GetDouble());
        Assert.Equal(1000.0, dirtyRoot.GetProperty("reconciliations_per_sec").GetDouble());
    }

    [Fact]
    public async Task DropsConcurrentUploadWhileInFlight()
    {
        var gate = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        var started = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        var calls = 0;

        using var reporter = new ClientTelemetryReporter(
            TestEndpoint,
            async (_, _, ct) =>
            {
                Interlocked.Increment(ref calls);
                started.TrySetResult(true);
                return await gate.Task.WaitAsync(ct);
            },
            initialEnabled: true,
            reportIntervalSeconds: 1.0,
            timeoutSeconds: 5.0);

        Assert.True(reporter.TryReport(0.0, SamplePayload()));
        await started.Task;
        Assert.True(reporter.IsInFlight);

        // Even after throttle interval elapsed, concurrent in-flight upload must be dropped.
        Assert.False(reporter.TryReport(2.0, SamplePayload()));
        Assert.Equal(1, reporter.DroppedInFlightCount);
        Assert.Equal(1, calls);

        // Release in-flight request; subsequent upload succeeds.
        gate.SetResult(true);
        await reporter.WaitForInFlightAsync();
        Assert.False(reporter.IsInFlight);

        Assert.True(reporter.TryReport(3.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(2, calls);
        Assert.Equal(2, reporter.SentCount);
    }

    [Fact]
    public async Task SilentlyToleratesExceptionsAndAppliesFailureBackoff()
    {
        var attempt = 0;
        using var reporter = new ClientTelemetryReporter(
            TestEndpoint,
            (_, _, _) =>
            {
                var n = Interlocked.Increment(ref attempt);
                if (n == 1)
                    throw new InvalidOperationException("simulated sync failure");
                if (n == 2)
                    return Task.FromException<bool>(new TimeoutException("simulated async timeout"));
                if (n == 3)
                    return Task.FromResult(false); // e.g. HTTP 403 debug disabled
                return Task.FromResult(true);
            },
            initialEnabled: true,
            reportIntervalSeconds: 1.0,
            failureBackoffSeconds: 2.0,
            maxBackoffSeconds: 8.0);

        // 1st attempt throws synchronously inside callback -> never throws to caller, triggers 2s backoff.
        Assert.True(reporter.TryReport(0.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(1, reporter.FailedCount);
        Assert.Equal(0, reporter.SentCount);
        Assert.False(reporter.IsInFlight);

        // At t=1.5s still in 2s backoff.
        Assert.False(reporter.TryReport(1.5, SamplePayload()));

        // At t=2.0s retry allowed -> async exception -> 4s backoff.
        Assert.True(reporter.TryReport(2.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(2, reporter.FailedCount);
        Assert.False(reporter.TryReport(5.0, SamplePayload()));

        // At t=6.0s retry allowed -> returns false -> 8s backoff.
        Assert.True(reporter.TryReport(6.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(3, reporter.FailedCount);
        Assert.False(reporter.TryReport(13.0, SamplePayload()));

        // At t=14.0s retry succeeds -> resets backoff back to 1.0s interval.
        Assert.True(reporter.TryReport(14.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(1, reporter.SentCount);

        Assert.True(reporter.TryReport(15.0, SamplePayload()));
        await reporter.WaitForInFlightAsync();
        Assert.Equal(2, reporter.SentCount);
    }
}
