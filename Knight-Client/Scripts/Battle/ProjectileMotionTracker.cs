#nullable enable
using System;
using SepCore.Definition;

namespace SepCore.Battle;

/// <summary>
/// 弹道零延迟航迹追踪器（纯 C#，可脱离 Godot 单元测试）：
/// - 替代对子弹施加 100ms 延迟的 <see cref="RemoteEntityInterpolator"/>，消除出膛冻结与碰墙前 60~100px 提前爆炸；
/// - 维护服务端权威逻辑弹道（匀速直线推进 + 快照误差柔和收敛 + 本地墙体扫掠限位）；
/// - 维护枪口视觉收敛偏移（刚出膛时 100% 对齐角色枪口，随后平滑并回逻辑弹道，且绝不穿透墙体）；
/// - 收到 <c>DESPAWN_LIFETIME_END</c> 时沿飞行方向扫掠贴合最近墙面接触点，确保碰墙特效精确落在墙面上。
/// </summary>
public sealed class ProjectileMotionTracker
{
    /// <summary>视觉枪口偏移指数收敛速率（每秒），约 0.16s 收敛 90%。</summary>
    public const float DefaultVisualOffsetDecayRate = 14f;

    /// <summary>单次快照位置误差超过该阈值（world tiles）时直接吸附权威位置。</summary>
    public const float SnapErrorThresholdTiles = 1.5f;

    /// <summary>快照误差平滑收敛权重（用于吸收网络抖动，不引起弹道回退卡顿）。</summary>
    private const float SnapshotCorrectionBlend = 0.35f;

    /// <summary>枪口初始视觉偏移上限（world tiles），避免高延迟下子弹瞬移过远。</summary>
    public const float MaxInitialVisualOffsetTiles = 1.6f;

    /// <summary>快照方向角变化超过该阈值（度）时视为发生反弹或转向，立刻解锁并吸附权威状态。</summary>
    public const float BounceDirectionDeltaDegrees = 20f;

    /// <summary>追踪弹道判定为异常突变（如反弹/瞬移）的快照方向变化阈值（度）。</summary>
    public const float HomingHardSnapDeltaDegrees = 60f;

    /// <summary>追踪弹道朝向平滑收敛速率（每秒）。</summary>
    private const float HomingHeadingConvergenceRate = 16f;

    /// <summary>单帧内本地法线反射预测的最大连续反弹次数（防止狭窄夹角死循环）。</summary>
    private const int MaxBouncesPerAdvance = 2;

    /// <summary>反射点沿外法线退离墙面的微小余量（world tiles），避免下一段扫掠立刻重复命中同一面。</summary>
    private const float BounceSurfaceEpsilonTiles = 0.002f;

    private BattleVec2 _logicalPosition;
    private BattleVec2 _visualOffsetTiles;
    private BattleVec2 _direction;
    private BattleVec2 _lastAuthPosition;
    private BattleVec2 _lastHitNormal;
    private double _lastAuthTimestamp;
    private float _facingDegrees;
    private float _lastAuthFacingDegrees;
    private float _targetFacingDegrees;
    private float _speedTilesPerSec;
    private readonly bool _fixedSpeed;
    private bool _hasRefinedSpeed;

    public uint ConfigId { get; }
    public float WallCollisionRadius { get; }
    public bool Bounceable { get; }
    public bool Homing { get; }
    public int LocalBounceCount { get; private set; }
    public bool SmoothEnabled { get; set; }
    public bool Alive { get; private set; } = true;
    public bool HitWallLocally { get; private set; }
    public float FacingDegrees => _facingDegrees;
    public float SpeedTilesPerSec => _speedTilesPerSec;
    public BattleVec2 LogicalPosition => _logicalPosition;
    public BattleVec2 VisualOffsetTiles => _visualOffsetTiles;

