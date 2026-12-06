#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.UI.Common;

namespace SepCore.UI.Rooms;

public partial class WaitingPlayerItemView : PanelContainer
{
    public void Render(WaitingPlayer player)
    {
        var nameLabel = GetNode<Label>("%PlayerNameLabel");
        nameLabel.Text = player.Name;

        var readyLabel = GetNode<Label>("%ReadyStatusLabel");
        readyLabel.Text = player.IsReady ? "✓ 已准备" : "整备中";
        readyLabel.Modulate = player.IsReady ? UiPalette.StatusReady : UiPalette.TextSecondary;

        var charId = player.CharacterId > 0 ? player.CharacterId : GameCatalog.DefaultCharacterId;
        var weaponId = player.WeaponId > 0 ? player.WeaponId : GameCatalog.DefaultWeaponId;
        var level = Math.Max(1, player.CharacterLevel);

        var portraitHost = GetNodeOrNull<Container>("%PortraitHost");
        if (portraitHost != null)
        {
            ClearChildren(portraitHost);
            portraitHost.AddChild(UiActorArt.CreateCharacterPortrait(charId, unlocked: true, sizePx: 48));
        }

        var starHost = GetNodeOrNull<Container>("%StarBarHost");
        if (starHost != null)
        {
            ClearChildren(starHost);
            var stars = new StarLevelBar(iconSizePx: 16);
            stars.Render(level, GameCatalog.MaxCharacterLevel, unlocked: true, iconSizePx: 16);
            starHost.AddChild(stars);
        }

        var weaponHost = GetNodeOrNull<Container>("%WeaponHost");
        if (weaponHost != null)
        {
            ClearChildren(weaponHost);
            weaponHost.AddChild(UiActorArt.CreateWeaponSprite(weaponId, widthPx: 44, heightPx: 22));
            var wpLabel = new Label
            {
                Text = GameCatalog.GetWeapon(weaponId).CompactName,
                VerticalAlignment = VerticalAlignment.Center,
                ClipText = true,
                SizeFlagsHorizontal = SizeFlags.ExpandFill,
            };
            wpLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
            wpLabel.Modulate = UiPalette.TextPrimary;
            weaponHost.AddChild(wpLabel);
        }

        var legacyRole = GetNodeOrNull<Label>("%RoleLabel");
        if (legacyRole != null)
            legacyRole.Visible = false;
    }

    private static void ClearChildren(Container container)
    {
        foreach (var child in container.GetChildren())
        {
            container.RemoveChild(child);
            child.QueueFree();
        }
    }
}
