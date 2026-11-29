#nullable enable
using Godot;
using SepCore.Battle;

namespace SepCore.UI.Rooms;

public partial class WaitingPlayerItemView : PanelContainer
{
    public void Render(WaitingPlayer player)
    {
        GetNode<Label>("%PlayerNameLabel").Text = player.Name;
        var role = GetNode<Label>("%RoleLabel");
        var displayRole = !string.IsNullOrWhiteSpace(player.Role)
            ? player.Role
            : $"{GameCatalog.GetCharacterName(player.CharacterId)} Lv.{player.CharacterLevel} · {GameCatalog.GetWeaponName(player.WeaponId)}";
        role.Text = displayRole;
        role.Visible = !string.IsNullOrWhiteSpace(displayRole);
        GetNode<Label>("%ReadyStatusLabel").Text = player.IsReady ? "✓ 已准备" : "未准备";
    }
}