    public ProjectileMotionTracker(
        uint configId,
        BattleVec2 spawnPos,
        float facingDegrees,
        double spawnTimeSeconds,
        float initialSpeedTilesPerSec,
        float wallCollisionRadius,
        BattleVec2 initialVisualOffsetTiles = default,
        bool fixedSpeed = false,
        bool smoothEnabled = true,
        bool bounceable = false,
        bool homing = false)
    {
        ConfigId = configId;
        _logicalPosition = SanitizeVec(spawnPos);
        _lastAuthPosition = _logicalPosition;
        _lastAuthTimestamp = double.IsFinite(spawnTimeSeconds) ? spawnTimeSeconds : 0.0;
        _facingDegrees = float.IsFinite(facingDegrees) ? facingDegrees : 0f;
        _lastAuthFacingDegrees = _facingDegrees;
        _targetFacingDegrees = _facingDegrees;
        _direction = DegreesToUnitVec(_facingDegrees);
        _speedTilesPerSec = float.IsFinite(initialSpeedTilesPerSec) && initialSpeedTilesPerSec > 0f
            ? initialSpeedTilesPerSec
            : 12f;
        WallCollisionRadius = MathF.Max(0f, float.IsFinite(wallCollisionRadius) ? wallCollisionRadius : 0f);
        _visualOffsetTiles = ClampOffset(SanitizeVec(initialVisualOffsetTiles), MaxInitialVisualOffsetTiles);
        _fixedSpeed = fixedSpeed;
        SmoothEnabled = smoothEnabled;
        Bounceable = bounceable;
        Homing = homing;
    }

    /// <summary>按弹道 config_id 判定是否支持墙面反弹（优先读 Luban 武器 BounceCount，回退 config_id == 7）。</summary>
    public static bool IsBounceableProjectile(uint projectileConfigId)
    {
        if (GameCatalog.IsLoaded && GameCatalog.TryGetWeaponByProjectileConfigId(projectileConfigId, out var weapon))
            return weapon.BounceCount > 0;
        return projectileConfigId == 7u;
    }

    /// <summary>按弹道 config_id 判定是否具备追踪转向属性（优先读 Luban 武器 HomingTurnRateDeg，回退 config_id == 9）。</summary>
    public static bool IsHomingProjectile(uint projectileConfigId)
    {
        if (GameCatalog.IsLoaded && GameCatalog.TryGetWeaponByProjectileConfigId(projectileConfigId, out var weapon))
            return weapon.HomingTurnRateDeg > 0f;
        return projectileConfigId == 9u;
    }

    /// <summary>按弹道 config_id 推导初始世界飞行速度（玩家武器取热更后权威值，敌方弹道取 TbProjectileConfig.Speed 并随快照自校准）。</summary>
    public static (float SpeedTilesPerSec, bool FixedSpeed) ResolveInitialSpeed(uint projectileConfigId)
    {
        if (GameCatalog.IsLoaded)
        {
            var weapons = GameCatalog.Weapons;
            for (var i = 0; i < weapons.Count; i++)
            {
                if (weapons[i].ProjectileConfigId == projectileConfigId && weapons[i].ProjectileSpeed > 0f)
                {
                    var isDynamicSpeed = weapons[i].FireMode is GameCatalog.FireModeMine
                        or GameCatalog.FireModeBoomerang
                        or GameCatalog.FireModeCharge;
                    return (weapons[i].ProjectileSpeed, !isDynamicSpeed);
                }
            }

            if (GameCatalog.TryGetProjectile(projectileConfigId, out var proj) && proj.Speed > 0f)
                return (proj.Speed, false);
        }

        return projectileConfigId switch
        {
            8u => (18.0f, true),    // Pistol
            9u => (14.0f, true),    // ElementOrb
            10u => (20.0f, true),   // GatlingTracer
            11u => (9.5f, false),   // EnemyFireball
            12u => (8.5f, false),   // BossShadowOrb
            13u => (22.0f, true),   // EnemySniperBolt
            14u => (8.5f, false),   // TurretFireball
            15u => (8.5f, false),   // PriestOrb
            16u => (9.0f, false),   // ArchmageVoidOrb
            _ => (14.0f, false),
        };
    }

