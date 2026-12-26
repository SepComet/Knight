#nullable enable
using System.Collections.Generic;
using Godot;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Runtime.Network;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class Phase2CombatSynergyTests
{
    [Fact]
    public void HolyMedicGun_AutoAim_PrioritizesInjuredStandingAlliesAndFallsBackToEnemies()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        var selfPlayer = new EntityState
        {
            EntityId = 1,
            Type = EntityType.EntityPlayer,
            State = EntityAnimState.AnimIdle,
            Hp = 20,
            MaxHp = 100,
            Shield = 0,
            MaxShield = 50,
            PosX = 0f,
            PosY = 0f,
        };
        var downedAlly = new EntityState
        {
            EntityId = 2,
            Type = EntityType.EntityPlayer,
            State = EntityAnimState.AnimDowned,
            Hp = 0,
            MaxHp = 100,
            Shield = 0,
            MaxShield = 50,
            PosX = 1f,
            PosY = 0f,
        };
        var fullAlly = new EntityState
        {
            EntityId = 3,
            Type = EntityType.EntityPlayer,
            State = EntityAnimState.AnimIdle,
            Hp = 100,
            MaxHp = 100,
            Shield = 50,
            MaxShield = 50,
            PosX = 1.5f,
            PosY = 0f,
        };
        var shieldDamagedAlly = new EntityState
        {
            EntityId = 4,
            Type = EntityType.EntityPlayer,
            State = EntityAnimState.AnimIdle,
            Hp = 100,
            MaxHp = 100,
            Shield = 20,
            MaxShield = 50,
            PosX = 2f,
            PosY = 0f,
        };
        var criticalAlly = new EntityState
        {
            EntityId = 5,
            Type = EntityType.EntityPlayer,
            State = EntityAnimState.AnimIdle,
            Hp = 25,
            MaxHp = 100,
            Shield = 0,
            MaxShield = 50,
            PosX = 5f,
            PosY = 0f,
        };
        var enemy = new EntityState
        {
            EntityId = 10,
            Type = EntityType.EntityEnemy,
            State = EntityAnimState.AnimIdle,
            Hp = 50,
            MaxHp = 50,
            PosX = 1.2f,
            PosY = 0f,
        };

        var entities = new[] { selfPlayer, downedAlly, fullAlly, shieldDamagedAlly, criticalAlly, enemy };
        var candidates = new List<AutoAimCandidate>();

        // 1. 圣光医疗枪（ID=21）：优先锁定血盾比例最低的存活站立远程队友（criticalAlly=5），忽略自己/倒地/满状态队友
        AutoAimCandidateFilter.Collect(entities, e => new Vector2(e.PosX, e.PosY), candidates, localWeaponId: 21u, localPlayerEntityId: 1u);
        var medicResult = AutoAimSelector.Select(Vector2.Zero, candidates, Vector2.Zero, 0f, maxRange: 10f);
        Assert.True(medicResult.HasTarget);
        Assert.Equal(AutoAimTargetKind.Ally, medicResult.TargetKind);
        Assert.Equal("ally", medicResult.TargetKindName);
        Assert.Equal(5u, medicResult.TargetEntityId);

        // 2. 非医疗武器（手枪 ID=1）：绝不锁定队友，锁定最近敌人
        AutoAimCandidateFilter.Collect(entities, e => new Vector2(e.PosX, e.PosY), candidates, localWeaponId: 1u, localPlayerEntityId: 1u);
        var pistolResult = AutoAimSelector.Select(Vector2.Zero, candidates, Vector2.Zero, 0f, maxRange: 10f);
        Assert.Equal(AutoAimTargetKind.Enemy, pistolResult.TargetKind);
        Assert.Equal(10u, pistolResult.TargetEntityId);

        // 3. 所有队友满状态时，圣光医疗枪回退锁定最近敌人
        AutoAimCandidateFilter.Collect(new[] { selfPlayer, fullAlly, enemy }, e => new Vector2(e.PosX, e.PosY), candidates, localWeaponId: 21u, localPlayerEntityId: 1u);
        var fallbackResult = AutoAimSelector.Select(Vector2.Zero, candidates, Vector2.Zero, 0f, maxRange: 10f);
        Assert.Equal(AutoAimTargetKind.Enemy, fallbackResult.TargetKind);
        Assert.Equal(10u, fallbackResult.TargetEntityId);
    }

    [Fact]
    public void ElementStaff_LoadsTriElementMaskAndFormatsTagWithoutBreakingSingleElements()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        var staff = GameCatalog.GetWeapon(9u);
        Assert.Equal(7, staff.ElementType);
        Assert.Equal("火/冰/雷", GameCatalog.FormatElementTag(7));
        Assert.Contains("火/冰/雷", staff.StatsSummary);

        Assert.Equal("灼烧", GameCatalog.FormatElementTag((int)ElementStatusFlag.ElementStatusBurn));
        Assert.Equal("冰冻", GameCatalog.FormatElementTag((int)ElementStatusFlag.ElementStatusFreeze));
        Assert.Equal("感电", GameCatalog.FormatElementTag((int)ElementStatusFlag.ElementStatusShock));
        Assert.Equal("中毒", GameCatalog.FormatElementTag((int)ElementStatusFlag.ElementStatusPoison));
    }

    [Fact]
    public void BattleProjectileView_ResolvesDistinctElementPalettes()
    {
        Assert.True(BattleProjectileView.TryResolveElementPalette((uint)ElementStatusFlag.ElementStatusBurn, out var burnCore, out var burnGlow));
        Assert.True(BattleProjectileView.TryResolveElementPalette((uint)ElementStatusFlag.ElementStatusFreeze, out var freezeCore, out var freezeGlow));
        Assert.True(BattleProjectileView.TryResolveElementPalette((uint)ElementStatusFlag.ElementStatusShock, out var shockCore, out var shockGlow));
        Assert.True(BattleProjectileView.TryResolveElementPalette((uint)ElementStatusFlag.ElementStatusPoison, out var poisonCore, out var poisonGlow));
        Assert.False(BattleProjectileView.TryResolveElementPalette(0u, out _, out _));

        Assert.NotEqual(burnGlow, freezeGlow);
        Assert.NotEqual(freezeGlow, shockGlow);
        Assert.NotEqual(shockGlow, poisonGlow);
        Assert.NotEqual(burnCore, freezeCore);
        Assert.NotEqual(freezeCore, shockCore);
        Assert.NotEqual(shockCore, poisonCore);
    }

    [Fact]
    public void ComboEventVfxResolver_ResolvesCrossElementReactionsWithoutDamageNumbers()
    {
        foreach (var kind in new[]
        {
            ComboEventKind.ComboElementShatter,
            ComboEventKind.ComboElementVenomBlast,
            ComboEventKind.ComboElementOverload,
        })
        {
            Assert.True(ComboEventVfxResolver.TryResolve(kind, out var info));
            Assert.False(string.IsNullOrWhiteSpace(info.BannerText));
            Assert.False(info.ShowTopBanner);
            foreach (var ch in info.BannerText)
                Assert.False(char.IsDigit(ch), $"Reaction banner must not contain digits: {info.BannerText}");
        }
    }

    [Fact]
    public void ProtoV21_DamageEventFeedbackFlags_RoundTrip()
    {
        Assert.Equal(21u, NetworkClient.ProtoVersion);

        var flags = (uint)(DamageFeedbackFlag.DamageFeedbackDotBurn | DamageFeedbackFlag.DamageFeedbackVulnerableAmp);
        var ev = new DamageEvent
        {
            AttackerId = 1,
            TargetId = 2,
            PosX = 5.5f,
            PosY = 7.25f,
            NewHp = 80,
            Damage = 12,
            DamageFlags = flags,
        };
        var decoded = Assert.IsType<DamageEvent>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgDamageEvent, ev))));
        Assert.Equal(flags, decoded.DamageFlags);
    }

    [Fact]
    public void DamageFeedbackResolver_DistinguishesDoTReactionAndVulnerableHits()
    {
        var burnDot = DamageFeedbackResolver.Resolve((uint)DamageFeedbackFlag.DamageFeedbackDotBurn, false, false);
        Assert.Equal(DamageFeedbackKind.BurnDoT, burnDot.Kind);
        Assert.False(burnDot.TriggerCameraTrauma);
        Assert.False(burnDot.TriggerFullHitFlash);
        Assert.False(burnDot.PlayHitSound);

        var poisonDot = DamageFeedbackResolver.Resolve((uint)DamageFeedbackFlag.DamageFeedbackDotPoison, false, false);
        Assert.Equal(DamageFeedbackKind.PoisonDoT, poisonDot.Kind);
        Assert.False(poisonDot.TriggerCameraTrauma);
        Assert.False(poisonDot.TriggerFullHitFlash);
        Assert.False(poisonDot.PlayHitSound);

        var blast = DamageFeedbackResolver.Resolve((uint)DamageFeedbackFlag.DamageFeedbackReactionBlast, false, false);
        Assert.Equal(DamageFeedbackKind.ReactionBlast, blast.Kind);
        Assert.False(blast.TriggerCameraTrauma);
        Assert.True(blast.TriggerFullHitFlash);
        Assert.False(blast.PlayHitSound);

        var vuln = DamageFeedbackResolver.Resolve((uint)DamageFeedbackFlag.DamageFeedbackVulnerableAmp, false, false);
        Assert.Equal(DamageFeedbackKind.VulnerableDirectHit, vuln.Kind);
        Assert.True(vuln.TriggerCameraTrauma);
        Assert.True(vuln.TriggerFullHitFlash);
        Assert.True(vuln.PlayHitSound);
        Assert.True(vuln.SmokeScaleMultiplier > 1.0f);

        var normal = DamageFeedbackResolver.Resolve(0u, false, false);
        Assert.Equal(DamageFeedbackKind.DirectHit, normal.Kind);
        Assert.True(normal.TriggerCameraTrauma);
        Assert.True(normal.TriggerFullHitFlash);
        Assert.True(normal.PlayHitSound);
    }

    [Fact]
    public void EnemyElementBadgeResolver_TracksElementBadgesAndReactionPriming()
    {
        Assert.Empty(EnemyElementBadgeResolver.ResolveBadges(0u));
        Assert.Empty(EnemyElementBadgeResolver.ResolveBadges((uint)ElementStatusFlag.ElementStatusStun));
        Assert.False(EnemyElementBadgeResolver.IsReactionPrimed((uint)ElementStatusFlag.ElementStatusBurn));

        var burnAndFreeze = (uint)(ElementStatusFlag.ElementStatusBurn | ElementStatusFlag.ElementStatusFreeze | ElementStatusFlag.ElementStatusStun);
        var badges = EnemyElementBadgeResolver.ResolveBadges(burnAndFreeze);
        Assert.Equal(new[] { EnemyElementBadgeKind.Burn, EnemyElementBadgeKind.Freeze }, badges);
        Assert.True(EnemyElementBadgeResolver.IsReactionPrimed(burnAndFreeze));

        Assert.True(EnemyElementBadgeResolver.IsReactionPrimed((uint)(ElementStatusFlag.ElementStatusPoison | ElementStatusFlag.ElementStatusBurn)));
        Assert.True(EnemyElementBadgeResolver.IsReactionPrimed((uint)(ElementStatusFlag.ElementStatusBurn | ElementStatusFlag.ElementStatusShock)));
        Assert.True(EnemyElementBadgeResolver.IsReactionPrimed((uint)(ElementStatusFlag.ElementStatusFreeze | ElementStatusFlag.ElementStatusShock)));
        Assert.False(EnemyElementBadgeResolver.IsReactionPrimed((uint)(ElementStatusFlag.ElementStatusFreeze | ElementStatusFlag.ElementStatusPoison)));
    }

    [Fact]
    public void BattleFieldView_ConversionShield50PercentThresholdAndTacticalTags()
    {
        Assert.False(BattleFieldView.IsConversionShieldThunderReady(0.49f, 1u));
        Assert.True(BattleFieldView.IsConversionShieldThunderReady(0.50f, 1u));
        Assert.True(BattleFieldView.IsConversionShieldThunderReady(0.10f, 2u));

        Assert.Equal("穿弹附火", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldFlameBanner, 0f, 1u));
        Assert.Equal("射入分裂", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldArcanePrism, 0f, 1u));
        Assert.Equal("火奥分裂!", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldArcanePrism, 0f, 2u));
        Assert.Equal("挡弹充能", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldConversionShield, 0.25f, 1u));
        Assert.Equal("穿盾附雷!", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldConversionShield, 0.50f, 1u));
        Assert.Equal("入阵回盾", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldResonanceAura, 0f, 1u));
        Assert.Equal("共鸣回蓝!", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldResonanceAura, 0f, 2u));
        Assert.Equal("净化圣阵!", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldResonanceAura, 0f, 3u));
        Assert.Equal("近身加速", BattleFieldView.ResolveTacticalHintTag(FieldKind.FieldShadowClone, 0f, 1u));
    }

    [Fact]
    public void GameCatalog_FormatElementSynergyHint_ReturnsActionableHints()
    {
        Assert.Equal("", GameCatalog.FormatElementSynergyHint(0));
        Assert.Contains("三色轮射", GameCatalog.FormatElementSynergyHint(7));
        Assert.Contains("碎冰", GameCatalog.FormatElementSynergyHint((int)ElementStatusFlag.ElementStatusFreeze));
        Assert.Contains("剧毒爆燃", GameCatalog.FormatElementSynergyHint((int)ElementStatusFlag.ElementStatusPoison));
        Assert.Contains("雷火过载", GameCatalog.FormatElementSynergyHint((int)ElementStatusFlag.ElementStatusShock));
        Assert.Contains("火+冰", GameCatalog.FormatElementSynergyHint((int)ElementStatusFlag.ElementStatusBurn));
    }
}
