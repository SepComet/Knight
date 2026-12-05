#nullable enable
using System;
using Godot;

namespace SepCore.Battle;

/// <summary>
/// 场景道具、自动吸附资源、武器掉落箱与地牢商店展台实体视图（实现 <see cref="IBattleEntityView"/>）：
/// - config_id = 1/2/3: 手动拾取药水与增益
/// - config_id = 11/12/13: 自动吸附小金币/大金币/能量球（无 [E] 标签，不弹地面气泡）
/// - config_id = 101..107: 武器掉落箱（100 + weapon_id）
/// - EntityShopStand: 商店展台（商品图标 + 价格标签 + 靠近大字号气泡）
/// </summary>
public partial class BattlePickupView : Node2D, IBattleEntityView
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public bool IsWeaponBox { get; private set; }
    public bool IsAutoMagnetResource { get; private set; }
    public bool IsShopStand { get; private set; }
    public uint ShopPrice { get; private set; }

    private Sprite2D? _sprite;
    private Label? _label;
    private PanelContainer? _bubblePanel;
    private Label? _bubbleTitle;
    private Label? _bubbleDetail;
    private StyleBoxFlat? _bubbleStyle;
    private bool _groundPromptVisible;
    private GroundPromptInfo _lastGroundPrompt;
    private Color _ringColor = new("2ecc71");
    private float _bobTime;

    public void Configure(uint configId)
    {
        _groundPromptVisible = false;
        _lastGroundPrompt = default;
        IsShopStand = false;
        ShopPrice = 0;
        ConfigId = configId;
        IsAutoMagnetResource = GameCatalog.IsAutoMagnetResourcePickup(configId);
        IsWeaponBox = GameCatalog.TryGetWeaponIdFromPickup(configId, out var weaponId);

        string title;
        Color color;
        string texturePath;
        float spriteScale = 1.4f;

        if (IsAutoMagnetResource)
        {
            (title, color, texturePath, spriteScale) = configId switch
            {
                GameCatalog.PickupConfigSmallGold => (
                    "",
                    new Color("fbbf24"),
                    "res://Textures/Ninja Adventure - Asset Pack/Items/Treasure/GoldCoin.png",
                    1.05f),
                GameCatalog.PickupConfigLargeGold => (
                    "",
                    new Color("f59e0b"),
                    "res://Textures/Ninja Adventure - Asset Pack/Items/Treasure/GoldCoin.png",
                    1.45f),
                GameCatalog.PickupConfigEnergyOrb => (
                    "",
                    new Color("38bdf8"),
                    "",
                    1.0f),
                _ => ("", new Color("fbbf24"), "", 1.0f),
            };
        }
        else if (IsWeaponBox)
        {
            var weapon = GameCatalog.GetWeapon(weaponId);
            title = $"武器箱:{weapon.DisplayName}";
            color = new Color(weapon.GlowColorHex);
            texturePath = "res://Textures/Ninja Adventure - Asset Pack/Items/Treasure/BigTreasureChest.png";
        }
        else
        {
            (title, color, texturePath, spriteScale) = configId switch
            {
                GameCatalog.PickupConfigHealth => ("回血药水", new Color("2ecc71"), "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/LifePot.png", 1.35f),
                GameCatalog.PickupConfigAtkBuff => ("攻击增益", new Color("f39c12"), "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/MilkPot.png", 1.4f),
                GameCatalog.PickupConfigShield => ("护盾核心", new Color("38bdf8"), "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/WaterPot.png", 1.4f),
                GameCatalog.PickupConfigSmallEnergy => ("小能量药水", new Color("38bdf8"), "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/WaterPot.png", 1.35f),
                GameCatalog.PickupConfigLargeHealth => ("大生命药水", new Color("22c55e"), "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/Medipack.png", 1.55f),
                GameCatalog.PickupConfigLargeEnergy => ("大能量药水", new Color("0ea5e9"), "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/WaterPot.png", 1.6f),
                _ => ("道具", new Color("a3e635"), "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/Heart.png", 1.4f),
            };
        }

        ApplyVisual(title, color, texturePath, spriteScale);
    }

    public void ConfigureShopStand(uint shopItemConfigId, uint shopPrice)
    {
        _groundPromptVisible = false;
        _lastGroundPrompt = default;
        IsShopStand = true;
        IsAutoMagnetResource = false;
        ShopPrice = shopPrice;
        ConfigId = shopItemConfigId;
        IsWeaponBox = GameCatalog.TryGetWeaponIdFromPickup(shopItemConfigId, out var weaponId);

        string title;
        Color color = new("fbbf24");
        string texturePath;
        float spriteScale = 1.45f;

        if (shopItemConfigId == 0)
        {
            title = "已售罄";
            color = new Color("64748b");
            texturePath = "";
        }
        else if (IsWeaponBox)
        {
            var weapon = GameCatalog.GetWeapon(weaponId);
            title = $"{weapon.CompactName} · {shopPrice}G";
            texturePath = "res://Textures/Ninja Adventure - Asset Pack/Items/Treasure/BigTreasureChest.png";
        }
        else
        {
            var (itemTitle, _, _) = GroundPromptFormatter.DescribeItem(shopItemConfigId, isShop: true);
            title = $"{itemTitle} · {shopPrice}G";
            (texturePath, spriteScale) = shopItemConfigId switch
            {
                GameCatalog.PickupConfigHealth => ("res://Textures/Ninja Adventure - Asset Pack/Items/Potion/LifePot.png", 1.35f),
                GameCatalog.PickupConfigAtkBuff => ("res://Textures/Ninja Adventure - Asset Pack/Items/Potion/MilkPot.png", 1.45f),
                GameCatalog.PickupConfigShield => ("res://Textures/Ninja Adventure - Asset Pack/Items/Potion/WaterPot.png", 1.45f),
                GameCatalog.PickupConfigSmallEnergy => ("res://Textures/Ninja Adventure - Asset Pack/Items/Potion/WaterPot.png", 1.35f),
                GameCatalog.PickupConfigLargeHealth => ("res://Textures/Ninja Adventure - Asset Pack/Items/Potion/Medipack.png", 1.6f),
                GameCatalog.PickupConfigLargeEnergy => ("res://Textures/Ninja Adventure - Asset Pack/Items/Potion/WaterPot.png", 1.65f),
                _ => ("res://Textures/Ninja Adventure - Asset Pack/Items/Potion/Heart.png", 1.45f),
            };
        }

        ApplyVisual(title, color, texturePath, spriteScale);
    }

    /// <summary>靠近手动可交互物时弹出大字号地面信息气泡，远离时自动隐藏；同内容调用短路避免每帧 ResetSize 布局抖动。</summary>
    public void SetGroundPrompt(GroundPromptInfo? prompt)
    {
        if (IsAutoMagnetResource || !prompt.HasValue)
        {
            if (!_groundPromptVisible && (_bubblePanel == null || !_bubblePanel.Visible))
                return;

            _groundPromptVisible = false;
            _lastGroundPrompt = default;
            if (_bubblePanel != null)
                _bubblePanel.Visible = false;
            if (_label != null)
                _label.Visible = !IsAutoMagnetResource && !string.IsNullOrEmpty(_label.Text);
            return;
        }

        var info = prompt.Value;
        if (_groundPromptVisible && _bubblePanel != null && _bubblePanel.Visible && _lastGroundPrompt.Equals(info))
            return;

        EnsureGroundBubble();
        _lastGroundPrompt = info;
        _groundPromptVisible = true;
        var accent = new Color(info.AccentColorHex);
        if (_bubbleStyle != null)
            _bubbleStyle.BorderColor = accent;
        if (_bubbleTitle != null)
        {
            _bubbleTitle.Text = info.Title;
            _bubbleTitle.Modulate = accent.Lightened(0.22f);
        }
        if (_bubbleDetail != null)
        {
            _bubbleDetail.Text = info.Detail;
            _bubbleDetail.Visible = !string.IsNullOrEmpty(info.Detail);
        }
        if (_bubblePanel != null)
        {
            _bubblePanel.Visible = true;
            _bubblePanel.ResetSize();
            var sz = _bubblePanel.GetCombinedMinimumSize();
            var w = MathF.Max(156f, sz.X);
            var h = MathF.Max(46f, sz.Y);
            _bubblePanel.Size = new Vector2(w, h);
            _bubblePanel.Position = new Vector2(-w * 0.5f, -h - 26f);
        }
        if (_label != null)
            _label.Visible = false;
    }

    private void ApplyVisual(string title, Color color, string texturePath, float spriteScale)
    {
        _ringColor = color;

        if (_sprite == null)
        {
            _sprite = new Sprite2D { TextureFilter = TextureFilterEnum.Nearest };
            AddChild(_sprite);
        }

        _sprite.Scale = new Vector2(spriteScale, spriteScale);
        if (!string.IsNullOrEmpty(texturePath) && ResourceLoader.Exists(texturePath))
        {
            _sprite.Texture = GD.Load<Texture2D>(texturePath);
            _sprite.Visible = true;
        }
        else
        {
            _sprite.Visible = false;
        }

        if (_label == null)
        {
            _label = new Label
            {
                Position = new Vector2(-72, -30),
                Size = new Vector2(144, 16),
                HorizontalAlignment = HorizontalAlignment.Center,
                MouseFilter = Control.MouseFilterEnum.Ignore,
            };
            _label.AddThemeFontSizeOverride("font_size", 10);
            _label.AddThemeConstantOverride("outline_size", 2);
            _label.AddThemeColorOverride("font_outline_color", new Color(0.05f, 0.07f, 0.11f, 0.92f));
            AddChild(_label);
        }

        _label.Text = title;
        _label.Modulate = color.Lightened(0.25f);
        _label.Visible = !IsAutoMagnetResource && !string.IsNullOrEmpty(title) && (_bubblePanel == null || !_bubblePanel.Visible);
        QueueRedraw();
    }

    private void EnsureGroundBubble()
    {
        if (_bubblePanel != null)
            return;

        _bubbleStyle = new StyleBoxFlat
        {
            BgColor = new Color(0.05f, 0.08f, 0.14f, 0.94f),
            BorderColor = _ringColor,
            BorderWidthLeft = 2,
            BorderWidthTop = 2,
            BorderWidthRight = 2,
            BorderWidthBottom = 2,
            CornerRadiusTopLeft = 8,
            CornerRadiusTopRight = 8,
            CornerRadiusBottomRight = 8,
            CornerRadiusBottomLeft = 8,
            ContentMarginLeft = 12,
            ContentMarginRight = 12,
            ContentMarginTop = 7,
            ContentMarginBottom = 7,
        };

        _bubblePanel = new PanelContainer
        {
            Name = "GroundInfoBubble",
            Visible = false,
            ZIndex = 45,
            MouseFilter = Control.MouseFilterEnum.Ignore,
        };
        _bubblePanel.AddThemeStyleboxOverride("panel", _bubbleStyle);

        var vbox = new VBoxContainer
        {
            MouseFilter = Control.MouseFilterEnum.Ignore,
        };
        vbox.AddThemeConstantOverride("separation", 2);

        _bubbleTitle = new Label
        {
            Name = "BubbleTitle",
            HorizontalAlignment = HorizontalAlignment.Center,
            MouseFilter = Control.MouseFilterEnum.Ignore,
        };
        _bubbleTitle.AddThemeFontSizeOverride("font_size", 15);
        _bubbleTitle.AddThemeConstantOverride("outline_size", 3);
        _bubbleTitle.AddThemeColorOverride("font_outline_color", new Color(0.02f, 0.04f, 0.08f, 0.96f));
        vbox.AddChild(_bubbleTitle);

        _bubbleDetail = new Label
        {
            Name = "BubbleDetail",
            HorizontalAlignment = HorizontalAlignment.Center,
            MouseFilter = Control.MouseFilterEnum.Ignore,
            Modulate = new Color("f1f5f9"),
        };
        _bubbleDetail.AddThemeFontSizeOverride("font_size", 13);
        _bubbleDetail.AddThemeConstantOverride("outline_size", 2);
        _bubbleDetail.AddThemeColorOverride("font_outline_color", new Color(0.02f, 0.04f, 0.08f, 0.96f));
        vbox.AddChild(_bubbleDetail);

        _bubblePanel.AddChild(vbox);
        AddChild(_bubblePanel);
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
            GlobalPosition = godotPosition;
        Visible = alive;
        if (!alive)
            SetGroundPrompt(null);
    }

    public override void _Process(double delta)
    {
        _bobTime += (float)Math.Clamp(delta, 0.0, 0.1) * (IsAutoMagnetResource ? 5.2f : 3.5f);
        if (_sprite != null)
            _sprite.Position = new Vector2(0, MathF.Sin(_bobTime) * (IsAutoMagnetResource ? 2.2f : 3f));
        QueueRedraw();
    }

    public override void _Draw()
    {
        var pulse = 1.0f + 0.12f * MathF.Sin(_bobTime);

        if (IsAutoMagnetResource)
        {
            if (ConfigId == GameCatalog.PickupConfigEnergyOrb)
            {
                // 蓝光能量球
                DrawCircle(Vector2.Zero, 9.5f * pulse, new Color(0.22f, 0.74f, 0.97f, 0.28f));
                DrawCircle(Vector2.Zero, 5.8f * pulse, new Color("38bdf8"));
                DrawCircle(new Vector2(-1.5f, -1.5f), 2.5f, new Color("e0f2fe"));
                DrawArc(Vector2.Zero, 8.5f * pulse, 0f, Mathf.Tau, 18, new Color("7dd3fc"), 1.6f);
            }
            else
            {
                var isLarge = ConfigId == GameCatalog.PickupConfigLargeGold;
                var outerR = isLarge ? 12.5f : 8.5f;
                DrawCircle(new Vector2(0, 3f), outerR * pulse, new Color(0.98f, 0.75f, 0.14f, isLarge ? 0.34f : 0.25f));
                DrawArc(new Vector2(0, 3f), outerR * pulse, 0f, Mathf.Tau, 20, _ringColor, isLarge ? 2.2f : 1.5f);
                if (_sprite == null || !_sprite.Visible)
                {
                    var coreR = isLarge ? 7.5f : 5.2f;
                    DrawCircle(Vector2.Zero, coreR, new Color("fbbf24"));
                    DrawCircle(Vector2.Zero, coreR * 0.55f, new Color("fef08a"));
                }
            }
            return;
        }

        if (IsShopStand)
        {
            // 商店展台底座
            DrawRect(new Rect2(-16f, 2f, 32f, 12f), new Color("334155"));
            DrawRect(new Rect2(-16f, 2f, 32f, 12f), _ringColor, false, 2.0f);
            DrawCircle(new Vector2(0, 5f), 15f * pulse, new Color(_ringColor.R, _ringColor.G, _ringColor.B, 0.18f));
            return;
        }

        var radius = IsWeaponBox ? 14f : 11f;
        DrawCircle(new Vector2(0, 6f), radius * pulse, new Color(_ringColor.R, _ringColor.G, _ringColor.B, 0.25f));
        DrawArc(new Vector2(0, 6f), radius * pulse, 0f, Mathf.Tau, 20, _ringColor, IsWeaponBox ? 2.2f : 1.5f);
        if (_sprite == null || !_sprite.Visible)
        {
            if (IsWeaponBox)
            {
                DrawRect(new Rect2(-9, -7, 18, 14), _ringColor);
                DrawRect(new Rect2(-9, -7, 18, 14), new Color("fef08a"), false, 1.5f);
            }
            else
            {
                DrawCircle(Vector2.Zero, 7f, _ringColor);
            }
        }
    }
}
