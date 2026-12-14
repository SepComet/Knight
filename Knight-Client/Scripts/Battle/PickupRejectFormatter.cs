#nullable enable
using SepCore.Definition;

namespace SepCore.Battle;

/// <summary>道具拾取/商店购买被拒绝时的轻提示展示数据（纯 C#，可直接单元测试）。</summary>
public readonly record struct PickupRejectHint(
    PickupRejectReason Reason,
    string Message,
    string ColorHex);

/// <summary>
/// 将服务端单播下发的 <see cref="PickupRejectReason"/> 映射为简洁中文轻提示与配色（纯 C#）。
/// </summary>
public static class PickupRejectFormatter
{
    public static bool TryFormat(PickupRejectReason reason, out PickupRejectHint hint)
    {
        switch (reason)
        {
            case PickupRejectReason.PickupRejectHpFull:
                hint = new PickupRejectHint(reason, "生命值已满", "4ade80");
                return true;
            case PickupRejectReason.PickupRejectEnergyFull:
                hint = new PickupRejectHint(reason, "能量已满", "38bdf8");
                return true;
            case PickupRejectReason.PickupRejectBothFull:
                hint = new PickupRejectHint(reason, "生命与能量已满", "c084fc");
                return true;
            case PickupRejectReason.PickupRejectInsufficientGold:
                hint = new PickupRejectHint(reason, "金币不足", "fbbf24");
                return true;
            case PickupRejectReason.PickupRejectAlreadyOwnedWeapon:
                hint = new PickupRejectHint(reason, "已持有该武器", "cbd5e1");
                return true;
            default:
                hint = default;
                return false;
        }
    }

    public static string FormatMessage(PickupRejectReason reason)
        => TryFormat(reason, out var hint) ? hint.Message : "";
}
