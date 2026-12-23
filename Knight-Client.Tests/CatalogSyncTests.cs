#nullable enable
using System;
using System.Collections.Generic;
using System.Net;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using SepCore.Battle;
using SepCore.UI.Auth.Services;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class CatalogSyncTests : IDisposable
{
    public CatalogSyncTests()
    {
        GameCatalog.ResetRemoteOverrides();
    }

    public void Dispose()
    {
        GameCatalog.ResetRemoteOverrides();
    }

    [Fact]
    public async Task AccountHttpClient_ParsesFullCatalogRuntimeParamsCharactersAndWeapons()
    {
        const string payload = """
        {
          "config_version": 4,
          "runtime_params": {
            "min_players": 1,
            "coin_multiplier": 1.75
          },
          "max_character_level": 6,
          "hp_per_level": 12,
          "damage_bonus_per_level": 0.08,
          "upgrade_cost_per_level": 60,
          "characters": [
            {
              "id": 1,
              "name": "knight",
              "display_name": "骑士",
              "initially_owned": true,
              "default_weapon_id": 1,
              "base_hp": 145,
              "base_shield": 7,
              "base_energy": 220,
              "speed": 6.4,
              "collider_radius": 0.16,
              "skill_id": 1,
              "skill_name": "战术冲刺",
              "unlock_cost": 0,
              "shield_regen_delay": 2.5,
              "shield_regen_interval": 0.8,
              "shield_regen_amount": 2,
              "shield_overflow_protection": true,
              "description": "热更测试骑士"
            }
          ],
          "weapons": [
            {
              "id": 4,
              "name": "grenade_launcher",
              "display_name": "榴弹发射器",
              "description": "热更范围榴弹",
              "rarity": 3,
              "shop_price": 45,
              "cooldown_sec": 0.65,
              "damage": 48,
              "projectile_speed": 15.5,
              "range": 14.0,
              "pellets": 2,
              "spread_deg": 8.5,
              "pierce_count": 2,
              "splash_radius": 3.25,
              "energy_cost": 4
            },
            {
              "id": 2,
              "name": "shotgun",
              "damage": 14,
              "pellet_count": 7,
              "spread_deg": 24.0
            }
          ]
        }
        """;

        var handler = new StubHttpHandler(_ => JsonResponse(payload, "\"v4\""));
        using var http = new HttpClient(handler);
        var api = new AccountHttpClient(http, new Uri("http://127.0.0.1:37780/"));

        var catalog = await api.GetCatalogAsync();

        Assert.Equal(4UL, catalog.ConfigVersion);
        Assert.Equal("\"v4\"", catalog.ETag);
        Assert.Equal(1, catalog.EffectiveRuntimeParams.MinPlayers);
        Assert.Equal(1.75, catalog.EffectiveRuntimeParams.CoinMultiplier, 3);
        Assert.Equal(6, catalog.MaxCharacterLevel);
        Assert.Equal(12, catalog.HpPerLevel);
        Assert.Equal(0.08f, catalog.DamageBonusPerLevel, 4);
        Assert.Equal(60, catalog.UpgradeCostPerLevel);

        Assert.Equal(1, catalog.CharacterCount);
        var ch = Assert.Single(catalog.CharacterOverrides);
        Assert.Equal(1u, ch.Id);
        Assert.Equal(145, ch.BaseHp);
        Assert.Equal(7, ch.BaseShield);
        Assert.Equal(220, ch.BaseEnergy);
        Assert.Equal(6.4f, ch.Speed!.Value, 3);
        Assert.Equal(2.5f, ch.ShieldRegenDelay!.Value, 3);
        Assert.Equal(0.8f, ch.ShieldRegenInterval!.Value, 3);
        Assert.Equal(2, ch.ShieldRegenAmount);

        Assert.Equal(2, catalog.WeaponCount);
        var grenade = catalog.WeaponOverrides[0];
        Assert.Equal(4u, grenade.Id);
        Assert.Equal(48, grenade.Damage);
        Assert.Equal(0.65f, grenade.CooldownSec!.Value, 3);
        Assert.Equal(15.5f, grenade.ProjectileSpeed!.Value, 3);
        Assert.Equal(14.0f, grenade.Range!.Value, 3);
        Assert.Equal(2, grenade.PelletCount);
        Assert.Equal(8.5f, grenade.SpreadDeg!.Value, 3);
        Assert.Equal(2, grenade.PierceCount);
        Assert.Equal(3.25f, grenade.SplashRadius!.Value, 3);
        Assert.Equal(4, grenade.EnergyCost);
        Assert.Equal(45, grenade.ShopPrice);

        // 兼容 pellet_count 字段别名
        var shotgun = catalog.WeaponOverrides[1];
        Assert.Equal(2u, shotgun.Id);
        Assert.Equal(7, shotgun.PelletCount);
    }

    [Fact]
    public async Task AccountHttpClient_FetchCatalog_SendsIfNoneMatch_Handles304WithoutReparsing_AndUpdatesOnBump()
    {
        ulong serverVersion = 3;
        var seenIfNoneMatch = new List<string?>();

        var handler = new StubHttpHandler(req =>
        {
            var inm = req.Headers.TryGetValues("If-None-Match", out var vals)
                ? string.Join(",", vals)
                : null;
            seenIfNoneMatch.Add(inm);

            var currentTag = $"\"v{serverVersion}\"";
            if (string.Equals(inm, currentTag, StringComparison.Ordinal))
            {
                // 故意放无效 JSON 内容以验证客户端 304 分支完全不会尝试解析响应体
                var res304 = new HttpResponseMessage(HttpStatusCode.NotModified)
                {
                    Content = new StringContent("NOT_JSON_MUST_NOT_BE_PARSED", Encoding.UTF8, "text/plain"),
                };
                res304.Headers.ETag = EntityTagHeaderValue.Parse(currentTag);
                return res304;
            }

            var json = $$"""
            {
              "config_version": {{serverVersion}},
              "runtime_params": { "min_players": 1, "coin_multiplier": 2.0 },
              "characters": [{ "id": 1, "speed": {{(serverVersion == 3 ? "6.2" : "7.0")}} }],
              "weapons": [{ "id": 1, "damage": {{(serverVersion == 3 ? 25 : 30)}} }]
            }
            """;
            return JsonResponse(json, currentTag);
        });

        using var http = new HttpClient(handler);
        var api = new AccountHttpClient(http, new Uri("http://127.0.0.1:37780/"));

        // 1) 首次拉取无 If-None-Match -> 200 OK
        var first = await api.FetchCatalogAsync();
        Assert.False(first.NotModified);
        Assert.Equal("\"v3\"", first.ETag);
        Assert.NotNull(first.Catalog);
        Assert.Equal(3UL, first.Catalog!.ConfigVersion);
        Assert.Equal("\"v3\"", api.CachedCatalogETag);
        Assert.Equal(3UL, api.CachedCatalogVersion);

        // 2) 再次拉取自动携带 If-None-Match: "v3" -> 304 Not Modified（无解析）
        var second = await api.FetchCatalogAsync();
        Assert.True(second.NotModified);
        Assert.Null(second.Catalog);
        Assert.Equal("\"v3\"", second.ETag);

        // 3) 服务端热更版本升至 v4 -> 携带 "v3" 命中 200 OK 并刷新缓存至 "v4"
        serverVersion = 4;
        var third = await api.FetchCatalogAsync();
        Assert.False(third.NotModified);
        Assert.Equal("\"v4\"", third.ETag);
        Assert.NotNull(third.Catalog);
        Assert.Equal(4UL, third.Catalog!.ConfigVersion);
        Assert.Equal(30, third.Catalog.WeaponOverrides[0].Damage);
        Assert.Equal("\"v4\"", api.CachedCatalogETag);
        Assert.Equal(4UL, api.CachedCatalogVersion);

        Assert.Equal(new[] { null, "\"v3\"", "\"v3\"" }, seenIfNoneMatch);
    }

    [Fact]
    public async Task GameCatalog_SyncOverrides_TracksVersionPreservesVisualBaselineHandles304AndResets()
    {
        var baseKnight = GameCatalog.GetCharacter(1);
        var baseRanger = GameCatalog.GetCharacter(2);
        var baseGrenade = GameCatalog.GetWeapon(4);
        var baseMaxLv = GameCatalog.MaxCharacterLevel;

        Assert.Equal(0UL, GameCatalog.CurrentConfigVersion);
        Assert.False(GameCatalog.HasRemoteOverrides);
        Assert.Null(GameCatalog.CurrentETag);

        ulong serverVersion = 5;
        var updateEvents = new List<ulong>();
        void OnUpdated(ulong v) => updateEvents.Add(v);
        GameCatalog.RemoteCatalogUpdated += OnUpdated;

        try
        {
            var handler = new StubHttpHandler(req =>
            {
                var inm = req.Headers.TryGetValues("If-None-Match", out var vals)
                    ? string.Join(",", vals)
                    : null;
                var etag = $"\"v{serverVersion}\"";
                if (string.Equals(inm, etag, StringComparison.Ordinal))
                {
                    var res = new HttpResponseMessage(HttpStatusCode.NotModified);
                    res.Headers.ETag = EntityTagHeaderValue.Parse(etag);
                    return res;
                }

                if (serverVersion == 5)
                {
                    return JsonResponse("""
                    {
                      "config_version": 5,
                      "runtime_params": { "min_players": 1, "coin_multiplier": 2.5 },
                      "characters": [
                        {
                          "id": 1,
                          "base_hp": 180,
                          "base_shield": 8,
                          "base_energy": 260,
                          "speed": 7.5,
                          "unlock_cost": 0,
                          "shield_regen_delay": 2.0,
                          "shield_regen_amount": 3
                        },
                        {
                          "id": 2,
                          "unlock_cost": 250,
                          "speed": 6.8
                        }
                      ],
                      "weapons": [
                        {
                          "id": 4,
                          "damage": 55,
                          "cooldown_sec": 0.5,
                          "projectile_speed": 18.0,
                          "range": 17.5,
                          "energy_cost": 2,
                          "shop_price": 40,
                          "pellets": 1,
                          "spread_deg": 0.0,
                          "pierce_count": 2,
                          "splash_radius": 3.5
                        }
                      ]
                    }
                    """, etag);
                }

                // v6: 游侠还原为默认（不再出现在补丁中），仅覆盖骑士血量
                return JsonResponse("""
                {
                  "config_version": 6,
                  "runtime_params": { "min_players": 2, "coin_multiplier": 1.25 },
                  "characters": [
                    { "id": 1, "base_hp": 150 }
                  ],
                  "weapons": []
                }
                """, etag);
            });

            using var http = new HttpClient(handler);
            var apiFirst = new AccountHttpClient(http, new Uri("http://127.0.0.1:37780/"));

            // 1) 首次同步 v5
            var first = await apiFirst.SyncCatalogAsync();
            Assert.True(first.Updated);
            Assert.False(first.NotModified);
            Assert.Equal(5UL, GameCatalog.CurrentConfigVersion);
            Assert.Equal("\"v5\"", GameCatalog.CurrentETag);
            Assert.True(GameCatalog.HasRemoteOverrides);
            Assert.Equal(1, GameCatalog.RuntimeParams.MinPlayers);
            Assert.Equal(2.5, GameCatalog.RuntimeParams.CoinMultiplier, 3);

            var knightV5 = GameCatalog.GetCharacter(1);
            Assert.Equal(180, knightV5.BaseHp);
            Assert.Equal(8, knightV5.BaseShield);
            Assert.Equal(260, knightV5.BaseEnergy);
            Assert.Equal(7.5f, knightV5.Speed, 3);
            Assert.Equal(2.0f, knightV5.ShieldRegenDelay, 3);
            Assert.Equal(3, knightV5.ShieldRegenAmount);
            // 客户端视觉字段必须保留 Luban .tres 基线
            Assert.Equal(baseKnight.AccentColorHex, knightV5.AccentColorHex);
            Assert.Equal(baseKnight.EntityName, knightV5.EntityName);
            Assert.Equal(baseKnight.PortraitSpriteKey, knightV5.PortraitSpriteKey);
            Assert.Equal(baseKnight.PortraitTexturePath, knightV5.PortraitTexturePath);

            var rangerV5 = GameCatalog.GetCharacter(2);
            Assert.Equal(250, rangerV5.UnlockCost);
            Assert.Equal(6.8f, rangerV5.Speed, 3);

            var grenadeV5 = GameCatalog.GetWeapon(4);
            Assert.Equal(55, grenadeV5.Damage);
            Assert.Equal(0.5f, grenadeV5.CooldownSec, 3);
            Assert.Equal(18.0f, grenadeV5.ProjectileSpeed, 3);
            Assert.Equal(17.5f, grenadeV5.Range, 3);
            Assert.Equal(2, grenadeV5.EnergyCost);
            Assert.Equal(40, grenadeV5.ShopPrice);
            Assert.Equal(2, grenadeV5.PierceCount);
            Assert.Equal(3.5f, grenadeV5.SplashRadius, 3);
            Assert.Equal(baseGrenade.CoreColorHex, grenadeV5.CoreColorHex);
            Assert.Equal(baseGrenade.GlowColorHex, grenadeV5.GlowColorHex);
            Assert.Equal(baseGrenade.VisualBarrelLengthPx, grenadeV5.VisualBarrelLengthPx);
            Assert.Equal(baseMaxLv, GameCatalog.MaxCharacterLevel);

            // 2) 模拟返回大厅新创建的 AccountHttpClient 实例 -> 自动读取 GameCatalog.CurrentETag 命中 304
            var apiReturnLobby = new AccountHttpClient(http, new Uri("http://127.0.0.1:37780/"));
            var second = await apiReturnLobby.SyncCatalogAsync();
            Assert.False(second.Updated);
            Assert.True(second.NotModified);
            Assert.Equal(5UL, second.ConfigVersion);
            Assert.Single(updateEvents);

            // 3) 服务端热更到 v6（撤销游侠/武器覆盖）-> 基于 Luban 基线合并，不残留 v5 旧覆盖
            serverVersion = 6;
            var third = await apiReturnLobby.SyncCatalogAsync();
            Assert.True(third.Updated);
            Assert.Equal(6UL, GameCatalog.CurrentConfigVersion);
            Assert.Equal(150, GameCatalog.GetCharacter(1).BaseHp);
            Assert.Equal(baseKnight.Speed, GameCatalog.GetCharacter(1).Speed);
            Assert.Equal(baseRanger.UnlockCost, GameCatalog.GetCharacter(2).UnlockCost);
            Assert.Equal(baseRanger.Speed, GameCatalog.GetCharacter(2).Speed);
            Assert.Equal(baseGrenade.Damage, GameCatalog.GetWeapon(4).Damage);
            Assert.Equal(new ulong[] { 5UL, 6UL }, updateEvents);

            // 4) ResetRemoteOverrides 安全还原 Luban 基线
            GameCatalog.ResetRemoteOverrides();
            Assert.Equal(0UL, GameCatalog.CurrentConfigVersion);
            Assert.Null(GameCatalog.CurrentETag);
            Assert.False(GameCatalog.HasRemoteOverrides);
            Assert.Equal(2, GameCatalog.RuntimeParams.MinPlayers);
            Assert.Equal(1.0, GameCatalog.RuntimeParams.CoinMultiplier, 3);
            Assert.Equal(baseKnight, GameCatalog.GetCharacter(1));
            Assert.Equal(baseRanger, GameCatalog.GetCharacter(2));
            Assert.Equal(baseGrenade, GameCatalog.GetWeapon(4));
        }
        finally
        {
            GameCatalog.RemoteCatalogUpdated -= OnUpdated;
        }
    }

    [Fact]
    public void GameCatalog_ApplyRemoteOverrides_IgnoresInvalidBoundsAndKeepsBaselineSafe()
    {
        var baseKnight = GameCatalog.GetCharacter(1);
        var baseRifle = GameCatalog.GetWeapon(1);

        GameCatalog.ApplyRemoteOverrides(new RemoteCatalogPatch(
            ConfigVersion: 9,
            RuntimeParams: new CatalogRuntimeParams(MinPlayers: 0, CoinMultiplier: double.NaN),
            Characters: new[]
            {
                new CharacterCatalogOverride(
                    Id: 1,
                    BaseHp: -10,
                    BaseShield: -5,
                    Speed: float.NaN,
                    ShieldRegenDelay: float.PositiveInfinity),
            },
            Weapons: new[]
            {
                new WeaponCatalogOverride(
                    Id: 1,
                    Damage: 0,
                    CooldownSec: -1f,
                    ProjectileSpeed: float.NegativeInfinity,
                    EnergyCost: -3),
            }));

        Assert.Equal(9UL, GameCatalog.CurrentConfigVersion);
        Assert.Equal(2, GameCatalog.RuntimeParams.MinPlayers);
        Assert.Equal(1.0, GameCatalog.RuntimeParams.CoinMultiplier, 3);
        Assert.Equal(baseKnight.BaseHp, GameCatalog.GetCharacter(1).BaseHp);
        Assert.Equal(baseKnight.BaseShield, GameCatalog.GetCharacter(1).BaseShield);
        Assert.Equal(baseKnight.Speed, GameCatalog.GetCharacter(1).Speed);
        Assert.Equal(baseRifle.Damage, GameCatalog.GetWeapon(1).Damage);
        Assert.Equal(baseRifle.CooldownSec, GameCatalog.GetWeapon(1).CooldownSec);
        Assert.Equal(baseRifle.ProjectileSpeed, GameCatalog.GetWeapon(1).ProjectileSpeed);
        Assert.Equal(baseRifle.EnergyCost, GameCatalog.GetWeapon(1).EnergyCost);
    }

    [Fact]
    public async Task LocalPlayerPredictor_MatchesHotReloadedServerSpeedWithZeroReconciliation()
    {
        const float hotReloadedSpeed = 7.25f;
        var handler = new StubHttpHandler(_ => JsonResponse($$"""
        {
          "config_version": 12,
          "runtime_params": { "min_players": 1, "coin_multiplier": 1.0 },
          "characters": [
            { "id": 1, "speed": {{hotReloadedSpeed}} }
          ],
          "weapons": []
        }
        """, "\"v12\""));

        using var http = new HttpClient(handler);
        var api = new AccountHttpClient(http, new Uri("http://127.0.0.1:37780/"));
        var sync = await api.SyncCatalogAsync();
        Assert.True(sync.Updated);

        var syncedSpeed = GameCatalog.GetCharacter(1).Speed;
        Assert.Equal(hotReloadedSpeed, syncedSpeed, 3);

        var map = BattleMapCatalog.Get(1);
        var start = new BattleVec2(4.0f, 10.0f);
        var predictor = new LocalPlayerPredictor();
        predictor.SetMoveSpeed(syncedSpeed);
        predictor.Reset(start);

        var tracker = new InputBatchTracker();
        var serverPos = start;
        var stepSec = predictor.Config.StepSeconds;
        var radius = predictor.Config.PlayerRadius;

        for (var i = 0; i < 12; i++)
        {
            var cmd = tracker.Record(1f, 0.25f, 0f, 0u);
            predictor.ApplyLocalInput(cmd, map);
            serverPos = LocalPlayerPredictor.StepMove(
                serverPos, cmd.MoveX, cmd.MoveY, hotReloadedSpeed, stepSec, radius, map, out _);
        }

        const uint ackSeq = 8u;
        var ackPos = start;
        for (var i = 0; i < 8; i++)
        {
            var cmd = tracker.PendingInputs[i];
            ackPos = LocalPlayerPredictor.StepMove(
                ackPos, cmd.MoveX, cmd.MoveY, hotReloadedSpeed, stepSec, radius, map, out _);
        }
        tracker.Acknowledge(ackSeq);

        var reconcile = predictor.Reconcile(ackPos, 0f, true, true, ackSeq, tracker.PendingInputs, map);
        Assert.False(reconcile.Reconciled);
        Assert.False(reconcile.HardSnapped);
        Assert.True(reconcile.PositionError < 1e-4f, $"err={reconcile.PositionError}");
        Assert.InRange(MathF.Abs(predictor.PredictedPosition.X - serverPos.X), 0f, 1e-4f);
        Assert.InRange(MathF.Abs(predictor.PredictedPosition.Y - serverPos.Y), 0f, 1e-4f);
    }

    private static HttpResponseMessage JsonResponse(string json, string? etag = null)
    {
        var resp = new HttpResponseMessage(HttpStatusCode.OK)
        {
            Content = new StringContent(json, Encoding.UTF8, "application/json"),
        };
        if (!string.IsNullOrWhiteSpace(etag))
            resp.Headers.ETag = EntityTagHeaderValue.Parse(etag);
        return resp;
    }

    private sealed class StubHttpHandler(Func<HttpRequestMessage, HttpResponseMessage> responder) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
            => Task.FromResult(responder(request));
    }
}
