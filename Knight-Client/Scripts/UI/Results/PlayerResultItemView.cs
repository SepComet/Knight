#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.UI.Common;

namespace SepCore.UI.Results;

public partial class PlayerResultItemView : PanelContainer
{
    public void Render(PlayerResult player, int rowIndex = 0)
    {
        ApplyRowStyle(rowIndex);

        var nameLabel = GetNodeOrNull<Label>("%PlayerNameLabel");
        if (nameLabel != null)
            nameLabel.Text = player.Name;

        var aliveLabel = GetNodeOrNull<Label>("%AliveStatusLabel");
        if (aliveLabel != null)
        {
            aliveLabel.Text = player.Alive ? "存活" : "阵亡";
            aliveLabel.Modulate = player.Alive ? UiPalette.StatusReady : UiPalette.StatusDanger;
        }

        var weaponHost = GetNodeOrNull<HBoxContainer>("%WeaponHost");
        if (weaponHost != null)
        {
            ClearChildren(weaponHost);
            weaponHost.AddChild(UiActorArt.CreateWeaponSprite(ResolveWeaponId(player.Weapons), 48, 24));
        }

        var statsHost = GetNodeOrNull<HBoxContainer>("%StatsHost");
        if (statsHost != null)
        {
            ClearChildren(statsHost);
            statsHost.AddChild(new StatBadge(UiStatKind.Attack, $"{player.Kills}", 18, UiPalette.FontCaption));
            statsHost.AddChild(new StatBadge(UiStatKind.TrophyGold, $"{Math.Max(0, player.TotalDamage):N0}", 18, UiPalette.FontCaption));
            statsHost.AddChild(new StatBadge(UiStatKind.Shield, $"{Math.Max(0, player.DamageTaken):N0}", 18, UiPalette.FontCaption));
        }

        var rewardHost = GetNodeOrNull<HBoxContainer>("%RewardHost");
        if (rewardHost != null)
        {
            ClearChildren(rewardHost);
            var badge = new CurrencyBadge(CurrencyKind.BlueCoin, iconSizePx: 20, fontSizePx: UiPalette.FontBody);
            badge.SetDelta(CurrencyKind.BlueCoin, player.CoinsEarned);
            rewardHost.AddChild(badge);
        }

        var weaponsLabel = GetNodeOrNull<Label>("%WeaponsLabel");
        if (weaponsLabel != null)
        {
            weaponsLabel.Text = player.Weapons;
            weaponsLabel.Visible = false;
        }

        var damageLabel = GetNodeOrNull<Label>("%DamageLabel");
        if (damageLabel != null)
        {
            damageLabel.Text = $"{Math.Max(0, player.TotalDamage):N0}";
            damageLabel.Visible = false;
        }
    }

    private void ApplyRowStyle(int rowIndex)
    {
        AddThemeStyleboxOverride("panel", new StyleBoxFlat
        {
            AntiAliasing = false,
            BgColor = BorderlessListRow.ResolveBackgroundColor(rowIndex, selected: false, hovered: false),
            BorderWidthBottom = 2,
            BorderColor = UiPalette.Divider,
            ContentMarginLeft = 14f,
            ContentMarginRight = 14f,
            ContentMarginTop = 8f,
            ContentMarginBottom = 8f,
        });
    }

    private static uint ResolveWeaponId(string weaponName)
    {
        if (!string.IsNullOrWhiteSpace(weaponName))
        {
            for (uint id = 1; id <= 7u; id++)
            {
                if (GameCatalog.TryGetWeapon(id, out var wp)
                    && (wp.DisplayName == weaponName || wp.CompactName == weaponName))
                {
                    return id;
                }
            }
        }
        return GameCatalog.DefaultWeaponId;
    }

    private static void ClearChildren(Node parent)
    {
        foreach (var child in parent.GetChildren())
        {
            parent.RemoveChild(child);
            child.QueueFree();
        }
    }
}