    /// <summary>处理服务端 15Hz 权威快照更新：校准非定速弹道速度、检测反弹转向并柔和修正航迹漂移。</summary>
    public void PushSnapshot(
        BattleVec2 authPos,
        float facingDegrees,
        bool alive,
        double timestampSeconds,
        IBattleCollisionWorld? collision = null)
    {
        var safePos = SanitizeVec(authPos);
        var hasNewFacing = float.IsFinite(facingDegrees);
        var refFacing = Homing ? _lastAuthFacingDegrees : _facingDegrees;
        var facingDelta = hasNewFacing ? MathF.Abs(NormalizeAngleDeltaDeg(facingDegrees, refFacing)) : 0f;
        var directionFlipped = hasNewFacing && (Homing
            ? (facingDelta > HomingHardSnapDeltaDegrees || (HitWallLocally && facingDelta > BounceDirectionDeltaDegrees))
            : facingDelta > BounceDirectionDeltaDegrees);

        if (hasNewFacing)
        {
            _lastAuthFacingDegrees = facingDegrees;
            _targetFacingDegrees = facingDegrees;
            if (!Homing || !SmoothEnabled || directionFlipped)
            {
                _facingDegrees = facingDegrees;
                _direction = DegreesToUnitVec(_facingDegrees);
            }
        }
        Alive = alive;

        var dt = double.IsFinite(timestampSeconds) ? timestampSeconds - _lastAuthTimestamp : 0.0;
        if (!_fixedSpeed && !directionFlipped && (!Homing || facingDelta <= BounceDirectionDeltaDegrees) && dt > 0.015 && dt < 0.5)
        {
            var deltaX = safePos.X - _lastAuthPosition.X;
            var deltaY = safePos.Y - _lastAuthPosition.Y;
            var forwardDist = deltaX * _direction.X + deltaY * _direction.Y;
            var totalDistSq = deltaX * deltaX + deltaY * deltaY;
            if (forwardDist > 0.05f)
            {
                var measuredSpeed = (float)(forwardDist / dt);
                if (measuredSpeed is > 1f and < 60f)
                {
                    _speedTilesPerSec = _hasRefinedSpeed
                        ? _speedTilesPerSec * 0.5f + measuredSpeed * 0.5f
                        : measuredSpeed;
                    _hasRefinedSpeed = true;
                }
            }
            else if (ConfigId == 21u && totalDistSq <= 0.0004f && dt > 0.03)
            {
                // 感应毒雷落地武装后保持静止，不再按飞行初速外推抖动
                _speedTilesPerSec = 0f;
                _hasRefinedSpeed = true;
            }
        }

        _lastAuthPosition = safePos;
        if (double.IsFinite(timestampSeconds))
            _lastAuthTimestamp = timestampSeconds;

        if (!SmoothEnabled)
        {
            _logicalPosition = safePos;
            HitWallLocally = false;
            return;
        }

        // 检测新权威位置是否已沿墙面外法线脱离墙面（或反弹弹道不再触墙）
        var movedAwayFromWall = HitWallLocally && (
            ((safePos.X - _logicalPosition.X) * _lastHitNormal.X + (safePos.Y - _logicalPosition.Y) * _lastHitNormal.Y) > 0.05f
            || (Bounceable && collision != null && !BattleCollision.CircleHitsAnyWall(safePos, WallCollisionRadius, collision)));

        if (directionFlipped || movedAwayFromWall)
        {
            HitWallLocally = false;
            _logicalPosition = safePos;
            _visualOffsetTiles = new BattleVec2(0f, 0f);
            _lastHitNormal = new BattleVec2(0f, 0f);
            if (hasNewFacing)
            {
                _facingDegrees = facingDegrees;
                _targetFacingDegrees = facingDegrees;
                _direction = DegreesToUnitVec(_facingDegrees);
            }
            return;
        }

        var errX = safePos.X - _logicalPosition.X;
        var errY = safePos.Y - _logicalPosition.Y;
        var errSq = errX * errX + errY * errY;
        if (errSq >= SnapErrorThresholdTiles * SnapErrorThresholdTiles)
        {
            _logicalPosition = safePos;
            HitWallLocally = false;
            return;
        }

        // 若本地预测已在墙面停住而权威快照仍在墙前不远处，保留墙前不倒退；否则柔和向权威位置收敛。
        if (!HitWallLocally)
        {
            _logicalPosition = new BattleVec2(
                _logicalPosition.X + errX * SnapshotCorrectionBlend,
                _logicalPosition.Y + errY * SnapshotCorrectionBlend);
        }
    }

