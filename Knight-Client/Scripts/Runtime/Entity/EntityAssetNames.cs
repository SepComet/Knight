#nullable enable

namespace SepCore.Runtime.Entity;

/// <summary>
/// 实体资源名常量，与 Luban 表 <c>TbEntityConfig</c> 的 <c>assetName</c> 主键一一对应。
/// </summary>
public static class EntityAssetNames
{
    // 角色实体（6 个继承自 Player.tscn 的预制体）
    public const string Knight = "Knight";
    public const string Ranger = "Ranger";
    public const string Mage = "Mage";
    public const string Priest = "Priest";
    public const string Paladin = "Paladin";
    public const string Assassin = "Assassin";

    // 敌人与 Boss 实体（9 个继承自 BattleEnemy.tscn 的预制体）
    public const string EnemyMelee = "EnemyMelee";
    public const string EnemyRanged = "EnemyRanged";
    public const string EnemyElite = "EnemyElite";
    public const string EnemySniper = "EnemySniper";
    public const string EnemyTurret = "EnemyTurret";
    public const string EnemyKamikaze = "EnemyKamikaze";
    public const string EnemyPriest = "EnemyPriest";
    public const string BossLord = "BossLord";
    public const string BossVoidArchmage = "BossVoidArchmage";

    // 通用战斗实体（4 个共享预制体）
    public const string BattleProjectile = "BattleProjectile";
    public const string BattlePickup = "BattlePickup";
    public const string BattleDestructible = "BattleDestructible";
    public const string BattleField = "BattleField";
}
