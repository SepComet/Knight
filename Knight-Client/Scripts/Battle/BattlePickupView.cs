#nullable enable
using System;
using Godot;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>拾取物/商店展台精灵切片规格（纯 C#，可直接单元测试）。</summary>
public readonly record struct PickupSpriteFrameSpec(int Hframes, int Vframes, int Frame);

/// <summary>
/// 场景道具、自动吸附资源、未开启宝箱、武器掉落箱与地牢商店展台实体视图（实现 <see cref="IBattleEntityView"/>）：
/// - config_id = 1..5: 5 种手动拾取药水（小/大生命药水、小/大能量药水、复原药水）
/// - config_id = 11/12/13: 自动吸附小金币/大金币/能量球（无 [E] 标签，不弹地面气泡，吸附飞行时呈现高亮拖尾脉冲）
/// - config_id = 31/32: 奖励宝箱/武器宝箱（2 帧水平精灵表 Frame 0 合盖未开 + 视觉分级光环）
/// - config_id = 101..107: 武器掉落箱（100 + weapon_id，2 帧水平精灵表 Frame 1 开盖展示）
/// - EntityShopStand: 商店展台（商品图标 + 价格标签 + 靠近大字号气泡；武器展台同样采用 Frame 1 开盖态）
/// </summary>
public partial class BattlePickupView : Node2D, IBattleEntityView, IPoolable
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public bool IsWeaponBox { get; private set; }
    public bool IsChest { get; private set; }
    public bool IsAutoMagnetResource { get; private set; }
    public bool IsMagnetizing { get; private set; }
    public bool IsShopStand { get; private set; }
    public uint ShopPrice { get; private set; }
    public bool IsInteractHighlighted { get; private set; }
    public bool IsGroundBubbleVisible => _groundPromptVisible && _bubblePanel != null && _bubblePanel.Visible;

    /// <summary>纯 C# 判定：仅地面未开启宝箱（31/32）采用“无文本 + 靠近粗描边”交互提示。</summary>
    public static bool IsOutlineOnlyInteractable(uint configId, bool isShopStand)
        => !isShopStand && GameCatalog.IsChestPickup(configId);

    /// <summary>
    /// 纯 C# 精灵表切片选型：
    /// - 地面武器掉落（100 + weapon_id）与商店武器展台：BigTreasureChest 2 帧水平表取 Frame 1（开盖态）；
    /// - 未开启宝箱（RewardChest=31 / WeaponChest=32）：Little/BigTreasureChest 2 帧水平表取 Frame 0（合盖未开）；
    /// - 其余单帧贴图（药水/金币/能量球/已售罄等）：重置为 Hframes=1, Frame=0，避免对象复用残留。
    /// </summary>
    public static PickupSpriteFrameSpec ResolveSpriteFrame(uint configId, bool isShopStand)
    {
        if (isShopStand && configId == 0)
            return new PickupSpriteFrameSpec(1, 1, 0);

        if (GameCatalog.IsWeaponPickup(configId))
            return new PickupSpriteFrameSpec(2, 1, 1);

        if (GameCatalog.IsChestPickup(configId))
            return new PickupSpriteFrameSpec(2, 1, 0);

        return new PickupSpriteFrameSpec(1, 1, 0);
    }

    private const string SpriteOutlineShaderPath = "res://Shaders/SpriteOutline.gdshader";
    private const float ChestInteractOutlineWidthPx = 2.0f;
    private const float ShopItemBaseOffsetY = -12f;
    private const float NormalLabelOffsetY = -30f;
    private const float ShopLabelOffsetY = -44f;
    private const float NormalBubbleGapY = 26f;
    private const float ShopBubbleGapY = 40f;

    private Sprite2D? _sprite;
    private ShaderMaterial? _outlineMaterial;
    private Label? _label;
    private PanelContainer? _bubblePanel;
    private Label? _bubbleTitle;
    private Label? _bubbleDetail;
    private StyleBoxFlat? _bubbleStyle;
    private bool _groundPromptVisible;
    private GroundPromptInfo _lastGroundPrompt;
    private Color _ringColor = new("2ecc71");
    private int _chestEffectType;
    private float _bobTime;
    private bool _hasPrevPos;
    private Vector2 _prevGlobalPos;
    private Vector2 _flightVelocityDir;

    public void OnSpawn()
    {
        Visible = true;
        _hasPrevPos = false;
        _prevGlobalPos = Vector2.Zero;
        _flightVelocityDir = Vector2.Zero;
        IsInteractHighlighted = false;
        IsMagnetizing = false;
        _bobTime = 0f;
    }

    public void OnDespawn()
    {
        _groundPromptVisible = false;
        _lastGroundPrompt = default;
        if (_bubblePanel != null)
            _bubblePanel.Visible = false;
        if (_label != null)
        {
            _label.Visible = false;
            _label.Text = string.Empty;
        }
        IsInteractHighlighted = false;
        _outlineMaterial?.SetShaderParameter("outline_enabled", 0.0f);
        if (_sprite != null)
            _sprite.Material = null;
        IsMagnetizing = false;
        IsAutoMagnetResource = false;
        IsShopStand = false;
        ShopPrice = 0;
        IsWeaponBox = false;
        IsChest = false;
        _chestEffectType = 0;
        ConfigId = 0;
        _hasPrevPos = false;
        _prevGlobalPos = Vector2.Zero;
        _flightVelocityDir = Vector2.Zero;
        _bobTime = 0f;
        Visible = false;
    }

    public void Configure(uint configId)
    {
        _groundPromptVisible = false;
        _lastGroundPrompt = default;
        IsInteractHighlighted = false;
        IsShopStand = false;
        IsMagnetizing = false;
        _hasPrevPos = false;
        _flightVelocityDir = Vector2.Zero;
        ShopPrice = 0;
        ConfigId = configId;
        IsAutoMagnetResource = GameCatalog.IsAutoMagnetResourcePickup(configId);
        IsWeaponBox = GameCatalog.TryGetWeaponIdFromPickup(configId, out var weaponId);
        IsChest = GameCatalog.IsChestPickup(configId);
        _chestEffectType = 0;

        string title;
        Color color;
        string texturePath;

        if (IsWeaponBox)
        {
            var weapon = GameCatalog.GetWeapon(weaponId);
            title = $"武器箱:{weapon.DisplayName}";
            color = new Color(weapon.GlowColorHex);
            texturePath = "res://Textures/Ninja Adventure - Asset Pack/Items/Treasure/BigTreasureChest.png";
        }
        else if (GameCatalog.TryGetItem(configId, out var item))
        {
            title = (IsAutoMagnetResource || IsChest) ? "" : item.DisplayName;
            color = new Color(item.AccentColorHex);
            texturePath = item.TexturePath;
            if (IsChest)
                _chestEffectType = item.EffectType;
        }
        else
        {
            title = IsAutoMagnetResource ? "" : "道具";
            color = new Color("a3e635");
            texturePath = "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/Heart.png";
        }

        ApplyVisual(title, color, texturePath, ResolveSpriteFrame(configId, isShopStand: false));
    }

    public void ConfigureShopStand(uint shopItemConfigId, uint shopPrice)
    {
        _groundPromptVisible = false;
        _lastGroundPrompt = default;
        IsInteractHighlighted = false;
        IsShopStand = true;
        IsAutoMagnetResource = false;
        IsMagnetizing = false;
        _hasPrevPos = false;
        _flightVelocityDir = Vector2.Zero;
        ShopPrice = shopPrice;
        ConfigId = shopItemConfigId;
        IsWeaponBox = GameCatalog.TryGetWeaponIdFromPickup(shopItemConfigId, out var weaponId);
        IsChest = false;
        _chestEffectType = 0;

        string title;
        Color color = new("fbbf24");
        string texturePath;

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
            texturePath = GameCatalog.TryGetItem(shopItemConfigId, out var shopItem)
                ? shopItem.TexturePath
                : "res://Textures/Ninja Adventure - Asset Pack/Items/Potion/Heart.png";
        }

        ApplyVisual(title, color, texturePath, ResolveSpriteFrame(shopItemConfigId, isShopStand: true));
    }

    /// <summary>靠近手动可交互物时弹出大字号地面信息气泡（宝箱仅切换粗描边不高亮文本），远离时自动隐藏；同内容调用短路避免每帧 ResetSize 布局抖动。</summary>
    public void SetGroundPrompt(GroundPromptInfo? prompt)
    {
        if (IsChest)
        {
            _groundPromptVisible = false;
            _lastGroundPrompt = default;
            if (_bubblePanel != null)
                _bubblePanel.Visible = false;
            if (_label != null)
                _label.Visible = false;

            var highlighted = prompt.HasValue;
            if (IsInteractHighlighted != highlighted)
            {
                IsInteractHighlighted = highlighted;
                _outlineMaterial?.SetShaderParameter("outline_enabled", highlighted ? 1.0f : 0.0f);
                QueueRedraw();
            }
            return;
        }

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
            var bubbleGap = IsShopStand ? ShopBubbleGapY : NormalBubbleGapY;
            _bubblePanel.Position = new Vector2(-w * 0.5f, -h - bubbleGap);
        }
        if (_label != null)
            _label.Visible = false;
    }

    private void ApplyVisual(string title, Color color, string texturePath, PickupSpriteFrameSpec frameSpec)
    {
        _ringColor = color;

        if (_sprite == null)
        {
            _sprite = new Sprite2D { TextureFilter = TextureFilterEnum.Nearest };
            AddChild(_sprite);
        }

        // 先重置 Frame=0 再设置 Hframes/Vframes 与目标 Frame，避免对象复用切换帧数时产生越界警告
        _sprite.Frame = 0;
        _sprite.Hframes = Math.Max(1, frameSpec.Hframes);
        _sprite.Vframes = Math.Max(1, frameSpec.Vframes);
        _sprite.Frame = Math.Clamp(frameSpec.Frame, 0, _sprite.Hframes * _sprite.Vframes - 1);
        _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite); // 全局 2× 像素规则
        if (!string.IsNullOrEmpty(texturePath) && ResourceLoader.Exists(texturePath))
        {
            _sprite.Texture = GD.Load<Texture2D>(texturePath);
            _sprite.Visible = true;
        }
        else
        {
            _sprite.Visible = false;
        }

        if (IsChest)
        {
            if (_outlineMaterial == null && ResourceLoader.Exists(SpriteOutlineShaderPath))
            {
                var shader = GD.Load<Shader>(SpriteOutlineShaderPath);
                if (shader != null)
                    _outlineMaterial = new ShaderMaterial { Shader = shader };
            }
            if (_outlineMaterial != null)
            {
                var hframes = Math.Max(1, frameSpec.Hframes);
                var vframes = Math.Max(1, frameSpec.Vframes);
                var frame = Math.Clamp(frameSpec.Frame, 0, hframes * vframes - 1);
                var col = frame % hframes;
                var row = frame / hframes;
                var uvMin = new Vector2((float)col / hframes, (float)row / vframes);
                var uvMax = new Vector2((float)(col + 1) / hframes, (float)(row + 1) / vframes);
                _outlineMaterial.SetShaderParameter("frame_uv_min", uvMin);
                _outlineMaterial.SetShaderParameter("frame_uv_max", uvMax);
                _outlineMaterial.SetShaderParameter("outline_width", ChestInteractOutlineWidthPx);
                _outlineMaterial.SetShaderParameter("outline_color", Colors.White);
                _outlineMaterial.SetShaderParameter("outline_enabled", IsInteractHighlighted ? 1.0f : 0.0f);
                _sprite.Material = _outlineMaterial;
            }
        }
        else
        {
            _sprite.Material = null;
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

        _label.Position = new Vector2(-72, IsShopStand ? ShopLabelOffsetY : NormalLabelOffsetY);
        _label.Text = title;
        _label.Modulate = color.Lightened(0.25f);
        _label.Visible = !IsAutoMagnetResource && !IsChest && !string.IsNullOrEmpty(title) && (_bubblePanel == null || !_bubblePanel.Visible);
        _sprite.Position = new Vector2(0, IsShopStand ? ShopItemBaseOffsetY : 0f);
        QueueRedraw();
    }

    private void EnsureGroundBubble()
    {
        if (_bubblePanel != null)
            return;

        _bubbleStyle = new StyleBoxFlat
        {
            BgColor = new Color(0.078f, 0.106f, 0.161f, 0.95f),
            BorderColor = _ringColor,
            BorderWidthLeft = 2,
            BorderWidthTop = 2,
            BorderWidthRight = 2,
            BorderWidthBottom = 2,
            AntiAliasing = false,
            ContentMarginLeft = 10,
            ContentMarginRight = 10,
            ContentMarginTop = 6,
            ContentMarginBottom = 6,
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
        _bubbleDetail.AddThemeFontSizeOverride("font_size", 15);
        _bubbleDetail.AddThemeConstantOverride("outline_size", 2);
        _bubbleDetail.AddThemeColorOverride("font_outline_color", new Color(0.02f, 0.04f, 0.08f, 0.96f));
        vbox.AddChild(_bubbleDetail);

        _bubblePanel.AddChild(vbox);
        AddChild(_bubblePanel);
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
        {
            if (_hasPrevPos)
            {
                var delta = godotPosition - _prevGlobalPos;
                if (delta.LengthSquared() > 0.25f)
                    _flightVelocityDir = delta.Normalized();
            }
            _prevGlobalPos = godotPosition;
            _hasPrevPos = true;
            GlobalPosition = godotPosition;
        }
        Visible = alive;
        IsMagnetizing = IsAutoMagnetResource && alive && moving;
        if (!IsMagnetizing)
            _flightVelocityDir = Vector2.Zero;
        if (!alive)
            SetGroundPrompt(null);
    }

    public override void _Process(double delta)
    {
        var bobSpeed = IsMagnetizing ? 10.5f : (IsAutoMagnetResource ? 5.2f : 3.5f);
        _bobTime += (float)Math.Clamp(delta, 0.0, 0.1) * bobSpeed;
        if (_sprite != null)
        {
            var baseY = IsShopStand ? ShopItemBaseOffsetY : 0f;
            var bobAmp = IsMagnetizing ? 0.8f : (IsAutoMagnetResource ? 2.2f : (IsChest ? 1.8f : (IsShopStand ? 2.2f : 3f)));
            _sprite.Position = new Vector2(0, baseY + MathF.Sin(_bobTime) * bobAmp);
        }
        QueueRedraw();
    }

    public override void _Draw()
    {
        var pulse = 1.0f + (IsMagnetizing ? 0.20f : 0.12f) * MathF.Sin(_bobTime);

        if (IsAutoMagnetResource)
        {
            var isEnergyOrb = ConfigId == GameCatalog.PickupConfigEnergyOrb;
            var isLargeGold = ConfigId == GameCatalog.PickupConfigLargeGold;
            var flightGlowColor = isEnergyOrb
                ? new Color("7dd3fc")
                : (isLargeGold ? new Color("fde047") : new Color("fbbf24"));

            if (IsMagnetizing)
            {
                // 自动吸附飞行态：明亮外光晕 + 脉冲环 + 方向拖尾光点
                var trailRadius = isLargeGold ? 16.5f : 12.8f;
                DrawCircle(Vector2.Zero, trailRadius * pulse, new Color(flightGlowColor.R, flightGlowColor.G, flightGlowColor.B, 0.34f));
                DrawArc(Vector2.Zero, (trailRadius + 2f) * pulse, 0f, Mathf.Tau, 22, new Color(1f, 1f, 1f, 0.55f), 1.8f);
                if (_flightVelocityDir.LengthSquared() > 0.01f)
                {
                    var tailDir = -_flightVelocityDir;
                    var baseSize = isLargeGold ? 6.2f : 4.6f;
                    for (var i = 1; i <= 3; i++)
                    {
                        var offset = tailDir * (i * 6.5f);
                        var r = baseSize * (1f - i * 0.22f);
                        var alpha = 0.55f - i * 0.14f;
                        DrawCircle(offset, r, new Color(flightGlowColor.R, flightGlowColor.G, flightGlowColor.B, alpha));
                    }
                }
            }

            if (isEnergyOrb)
            {
                // 蓝光能量球
                DrawCircle(Vector2.Zero, (IsMagnetizing ? 11.2f : 9.5f) * pulse, new Color(0.22f, 0.74f, 0.97f, IsMagnetizing ? 0.42f : 0.28f));
                DrawCircle(Vector2.Zero, 5.8f * pulse, new Color("38bdf8"));
                DrawCircle(new Vector2(-1.5f, -1.5f), 2.5f, new Color("e0f2fe"));
                DrawArc(Vector2.Zero, 8.5f * pulse, 0f, Mathf.Tau, 18, new Color("7dd3fc"), IsMagnetizing ? 2.1f : 1.6f);
            }
            else
            {
                var outerR = isLargeGold ? 12.5f : 8.5f;
                DrawCircle(new Vector2(0, 3f), outerR * pulse, new Color(0.98f, 0.75f, 0.14f, IsMagnetizing ? 0.46f : (isLargeGold ? 0.34f : 0.25f)));
                DrawArc(new Vector2(0, 3f), outerR * pulse, 0f, Mathf.Tau, 20, _ringColor, isLargeGold ? 2.2f : 1.5f);
                if (isLargeGold)
                    DrawArc(new Vector2(0, 3f), (outerR - 3.2f) * pulse, 0f, Mathf.Tau, 18, new Color("fef08a"), 1.3f);
                if (_sprite == null || !_sprite.Visible)
                {
                    var coreR = isLargeGold ? 7.5f : 5.2f;
                    DrawCircle(Vector2.Zero, coreR, new Color("fbbf24"));
                    DrawCircle(Vector2.Zero, coreR * 0.55f, new Color("fef08a"));
                }
            }
            return;
        }

        if (IsShopStand)
        {
            // 展台实景由房间内 ShopPedestal.tscn 提供；此处仅绘制台面接触阴影与待售商品光环
            if (ConfigId == 0)
            {
                DrawArc(new Vector2(0, -1f), 9f, 0f, Mathf.Tau, 18, new Color(0.39f, 0.45f, 0.55f, 0.35f), 1.2f);
                return;
            }

            // 台面柔和椭圆接触阴影（随商品微浮略微呼吸）
            var bobNorm = 0.5f + 0.5f * MathF.Sin(_bobTime);
            var shadowScaleX = 1.0f - 0.14f * bobNorm;
            var shadowAlpha = 0.42f - 0.12f * bobNorm;
            DrawSetTransform(new Vector2(0, -1f), 0f, new Vector2(shadowScaleX, 0.42f));
            DrawCircle(Vector2.Zero, 10.5f, new Color(0f, 0f, 0f, shadowAlpha));
            DrawSetTransform(Vector2.Zero);

            DrawCircle(new Vector2(0, ShopItemBaseOffsetY + 2f), 14f * pulse, new Color(_ringColor.R, _ringColor.G, _ringColor.B, 0.18f));
            DrawArc(new Vector2(0, ShopItemBaseOffsetY + 2f), 13f * pulse, 0f, Mathf.Tau, 22, new Color(_ringColor.R, _ringColor.G, _ringColor.B, 0.65f), 1.4f);
            if (ConfigId == GameCatalog.PickupConfigRestorePotion)
                DrawArc(new Vector2(0, ShopItemBaseOffsetY + 2f), 10.5f * pulse, 0f, Mathf.Tau, 20, new Color("f472b6"), 1.5f);
            return;
        }

        if (_chestEffectType == GameCatalog.ItemEffectRewardChest)
        {
            // 奖励宝箱（31）：温暖琥珀金色底环 + 柔和脉冲
            var softPulse = 1.0f + 0.08f * MathF.Sin(_bobTime * 0.85f);
            var amber = new Color("fbbf24");
            var warmHighlight = new Color("fde68a");
            DrawCircle(new Vector2(0, 6f), 14.5f * softPulse, new Color(amber.R, amber.G, amber.B, 0.26f));
            DrawArc(new Vector2(0, 6f), 14.5f * softPulse, 0f, Mathf.Tau, 24, amber, 2.2f);
            DrawArc(new Vector2(0, 6f), 11.2f * softPulse, 0f, Mathf.Tau, 20, new Color(warmHighlight.R, warmHighlight.G, warmHighlight.B, 0.72f), 1.3f);
            if (_sprite == null || !_sprite.Visible)
            {
                var rect = new Rect2(-9, -7, 18, 14);
                DrawRect(rect, amber);
                DrawRect(rect, warmHighlight, false, 1.5f);
                DrawLine(new Vector2(-9, -1), new Vector2(9, -1), new Color("92400e"), 1.5f);
                if (IsInteractHighlighted)
                    DrawRect(rect.Grow(2.5f), Colors.White, false, 3.5f);
            }
            return;
        }

        if (_chestEffectType == GameCatalog.ItemEffectWeaponChest)
        {
            // 武器宝箱（32）：耀眼双层金光环 + 四角闪光微粒点
            var outerGold = new Color("f59e0b");
            var brightGold = new Color("fef08a");
            var innerPulse = 1.0f + 0.10f * MathF.Cos(_bobTime * 1.3f);
            DrawCircle(new Vector2(0, 6f), 17.5f * pulse, new Color(outerGold.R, outerGold.G, outerGold.B, 0.32f));
            DrawArc(new Vector2(0, 6f), 17.0f * pulse, 0f, Mathf.Tau, 28, outerGold, 2.6f);
            DrawArc(new Vector2(0, 6f), 12.6f * innerPulse, 0f, Mathf.Tau, 24, brightGold, 1.9f);
            for (var i = 0; i < 4; i++)
            {
                var angle = Mathf.Pi * 0.25f + i * (Mathf.Pi * 0.5f);
                var twinkle = 0.55f + 0.45f * MathF.Sin(_bobTime * 2.2f + i * (Mathf.Pi * 0.5f));
                var dist = (15.5f + 2.0f * twinkle) * pulse;
                var dotPos = new Vector2(0, 3f) + Vector2.FromAngle(angle) * dist;
                var alpha = 0.65f + 0.35f * twinkle;
                var dotColor = (i & 1) == 0
                    ? new Color(1f, 0.98f, 0.78f, alpha)
                    : new Color(0.99f, 0.88f, 0.28f, alpha);
                var r = 1.6f + 1.1f * twinkle;
                DrawCircle(dotPos, r, dotColor);
                var arm = r * 1.9f;
                DrawLine(dotPos + new Vector2(-arm, 0), dotPos + new Vector2(arm, 0), dotColor, 1.0f);
                DrawLine(dotPos + new Vector2(0, -arm), dotPos + new Vector2(0, arm), dotColor, 1.0f);
            }
            if (_sprite == null || !_sprite.Visible)
            {
                var rect = new Rect2(-11, -8, 22, 16);
                DrawRect(rect, outerGold);
                DrawRect(rect, brightGold, false, 1.8f);
                DrawLine(new Vector2(-11, -1), new Vector2(11, -1), new Color("78350f"), 1.6f);
                if (IsInteractHighlighted)
                    DrawRect(rect.Grow(2.5f), Colors.White, false, 3.5f);
            }
            return;
        }

        if (ConfigId == GameCatalog.PickupConfigRestorePotion)
        {
            // 复原药水（5）：紫粉双环高光 + 环绕微光点
            var violet = new Color("c084fc");
            var pink = new Color("f472b6");
            var innerPulse = 1.0f + 0.08f * MathF.Cos(_bobTime * 1.35f);
            DrawCircle(new Vector2(0, 6f), 14.5f * pulse, new Color(violet.R, violet.G, violet.B, 0.30f));
            DrawArc(new Vector2(0, 6f), 14.0f * pulse, 0f, Mathf.Tau, 24, violet, 2.2f);
            DrawArc(new Vector2(0, 6f), 10.0f * innerPulse, 0f, Mathf.Tau, 20, pink, 1.8f);
            for (var i = 0; i < 4; i++)
            {
                var angle = _bobTime * 0.85f + i * (Mathf.Pi * 0.5f);
                var dotPos = new Vector2(0, 5f) + Vector2.FromAngle(angle) * (12.2f * pulse);
                DrawCircle(dotPos, 1.8f, (i & 1) == 0 ? new Color("f5d0fe") : new Color("fbcfe8"));
            }
            if (_sprite == null || !_sprite.Visible)
            {
                DrawCircle(Vector2.Zero, 7.5f, violet);
                DrawCircle(Vector2.Zero, 4.2f, pink);
            }
            return;
        }

        var isLargePotion = ConfigId == GameCatalog.PickupConfigLargeHealth
            || ConfigId == GameCatalog.PickupConfigLargeEnergy;
        var radius = IsWeaponBox ? 14f : (isLargePotion ? 13f : 10.5f);
        DrawCircle(new Vector2(0, 6f), radius * pulse, new Color(_ringColor.R, _ringColor.G, _ringColor.B, isLargePotion ? 0.32f : 0.24f));
        DrawArc(new Vector2(0, 6f), radius * pulse, 0f, Mathf.Tau, 20, _ringColor, IsWeaponBox ? 2.2f : (isLargePotion ? 2.0f : 1.5f));
        if (isLargePotion)
            DrawArc(new Vector2(0, 6f), (radius - 3.2f) * pulse, 0f, Mathf.Tau, 18, _ringColor.Lightened(0.35f), 1.2f);
        if (_sprite == null || !_sprite.Visible)
        {
            if (IsWeaponBox)
            {
                DrawRect(new Rect2(-9, -7, 18, 14), _ringColor);
                DrawRect(new Rect2(-9, -7, 18, 14), new Color("fef08a"), false, 1.5f);
            }
            else
            {
                DrawCircle(Vector2.Zero, isLargePotion ? 7.5f : 6.2f, _ringColor);
            }
        }
    }
}