    /// <summary>每渲染帧按真实 dt 推进逻辑弹道并平滑收敛枪口视觉偏移；反弹型弹道撞墙时本地做简单法线反射预测。</summary>
    public void Advance(float dtSeconds, IBattleCollisionWorld? collision)
    {
        if (!Alive || !float.IsFinite(dtSeconds) || dtSeconds <= 0f)
            return;

        if (SmoothEnabled && !HitWallLocally)
        {
            if (Homing)
            {
                var headingErr = NormalizeAngleDeltaDeg(_targetFacingDegrees, _facingDegrees);
                if (MathF.Abs(headingErr) > 0.01f)
                {
                    var turnFactor = 1f - MathF.Exp(-HomingHeadingConvergenceRate * dtSeconds);
                    _facingDegrees += headingErr * turnFactor;
                    _direction = DegreesToUnitVec(_facingDegrees);
                }
            }

            var remaining = _speedTilesPerSec * dtSeconds;
            if (collision != null && Bounceable)
            {
                AdvanceWithBounce(remaining, collision);
            }
            else
            {
                var next = new BattleVec2(
                    _logicalPosition.X + _direction.X * remaining,
                    _logicalPosition.Y + _direction.Y * remaining);
                if (collision != null)
                {
                    var (clamped, normal, hit) = BattleCollision.SweepCircleAgainstWallsWithNormal(
                        _logicalPosition,
                        next,
                        WallCollisionRadius,
                        collision);
                    _logicalPosition = clamped;
                    if (hit)
                        _lastHitNormal = normal;
                    HitWallLocally = hit;
                }
                else
                {
                    _logicalPosition = next;
                }
            }
        }

        if (_visualOffsetTiles.X != 0f || _visualOffsetTiles.Y != 0f)
        {
            var factor = MathF.Exp(-DefaultVisualOffsetDecayRate * dtSeconds);
            var nx = _visualOffsetTiles.X * factor;
            var ny = _visualOffsetTiles.Y * factor;
            _visualOffsetTiles = (nx * nx + ny * ny) < 1e-6f
                ? new BattleVec2(0f, 0f)
                : new BattleVec2(nx, ny);
        }
    }

    private void AdvanceWithBounce(float totalDist, IBattleCollisionWorld collision)
    {
        var remaining = totalDist;
        for (var bounce = 0; bounce <= MaxBouncesPerAdvance && remaining > 1e-5f; bounce++)
        {
            var next = new BattleVec2(
                _logicalPosition.X + _direction.X * remaining,
                _logicalPosition.Y + _direction.Y * remaining);
            var (hitPos, normal, hit) = BattleCollision.SweepCircleAgainstWallsWithNormal(
                _logicalPosition,
                next,
                WallCollisionRadius,
                collision);

            if (!hit)
            {
                _logicalPosition = hitPos;
                return;
            }

            var nLenSq = normal.X * normal.X + normal.Y * normal.Y;
            if (nLenSq < 1e-6f)
            {
                _logicalPosition = hitPos;
                HitWallLocally = true;
                return;
            }

            var travelledX = hitPos.X - _logicalPosition.X;
            var travelledY = hitPos.Y - _logicalPosition.Y;
            var travelled = MathF.Sqrt(travelledX * travelledX + travelledY * travelledY);
            remaining = MathF.Max(0f, remaining - travelled);

            // 沿法线反射并归一化方向向量
            var dot = _direction.X * normal.X + _direction.Y * normal.Y;
            if (dot < 0f)
            {
                var rx = _direction.X - 2f * dot * normal.X;
                var ry = _direction.Y - 2f * dot * normal.Y;
                var rLenSq = rx * rx + ry * ry;
                if (rLenSq > 1e-6f)
                {
                    var inv = 1f / MathF.Sqrt(rLenSq);
                    _direction = new BattleVec2(rx * inv, ry * inv);
                    _facingDegrees = MathF.Atan2(_direction.Y, _direction.X) * (180f / MathF.PI);
                    _targetFacingDegrees = _facingDegrees;
                }
            }

            _lastHitNormal = normal;
            _logicalPosition = new BattleVec2(
                hitPos.X + normal.X * BounceSurfaceEpsilonTiles,
                hitPos.Y + normal.Y * BounceSurfaceEpsilonTiles);
            _visualOffsetTiles = new BattleVec2(0f, 0f);
            HitWallLocally = false;
            LocalBounceCount++;
        }
    }

