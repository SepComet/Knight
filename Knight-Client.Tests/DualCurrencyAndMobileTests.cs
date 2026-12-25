#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.DevAgent;
using SepCore.Gameplay.Player;
using SepCore.Runtime.Network;
using SepCore.UI.Battle;
using SepCore.UI.Results;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class DualCurrencyAndMobileTests
{
    [Fact]
    public void ProtoVersion13_DualCurrencyAndMobileFields_RoundTrip()
    {
        Assert.Equal(18u, NetworkClient.ProtoVersion);
        Assert.Equal(6, (int)EntityType.EntityDestructible);
        Assert.Equal(7, (int)EntityType.EntityShopStand);
        Assert.Equal(8, (int)InputButtons.BtnSwapWeapon);

        var snapshot = new Snapshot
        {
            Tick = 200,
            Entities =
            {
                new EntityState
                {
                    EntityId = 1,
                    Type = EntityType.EntityPlayer,
                    ConfigId = 1,
                    WeaponId = 2,
                    SecondaryWeaponId = 5,
                    Gold = 85,
                    Hp = 100,
                    MaxHp = 120,
                    Shield = 40,
                    MaxShield = 60,
                    Energy = 120,
                    MaxEnergy = 180,
                },
                new EntityState
                {
                    EntityId = 50,
                    Type = EntityType.EntityShopStand,
                    ShopPrice = 35,
                    ShopItemConfigId = 102,
                },
                new EntityState
                {
                    EntityId = 60,
                    Type = EntityType.EntityDestructible,
                    ConfigId = GameCatalog.DestructibleConfigGoldOre,
                    Hp = 80,
                    MaxHp = 80,
                }
            }
        };

        var snapDecoded = Assert.IsType<Snapshot>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgSnapshot, snapshot))));
        Assert.Equal(3, snapDecoded.Entities.Count);
        Assert.Equal(85u, snapDecoded.Entities[0].Gold);
        Assert.Equal(5u, snapDecoded.Entities[0].SecondaryWeaponId);
        Assert.Equal(EntityType.EntityShopStand, snapDecoded.Entities[1].Type);
        Assert.Equal(35u, snapDecoded.Entities[1].ShopPrice);
        Assert.Equal(102u, snapDecoded.Entities[1].ShopItemConfigId);
        Assert.Equal(EntityType.EntityDestructible, snapDecoded.Entities[2].Type);

        var picked = new ItemPicked
        {
            ItemEntityId = 77,
            Uid = 1001,
            ItemConfigId = GameCatalog.PickupConfigLargeGold,
            GoldGained = 15,
            RestoredEnergy = 0,
        };
        var pickedDecoded = Assert.IsType<ItemPicked>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgItemPicked, picked))));
        Assert.Equal(15u, pickedDecoded.GoldGained);

        var result = new GameResult
        {
            MatchId = 555,
            Outcome = GameOutcome.OutcomeVictory,
            DurationSec = 180,
            Results =
            {
                new SepCore.Definition.PlayerResult
                {
                    Uid = 1001,
                    Kills = 18,
                    DamageDealt = 2400,
                    DamageTaken = 90,
                    Alive = true,
                    CoinsEarned = 265,
                    CoinsProgress = 140,
                    CoinsKills = 75,
                    CoinsGoldConvert = 30,
                    CoinsBonus = 20,
                    GoldRemaining = 60,
                }
            }
        };
        var resultDecoded = Assert.IsType<GameResult>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgGameResult, result))));
        var pr = Assert.Single(resultDecoded.Results);
        Assert.Equal(265u, pr.CoinsEarned);
        Assert.Equal(140u, pr.CoinsProgress);
        Assert.Equal(75u, pr.CoinsKills);
        Assert.Equal(30u, pr.CoinsGoldConvert);
        Assert.Equal(20u, pr.CoinsBonus);
        Assert.Equal(60u, pr.GoldRemaining);
    }

    [Fact]
    public void AutoAimSelector_PrioritizesNearestEnemyOverCloserOre()
    {
        var origin = new Vector2(10f, 10f);
        var candidates = new[]
        {
            new AutoAimCandidate(10, AutoAimTargetKind.Destructible, new Vector2(12f, 10f), Alive: true), // dist 2
            new AutoAimCandidate(20, AutoAimTargetKind.Enemy, new Vector2(10f, 18f), Alive: true),        // dist 8 (south/+Y)
            new AutoAimCandidate(21, AutoAimTargetKind.Enemy, new Vector2(15f, 10f), Alive: true),        // dist 5 (east/+X)
            new AutoAimCandidate(22, AutoAimTargetKind.Enemy, new Vector2(11f, 10f), Alive: false),       // dead -> ignored
        };

        var result = AutoAimSelector.Select(origin, candidates, movement: new Vector2(-1f, 0f), currentFacingRadians: MathF.PI, maxRange: 16f);

        Assert.True(result.HasTarget);
        Assert.Equal(21u, result.TargetEntityId);
        Assert.Equal(AutoAimTargetKind.Enemy, result.TargetKind);
        Assert.Equal("enemy", result.TargetKindName);
        Assert.Equal(0f, result.AimRadians, precision: 4);
    }

    [Fact]
    public void AutoAimSelector_LocksNearestDestructibleWhenNoAliveEnemyInRange()
    {
        var origin = new Vector2(5f, 5f);
        var candidates = new[]
        {
            new AutoAimCandidate(1, AutoAimTargetKind.Enemy, new Vector2(50f, 5f), Alive: true),          // out of range
            new AutoAimCandidate(2, AutoAimTargetKind.Destructible, new Vector2(5f, 15f), Alive: true),   // dist 10
            new AutoAimCandidate(3, AutoAimTargetKind.Destructible, new Vector2(5f, 9f), Alive: true),    // dist 4 (+Y => pi/2)
        };

        var result = AutoAimSelector.Select(origin, candidates, movement: new Vector2(-1f, 0f), currentFacingRadians: 0f, maxRange: 16f);

        Assert.True(result.HasTarget);
        Assert.Equal(3u, result.TargetEntityId);
        Assert.Equal(AutoAimTargetKind.Destructible, result.TargetKind);
        Assert.Equal("destructible", result.TargetKindName);
        Assert.Equal(MathF.PI * 0.5f, result.AimRadians, precision: 4);
    }

    [Fact]
    public void AutoAimSelector_FallsBackToJoystickDirectionThenCurrentFacing()
    {
        var origin = new Vector2(0f, 0f);
        var outOfRange = new[]
        {
            new AutoAimCandidate(9, AutoAimTargetKind.Destructible, new Vector2(20f, 0f), Alive: true),
        };

        // Joystick moving up (-Y => -pi/2)
        var moveResult = AutoAimSelector.Select(origin, outOfRange, movement: new Vector2(0f, -0.8f), currentFacingRadians: 1.1f, maxRange: 16f);
        Assert.False(moveResult.HasTarget);
        Assert.Equal(0u, moveResult.TargetEntityId);
        Assert.Equal(AutoAimTargetKind.None, moveResult.TargetKind);
        Assert.Equal("none", moveResult.TargetKindName);
        Assert.Equal(-MathF.PI * 0.5f, moveResult.AimRadians, precision: 4);

        // Stationary (within deadzone) -> preserves current facing
        var idleResult = AutoAimSelector.Select(origin, outOfRange, movement: new Vector2(0.05f, 0.05f), currentFacingRadians: 1.25f, maxRange: 16f);
        Assert.False(idleResult.HasTarget);
        Assert.Equal(1.25f, idleResult.AimRadians, precision: 4);

        // Non-finite current facing safely defaults to 0
        var nanResult = AutoAimSelector.Select(origin, Array.Empty<AutoAimCandidate>(), movement: Vector2.Zero, currentFacingRadians: float.NaN, maxRange: 16f);
        Assert.Equal(0f, nanResult.AimRadians, precision: 4);
    }

    [Fact]
    public void PrimaryActionState_SupportsAttackPickupAndBuyTransitionsCleanly()
    {
        var state = new PrimaryActionState();

        Assert.Equal(PrimaryInteractKind.None, state.GetEffectiveInteractKind(PrimaryInteractKind.None));
        Assert.Equal(PrimaryInteractKind.Pickup, state.GetEffectiveInteractKind(PrimaryInteractKind.Pickup));
        Assert.Equal(PrimaryInteractKind.Buy, state.GetEffectiveInteractKind(PrimaryInteractKind.Buy));

        // Tap while near ShopStand (Buy) triggers single interaction and never enters attack state
        state.SetHeld(true, PrimaryInteractKind.Buy);
        Assert.False(state.AttackHeld);
        Assert.Equal(PrimaryInteractKind.Buy, state.GetEffectiveInteractKind(PrimaryInteractKind.None));
        Assert.True(state.IsInteractionMode(PrimaryInteractKind.None));
        Assert.True(state.ConsumeInteraction());
        Assert.False(state.ConsumeInteraction());

        // Release resets cleanly; pressing again with None immediately attacks
        state.SetHeld(false, PrimaryInteractKind.None);
        Assert.False(state.AttackHeld);
        Assert.Equal(PrimaryInteractKind.None, state.GetEffectiveInteractKind(PrimaryInteractKind.None));

        state.SetHeld(true, PrimaryInteractKind.None);
        Assert.True(state.AttackHeld);
        Assert.Equal(PrimaryInteractKind.None, state.GetEffectiveInteractKind(PrimaryInteractKind.Buy));
        Assert.False(state.ConsumeInteraction());

        // Release and tap near Pickup
        state.SetHeld(false, PrimaryInteractKind.Pickup);
        state.SetHeld(true, PrimaryInteractKind.Pickup);
        Assert.False(state.AttackHeld);
        Assert.Equal(PrimaryInteractKind.Pickup, state.GetEffectiveInteractKind(PrimaryInteractKind.Pickup));
        Assert.True(state.ConsumeInteraction());
    }

    [Fact]
    public void GroundPromptFormatter_FormatsManualPickupsAndShopStands_AndExcludesAutoMagnetResources()
    {
        // Auto-magnet resources (11 small gold, 12 large gold, 13 energy orb) must NEVER trigger prompt or manual pickup
        foreach (var autoId in new[] { GameCatalog.PickupConfigSmallGold, GameCatalog.PickupConfigLargeGold, GameCatalog.PickupConfigEnergyOrb })
        {
            Assert.True(GameCatalog.IsAutoMagnetResourcePickup(autoId));
            var drop = new EntityState { EntityId = 100 + autoId, Type = EntityType.EntityPickup, ConfigId = autoId };
            Assert.False(GroundPromptFormatter.TryFormat(drop, out _));
        }

        // Small health potion (1)
        var potion = new EntityState { EntityId = 10, Type = EntityType.EntityPickup, ConfigId = GameCatalog.PickupConfigSmallHealth };
        Assert.True(GroundPromptFormatter.TryFormat(potion, out var potionPrompt));
        Assert.Equal(PrimaryInteractKind.Pickup, potionPrompt.InteractKind);
        Assert.Equal("小生命药水", potionPrompt.Title);
        Assert.Contains("+30 HP", potionPrompt.Detail);

        // Restore potion (5)
        var restore = new EntityState { EntityId = 11, Type = EntityType.EntityPickup, ConfigId = GameCatalog.PickupConfigRestorePotion };
        Assert.True(GroundPromptFormatter.TryFormat(restore, out var restorePrompt));
        Assert.Equal(PrimaryInteractKind.Pickup, restorePrompt.InteractKind);
        Assert.Equal("复原药水", restorePrompt.Title);
        Assert.Equal("恢复 +40 HP · +80 能量", restorePrompt.Detail);
        Assert.Equal("c084fc", restorePrompt.AccentColorHex);

        // Weapon box: Shotgun (102)
        var weaponBox = new EntityState { EntityId = 12, Type = EntityType.EntityPickup, ConfigId = 102 };
        Assert.True(GroundPromptFormatter.TryFormat(weaponBox, out var wpPrompt));
        Assert.Equal(PrimaryInteractKind.Pickup, wpPrompt.InteractKind);
        Assert.Equal("武器箱 · 战术霰弹枪", wpPrompt.Title);
        Assert.Contains("11×5", wpPrompt.Detail);
        Assert.Contains("耗蓝 3", wpPrompt.Detail);

        // Shop stand (weapon)
        var shopStand = new EntityState
        {
            EntityId = 20,
            Type = EntityType.EntityShopStand,
            ShopItemConfigId = 102,
            ShopPrice = 50,
        };
        Assert.True(GroundPromptFormatter.TryFormat(shopStand, out var shopPrompt));
        Assert.Equal(PrimaryInteractKind.Buy, shopPrompt.InteractKind);
        Assert.Equal("战术霰弹枪", shopPrompt.Title);
        Assert.Contains("50 金币", shopPrompt.Detail);
        Assert.Contains("11×5", shopPrompt.Detail);
        Assert.Equal(50u, shopPrompt.Price);

        // Sold-out shop stand (ShopItemConfigId == 0) returns false
        var soldOut = new EntityState { EntityId = 21, Type = EntityType.EntityShopStand, ShopItemConfigId = 0, ShopPrice = 50 };
        Assert.False(GroundPromptFormatter.TryFormat(soldOut, out _));

        // Enemy & Destructible never produce ground interact bubble
        Assert.False(GroundPromptFormatter.TryFormat(new EntityState { EntityId = 30, Type = EntityType.EntityEnemy, Hp = 50 }, out _));
        Assert.False(GroundPromptFormatter.TryFormat(new EntityState { EntityId = 31, Type = EntityType.EntityDestructible, ConfigId = 201, Hp = 80 }, out _));
    }

    [Fact]
    public void GameHudModel_SyncsGoldAndSkillCooldownRatio()
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        var playerEntity = new EntityState
        {
            EntityId = 1,
            Type = EntityType.EntityPlayer,
            ConfigId = 1,
            WeaponId = 1,
            Hp = 110,
            MaxHp = 120,
            Shield = 50,
            MaxShield = 60,
            Energy = 160,
            MaxEnergy = 180,
            Gold = 45,
        };

        var hud = GameHudModel.FromEntityState(playerEntity, majorStage: 1, minorStage: 2);
        Assert.Equal(45u, hud.Gold);
        Assert.Equal("金币 45 G", hud.GoldText);

        var readySkill = new SkillHudModel("冲刺斩", 0f, 5f, 0u);
        Assert.True(readySkill.IsReady);
        Assert.Equal(0f, readySkill.CooldownRatio, precision: 4);

        var coolingSkill = new SkillHudModel("冲刺斩", 2.5f, 5f, 0u);
        Assert.False(coolingSkill.IsReady);
        Assert.Equal(0.5f, coolingSkill.CooldownRatio, precision: 4);
        Assert.Equal("2.5s", coolingSkill.StatusText);
    }

    [Fact]
    public void GameResultModel_FormatsFourItemCoinsBreakdownAndRollAnimation()
    {
        var model = new GameResultModel();
        var breakdown = new CoinsBreakdown(
            Progress: 160,
            Kills: 120,
            GoldConvert: 20,
            Bonus: 20,
            GoldRemaining: 40,
            Total: 320);

        model.SetMatchSummary(matchId: 101, isVictory: true, durationSec: 185, localCoinsEarned: 320, localCoinsBreakdown: breakdown);

        Assert.Equal(320u, model.LocalCoinsEarned);
        Assert.Equal("进度基础奖  +160", model.LocalCoinsBreakdown.ProgressLine);
        Assert.Equal("击杀奖励  +120", model.LocalCoinsBreakdown.KillsLine);
        Assert.Equal("金币折算 (剩 40 G)  +20", model.LocalCoinsBreakdown.GoldConvertLine);
        Assert.Equal("表现加成  +20", model.LocalCoinsBreakdown.BonusLine);
        Assert.Equal("+320 蓝币", model.LocalCoinsBreakdown.TotalLine);

        // Roll animation boundaries & monotonic progression
        Assert.Equal(0u, GameResultModel.EvaluateRollValue(320, 0f));
        Assert.Equal(0u, GameResultModel.EvaluateRollValue(320, -0.2f));
        var mid = GameResultModel.EvaluateRollValue(320, 0.35f, 0.7f);
        Assert.InRange(mid, 1u, 319u);
        Assert.Equal(320u, GameResultModel.EvaluateRollValue(320, 0.7f, 0.7f));
        Assert.Equal(320u, GameResultModel.EvaluateRollValue(320, 2.0f, 0.7f));
        Assert.Equal(0u, GameResultModel.EvaluateRollValue(0, 0.35f, 0.7f));
        Assert.Equal(0u, GameResultModel.EvaluateRollValue(320, float.NaN, 0.7f));
    }

    [Fact]
    public void PlayerInputBuffer_AndSyntheticOverride_ConsumeSwitchWeaponEdgeOnce()
    {
        var buffer = new PlayerInputBuffer();
        buffer.RequestSwitchWeapon();

        var first = buffer.Consume(0.25f, canAttack: true);
        var second = buffer.Consume(0.25f, canAttack: true);
        Assert.True(first.SwitchWeaponPressed);
        Assert.False(second.SwitchWeaponPressed);

        // Reset clears pending switch weapon
        buffer.RequestSwitchWeapon();
        buffer.Reset();
        var afterReset = buffer.Consume(0f, canAttack: true);
        Assert.False(afterReset.SwitchWeaponPressed);

        // Synthetic override edge trigger + mid-override RequestSwitchWeapon()
        var synthetic = new SyntheticInputOverride();
        synthetic.Set(Vector2.Right, aimRadians: 0f, attackHeld: false, interact: false, durationSeconds: 2.0, skill: false, switchWeapon: true);
        Assert.True(synthetic.TrySample(0f, out var s1));
        Assert.True(s1.SwitchWeaponPressed);
        Assert.True(synthetic.TrySample(0f, out var s2));
        Assert.False(s2.SwitchWeaponPressed);

        synthetic.RequestSwitchWeapon();
        Assert.True(synthetic.TrySample(0f, out var s3));
        Assert.True(s3.SwitchWeaponPressed);
        Assert.True(synthetic.TrySample(0f, out var s4));
        Assert.False(s4.SwitchWeaponPressed);
    }

    [Fact]
    public void DevAgentConfig_ParsesTouchUiFlag()
    {
        Assert.False(DevAgentConfig.HasTouchUiFlag(null));
        Assert.False(DevAgentConfig.HasTouchUiFlag(Array.Empty<string>()));
        Assert.False(DevAgentConfig.HasTouchUiFlag(new[] { "--dev-agent-port=19100" }));
        Assert.True(DevAgentConfig.HasTouchUiFlag(new[] { "--touch-ui" }));
        Assert.True(DevAgentConfig.HasTouchUiFlag(new[] { "--dev-agent-port=19100", "--touch-ui=true" }));

        var cfg = DevAgentConfig.Parse(new[] { "--dev-agent-port=19100", "--instance-id=p1", "--touch-ui" });
        Assert.True(cfg.IsEnabled);
        Assert.True(cfg.TouchUi);
    }

    private sealed class FakeTouchView
    {
        public bool Disposed { get; set; }
        public int PushCount { get; private set; }
        public int UnsubscribeCount { get; private set; }

        public void PushUpdate()
        {
            if (Disposed)
                throw new ObjectDisposedException(nameof(FakeTouchView));
            PushCount++;
        }

        public void Unsubscribe()
        {
            if (Disposed)
                throw new ObjectDisposedException(nameof(FakeTouchView));
            UnsubscribeCount++;
        }
    }

    [Fact]
    public void TouchBindingGuard_AutoUnbindsDisposedViewAndSuppressesDisabledFramePushes()
    {
        var guard = new TouchBindingGuard<FakeTouchView>(v => !v.Disposed);
        var view = new FakeTouchView();
        var invalidatedCount = 0;

        guard.Bind(view);
        Assert.True(guard.HasBinding);

        // Input enabled + alive view -> pushes cleanly
        Assert.True(guard.TryPushFrameUpdate(inputEnabled: true, v => v.PushUpdate(), () => invalidatedCount++));
        Assert.Equal(1, view.PushCount);
        Assert.Equal(0, invalidatedCount);

        // Input disabled (e.g. SetEnabled(false) on match end) -> does NOT push frame update
        Assert.False(guard.TryPushFrameUpdate(inputEnabled: false, v => v.PushUpdate(), () => invalidatedCount++));
        Assert.Equal(1, view.PushCount);
        Assert.True(guard.HasBinding);

        // View disposed (e.g. RoundSettlementForm closes Input group) -> auto-unbinds, never throws ObjectDisposedException
        view.Disposed = true;
        Assert.False(guard.TryPushFrameUpdate(inputEnabled: true, v => v.PushUpdate(), () => invalidatedCount++));
        Assert.False(guard.HasBinding);
        Assert.Equal(1, view.PushCount);
        Assert.Equal(1, invalidatedCount);

        // Subsequent frames stay completely silent without repeating invalidation
        Assert.False(guard.TryPushFrameUpdate(inputEnabled: true, v => v.PushUpdate(), () => invalidatedCount++));
        Assert.Equal(1, invalidatedCount);
    }

    [Fact]
    public void TouchBindingGuard_UnbindSkipsEventUnsubscribeWhenAlreadyDisposed()
    {
        var guard = new TouchBindingGuard<FakeTouchView>(v => !v.Disposed);

        // Alive view unbind calls unsubscribe
        var aliveView = new FakeTouchView();
        guard.Bind(aliveView);
        Assert.True(guard.Unbind(v => v.Unsubscribe()));
        Assert.Equal(1, aliveView.UnsubscribeCount);
        Assert.False(guard.HasBinding);

        // Disposed view unbind clears binding without touching disposed object
        var disposedView = new FakeTouchView();
        guard.Bind(disposedView);
        disposedView.Disposed = true;
        Assert.True(guard.Unbind(v => v.Unsubscribe()));
        Assert.Equal(0, disposedView.UnsubscribeCount);
        Assert.False(guard.HasBinding);

        // Idempotent second unbind
        Assert.False(guard.Unbind(v => v.Unsubscribe()));
    }

    [Fact]
    public void TouchInputDeduplicator_BlocksEmulatedMouseOnTouchControls_AndAllowsRealMouseAndProgrammaticPress()
    {
        Assert.Equal(InputEvent.DeviceIdEmulation, TouchInputDeduplicator.EmulatedMouseDeviceId);
        Assert.True(TouchInputDeduplicator.IsEmulatedMouse(-1));
        Assert.False(TouchInputDeduplicator.IsEmulatedMouse(0));

        // Emulated mouse (device == -1) over touch controls MUST be blocked; outside touch controls (e.g. HUD) passes
        Assert.True(TouchInputDeduplicator.ShouldBlockMouseButton(deviceId: -1, isOverTouchControl: true));
        Assert.False(TouchInputDeduplicator.ShouldBlockMouseButton(deviceId: -1, isOverTouchControl: false));

        // Real desktop mouse (device >= 0) ALWAYS passes even over touch controls
        Assert.False(TouchInputDeduplicator.ShouldBlockMouseButton(deviceId: 0, isOverTouchControl: true));
        Assert.False(TouchInputDeduplicator.ShouldBlockMouseButton(deviceId: 2, isOverTouchControl: true));

        var dedup = new TouchInputDeduplicator(suppressWindowMs: 120);

        // Fresh state: DevAgent programmatic EmitSignal(Pressed) and desktop mouse clicks are accepted
        Assert.True(dedup.ShouldAcceptButtonPressed(TouchControlAction.SwitchWeapon, nowMs: 1000));
        Assert.True(dedup.ShouldAcceptButtonPressed(TouchControlAction.Skill, nowMs: 1000));

        // Android touch press on SwitchWeapon suppresses synthetic Button.Pressed during hold & right after release
        dedup.RecordTouchPress(touchIndex: 0, TouchControlAction.SwitchWeapon, nowMs: 2000);
        Assert.True(dedup.IsActionTouched(TouchControlAction.SwitchWeapon));
        Assert.False(dedup.ShouldAcceptButtonPressed(TouchControlAction.SwitchWeapon, nowMs: 2050));
        // Other buttons remain unaffected
        Assert.True(dedup.ShouldAcceptButtonPressed(TouchControlAction.Skill, nowMs: 2050));

        // Touch release at 2100ms keeps short dedupe window against late synthetic Pressed
        Assert.True(dedup.RecordTouchRelease(touchIndex: 0, nowMs: 2100, out var released));
        Assert.Equal(TouchControlAction.SwitchWeapon, released);
        Assert.False(dedup.IsActionTouched(TouchControlAction.SwitchWeapon));
        Assert.False(dedup.ShouldAcceptButtonPressed(TouchControlAction.SwitchWeapon, nowMs: 2150));
        Assert.False(dedup.ShouldAcceptButtonPressed(TouchControlAction.SwitchWeapon, nowMs: 2220));
        // Window expires cleanly
        Assert.True(dedup.ShouldAcceptButtonPressed(TouchControlAction.SwitchWeapon, nowMs: 2221));

        // Real mouse press immediately clears touch suppression even inside the window
        dedup.RecordTouchPress(touchIndex: 1, TouchControlAction.Skill, nowMs: 3000);
        Assert.True(dedup.RecordTouchRelease(touchIndex: 1, nowMs: 3020, out _));
        Assert.False(dedup.ShouldAcceptButtonPressed(TouchControlAction.Skill, nowMs: 3040));
        dedup.RecordRealMousePress(TouchControlAction.Skill);
        Assert.True(dedup.ShouldAcceptButtonPressed(TouchControlAction.Skill, nowMs: 3040));

        // Reset clears active touches and timestamps
        dedup.RecordTouchPress(touchIndex: 2, TouchControlAction.Attack, nowMs: 4000);
        dedup.Reset();
        Assert.False(dedup.IsActionTouched(TouchControlAction.Attack));
        Assert.True(dedup.ShouldAcceptButtonPressed(TouchControlAction.Attack, nowMs: 4010));
    }

    [Fact]
    public void PickupPopupResolver_SuppressesZeroDeltaResourcePickups_AndResolvesDualRestorePopups()
    {
        // Zero-delta 5 potions (1..5), small gold (11), large gold (12), energy orb (13) must emit NO popup
        foreach (var suppressedId in new[]
        {
            GameCatalog.PickupConfigSmallHealth,
            GameCatalog.PickupConfigLargeHealth,
            GameCatalog.PickupConfigSmallEnergy,
            GameCatalog.PickupConfigLargeEnergy,
            GameCatalog.PickupConfigRestorePotion,
            GameCatalog.PickupConfigSmallGold,
            GameCatalog.PickupConfigLargeGold,
            GameCatalog.PickupConfigEnergyOrb,
            0u,
            21u,
            22u,
            99u,
            102u,
        })
        {
            var entries = PickupPopupResolver.Resolve(
                healedHp: 0,
                itemConfigId: suppressedId,
                newWeaponId: 0,
                restoredEnergy: 0,
                goldGained: 0);
            Assert.Empty(entries);
        }

        // Restore potion (5) emits dual stacked popups: Heal (+40 HP green) then Energy (+80 能量 blue)
        var dualEntries = PickupPopupResolver.Resolve(
            healedHp: 40,
            itemConfigId: GameCatalog.PickupConfigRestorePotion,
            restoredEnergy: 80);
        Assert.Equal(2, dualEntries.Count);
        Assert.Equal(PickupPopupKind.Heal, dualEntries[0].Kind);
        Assert.Equal("+40 HP", dualEntries[0].Text);
        Assert.Equal("4ade80", dualEntries[0].ColorHex);
        Assert.Equal(PickupPopupKind.Energy, dualEntries[1].Kind);
        Assert.Equal("+80 能量", dualEntries[1].Text);
        Assert.Equal("38bdf8", dualEntries[1].ColorHex);

        // Non-zero resource/weapon deltas emit their exact popups
        var heal = Assert.Single(PickupPopupResolver.Resolve(healedHp: 30, itemConfigId: GameCatalog.PickupConfigSmallHealth));
        Assert.Equal(PickupPopupKind.Heal, heal.Kind);
        Assert.Equal("+30 HP", heal.Text);

        var energy = Assert.Single(PickupPopupResolver.Resolve(0, GameCatalog.PickupConfigEnergyOrb, restoredEnergy: 12));
        Assert.Equal(PickupPopupKind.Energy, energy.Kind);
        Assert.Equal("+12 能量", energy.Text);

        var gold = Assert.Single(PickupPopupResolver.Resolve(0, GameCatalog.PickupConfigLargeGold, goldGained: 15));
        Assert.Equal(PickupPopupKind.Gold, gold.Kind);
        Assert.Equal("+15 金币", gold.Text);

        var weapon = Assert.Single(PickupPopupResolver.Resolve(0, 102u, newWeaponId: 2u));
        Assert.Equal(PickupPopupKind.Weapon, weapon.Kind);
        Assert.Contains("战术霰弹枪", weapon.Text);
    }

    [Fact]
    public void GroundPromptTracker_ShortCircuitsIdenticalFrames_AndClearsOnLocalDeathSpectate()
    {
        var tracker = new GroundPromptTracker();
        var playerPos = new BattleVec2(5f, 5f);

        var entities = new[]
        {
            // Closer auto-magnet gold coin (dist 0.3) must NOT shadow the weapon box
            new EntityState { EntityId = 100, Type = EntityType.EntityPickup, ConfigId = GameCatalog.PickupConfigSmallGold, PosX = 5.3f, PosY = 5f },
            // Out-of-range potion (dist 3.0 > 2.2)
            new EntityState { EntityId = 101, Type = EntityType.EntityPickup, ConfigId = GameCatalog.PickupConfigHealth, PosX = 8f, PosY = 5f },
            // Valid weapon box in range (dist 1.2)
            new EntityState { EntityId = 102, Type = EntityType.EntityPickup, ConfigId = 102, PosX = 6.2f, PosY = 5f },
            // Sold-out shop stand even closer (dist 0.5) must be skipped
            new EntityState { EntityId = 103, Type = EntityType.EntityShopStand, ShopItemConfigId = 0, ShopPrice = 50, PosX = 5.5f, PosY = 5f },
        };

        // Frame 1: selects weapon box 102
        var first = tracker.Update(entities, playerPos, maxRadiusTiles: 2.2f, localAlive: true);
        Assert.True(first.Changed);
        Assert.Equal(0u, first.HideEntityId);
        Assert.True(first.ShowPrompt.HasValue);
        Assert.Equal(102u, first.ShowPrompt.Value.EntityId);
        Assert.Equal(PrimaryInteractKind.Pickup, first.InteractKind);
        Assert.Equal(102u, tracker.ActiveEntityId);

        // Frame 2: same position & same GroundPromptInfo -> dirty-check short-circuits (Changed == false)
        var second = tracker.Update(entities, playerPos, maxRadiusTiles: 2.2f, localAlive: true);
        Assert.False(second.Changed);
        Assert.Equal(0u, second.HideEntityId);
        Assert.Null(second.ShowPrompt);
        Assert.Equal(PrimaryInteractKind.Pickup, second.InteractKind);
        Assert.Equal(102u, tracker.ActiveEntityId);

        // Closer shop stand becomes available -> switches cleanly and reports old entity 102 to hide
        entities[3].ShopItemConfigId = GameCatalog.PickupConfigHealth;
        var switched = tracker.Update(entities, playerPos, maxRadiusTiles: 2.2f, localAlive: true);
        Assert.True(switched.Changed);
        Assert.Equal(102u, switched.HideEntityId);
        Assert.True(switched.ShowPrompt.HasValue);
        Assert.Equal(103u, switched.ShowPrompt.Value.EntityId);
        Assert.Equal(PrimaryInteractKind.Buy, switched.InteractKind);

        // Local player dies (enters spectate) while standing next to shop stand 103 -> clears bubble & resets interact kind
        var onDeath = tracker.Update(entities, playerPos, maxRadiusTiles: 2.2f, localAlive: false);
        Assert.True(onDeath.Changed);
        Assert.Equal(103u, onDeath.HideEntityId);
        Assert.Null(onDeath.ShowPrompt);
        Assert.Equal(PrimaryInteractKind.None, onDeath.InteractKind);
        Assert.Equal(0u, tracker.ActiveEntityId);
        Assert.Null(tracker.ActivePrompt);

        // Subsequent dead/spectate frames remain no-op (Changed == false)
        var stillDead = tracker.Update(entities, playerPos, maxRadiusTiles: 2.2f, localAlive: false);
        Assert.False(stillDead.Changed);
        Assert.Equal(0u, stillDead.HideEntityId);
        Assert.Equal(PrimaryInteractKind.None, stillDead.InteractKind);

        // Explicit Clear() after re-acquiring prompt (e.g. local player despawn / room transition)
        var reacquired = tracker.Update(entities, playerPos, maxRadiusTiles: 2.2f, localAlive: true);
        Assert.True(reacquired.Changed);
        Assert.Equal(103u, tracker.ActiveEntityId);

        var cleared = tracker.Clear();
        Assert.True(cleared.Changed);
        Assert.Equal(103u, cleared.HideEntityId);
        Assert.Null(cleared.ShowPrompt);
        Assert.Equal(PrimaryInteractKind.None, cleared.InteractKind);
        Assert.Equal(0u, tracker.ActiveEntityId);
        Assert.Null(tracker.ActivePrompt);
        Assert.False(tracker.Clear().Changed);
    }
}