    /// <summary>返回当前用于渲染的世界坐标（叠加枪口收敛偏移并保证不越过墙面）。</summary>
    public BattleVec2 GetRenderWorldPosition(IBattleCollisionWorld? collision)
    {
        if (HitWallLocally)
            return _logicalPosition;

        if (_visualOffsetTiles.X == 0f && _visualOffsetTiles.Y == 0f)
            return _logicalPosition;

        var raw = new BattleVec2(
            _logicalPosition.X + _visualOffsetTiles.X,
            _logicalPosition.Y + _visualOffsetTiles.Y);

        if (collision == null)
            return raw;

        var (clamped, _) = BattleCollision.SweepCircleAgainstWalls(
            _logicalPosition,
            raw,
            WallCollisionRadius,
            collision);
        return clamped;
    }

    /// <summary>
    /// 收到服务端 <c>EntityDespawn</c> 时解析最终特效落点：
    /// 碰墙销毁（<c>DESPAWN_LIFETIME_END</c>）若前方短距存在墙面，则吸附至精确墙面接触点；
    /// 射程自然耗尽或命中敌人则落在当前渲染点。
    /// </summary>
    public BattleVec2 ResolveDespawnImpactWorldPosition(DespawnReason reason, IBattleCollisionWorld? collision)
    {
        if (collision != null && reason == DespawnReason.DespawnLifetimeEnd)
        {
            if (HitWallLocally)
                return _logicalPosition;

            // 允许吸收最多 ~1~2 个 tick + 轻微抖动的前向距离，将碰墙烟雾精确贴合墙面
            var maxLookahead = Math.Clamp(_speedTilesPerSec * 0.12f, 0.75f, 2.5f);
            var probeEnd = new BattleVec2(
                _logicalPosition.X + _direction.X * maxLookahead,
                _logicalPosition.Y + _direction.Y * maxLookahead);
            var (hitPos, hit) = BattleCollision.SweepCircleAgainstWalls(
                _logicalPosition,
                probeEnd,
                WallCollisionRadius,
                collision);
            if (hit)
                return hitPos;
        }

        return GetRenderWorldPosition(collision);
    }

    private static float NormalizeAngleDeltaDeg(float targetDeg, float currentDeg)
    {
        var delta = (targetDeg - currentDeg) % 360f;
        if (delta > 180f)
            delta -= 360f;
        else if (delta < -180f)
            delta += 360f;
        return delta;
    }

    private static BattleVec2 DegreesToUnitVec(float degrees)
    {
        var rad = degrees * (MathF.PI / 180f);
        return new BattleVec2(MathF.Cos(rad), MathF.Sin(rad));
    }

    private static BattleVec2 SanitizeVec(BattleVec2 v)
        => new(float.IsFinite(v.X) ? v.X : 0f, float.IsFinite(v.Y) ? v.Y : 0f);

    private static BattleVec2 ClampOffset(BattleVec2 offset, float maxLen)
    {
        var lenSq = offset.X * offset.X + offset.Y * offset.Y;
        if (lenSq <= maxLen * maxLen || lenSq <= 1e-12f)
            return offset;
        var scale = maxLen / MathF.Sqrt(lenSq);
        return new BattleVec2(offset.X * scale, offset.Y * scale);
    }
}
