#nullable enable
using System;
using Godot;
using SepCore.Definition;
using SepCore.Runtime.ObjectPool;
using SepCore.UI.Common;

namespace SepCore.Battle;

/// <summary>拾取物/商店展台精灵切片规格（纯 C#，可直接单元测试）。</summary>
public readonly record struct PickupSpriteFrameSpec(int Hframes, int Vframes, int Frame);

/// <summary>拾取物/宝箱/展台纯像素地面视觉规格（纯 C#，可直接单元测试）。</summary>
public readonly record struct PickupGroundVisualSpec(
	int ShadowWidthPx,
	int ShadowHeightPx,
	int GlintPixelCount,
	int FlightTrailSquares,
	bool UsesVectorRings);

/// <summary>拾取物地面接触阴影、像素闪光与吸附拖尾规格解析器（纯 C#，零矢量环）。</summary>
public static class PickupGroundVisualResolver
{
	public static PickupGroundVisualSpec Resolve(uint configId, bool isShopStand, bool isMagnetizing)
	{
		if (isShopStand)
		{
			return configId == 0
				? new PickupGroundVisualSpec(0, 0, 0, 0, false)
				: new PickupGroundVisualSpec(16, 4, 0, 0, false);
		}

		if (configId == GameCatalog.PickupConfigEnergyOrb)
		{
			return isMagnetizing
				? new PickupGroundVisualSpec(0, 0, 0, 3, false)
				: new PickupGroundVisualSpec(12, 4, 0, 0, false);
		}

		if (configId == GameCatalog.PickupConfigSmallGold)
		{
			return isMagnetizing
				? new PickupGroundVisualSpec(0, 0, 0, 3, false)
				: new PickupGroundVisualSpec(12, 4, 0, 0, false);
		}

		if (configId == GameCatalog.PickupConfigLargeGold)
		{
			return isMagnetizing
				? new PickupGroundVisualSpec(0, 0, 0, 3, false)
				: new PickupGroundVisualSpec(16, 4, 2, 0, false);
		}

		if (configId == GameCatalog.PickupConfigRewardChest)
			return new PickupGroundVisualSpec(22, 4, 0, 0, false);

		if (configId == GameCatalog.PickupConfigWeaponChest)
			return new PickupGroundVisualSpec(26, 6, 2, 0, false);

		if (configId == GameCatalog.PickupConfigRestorePotion)
			return new PickupGroundVisualSpec(18, 4, 2, 0, false);

		if (configId == GameCatalog.PickupConfigLargeHealth || configId == GameCatalog.PickupConfigLargeEnergy)
			return new PickupGroundVisualSpec(18, 4, 0, 0, false);

		if (GameCatalog.IsWeaponPickup(configId))
			return new PickupGroundVisualSpec(22, 4, 2, 0, false);

		return new PickupGroundVisualSpec(14, 4, 0, 0, false);
	}
}

/// <summary>武器掉落箱/商店武器展台叠加贴图显示规格（纯 C#，可直接单元测试）。</summary>
public readonly record struct WeaponPickupDisplaySpec(
	bool ShowChestBase,
	bool ShowWeaponSprite,
	uint WeaponId,
	string WeaponTexturePath,
	float WeaponSpriteScale);

/// <summary>解析武器掉落与商店展台是否显示开盖宝箱底座及预放大 2× 武器贴图。</summary>
public static class WeaponPickupDisplayResolver
{
	public static WeaponPickupDisplaySpec Resolve(uint configId, bool isShopStand)
	{
		if (configId == 0 || !GameCatalog.TryGetWeaponIdFromPickup(configId, out var weaponId))
		{
			return new WeaponPickupDisplaySpec(
				ShowChestBase: configId != 0 || !isShopStand,
				ShowWeaponSprite: false,
				WeaponId: 0u,
				WeaponTexturePath: string.Empty,
				WeaponSpriteScale: 1.0f);
		}

		return new WeaponPickupDisplaySpec(
			ShowChestBase: !isShopStand,
			ShowWeaponSprite: true,
			WeaponId: weaponId,
			WeaponTexturePath: UiIcons.GetWeaponIconPath(weaponId),
			WeaponSpriteScale: 1.0f);
	}
}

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
	[Export] public Color AccentColor { get; set; } = new("2ecc71");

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

	private const float ShopItemBaseOffsetY = -12f;
	private const float GroundWeaponOverlayOffsetY = -10f;
	private const float NormalLabelOffsetY = -30f;
	private const float ShopLabelOffsetY = -44f;
	private const float NormalBubbleGapY = 26f;
	private const float ShopBubbleGapY = 40f;

	private Sprite2D? _sprite;
	private Sprite2D? _weaponOverlaySprite;
	private WeaponPickupDisplaySpec _weaponDisplay;
	private ShaderMaterial? _outlineMaterial;
	private bool _spriteInitialized;
	private Label? _label;
	private PanelContainer? _bubblePanel;
	private Label? _bubbleTitle;
	private Label? _bubbleDetail;
	private StyleBoxFlat? _bubbleStyle;
	private bool _groundPromptVisible;
	private GroundPromptInfo _lastGroundPrompt;
	private Color _ringColor = new("2ecc71");
	private ItemEffectType _chestEffectType = ItemEffectType.None;
	private float _bobTime;
	private bool _hasPrevPos;
	private Vector2 _prevGlobalPos;
	private Vector2 _flightVelocityDir;

	public override void _Ready()
	{
		EnsureSprite();
	}

	private void EnsureSprite()
	{
		if (_spriteInitialized && _sprite != null && IsInstanceValid(_sprite))
			return;

		_sprite = GetNodeOrNull<Sprite2D>("%Sprite");
		if (_sprite == null)
		{
			_sprite = new Sprite2D
			{
				Name = "Sprite",
				TextureFilter = TextureFilterEnum.Nearest,
				Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite),
			};
			AddChild(_sprite);
		}

		if (_sprite.Material is ShaderMaterial sharedMaterial)
		{
			_outlineMaterial = (ShaderMaterial)sharedMaterial.Duplicate();
			_outlineMaterial.SetShaderParameter("outline_enabled", 0.0f);
			_sprite.Material = _outlineMaterial;
		}

		_spriteInitialized = true;
	}

	private Sprite2D EnsureWeaponOverlaySprite()
	{
		if (_weaponOverlaySprite != null && IsInstanceValid(_weaponOverlaySprite))
			return _weaponOverlaySprite;

		_weaponOverlaySprite = new Sprite2D
		{
			Name = "WeaponOverlaySprite",
			TextureFilter = TextureFilterEnum.Nearest,
			Scale = Vector2.One,
			ZIndex = 1,
			Visible = false,
		};
		AddChild(_weaponOverlaySprite);
		return _weaponOverlaySprite;
	}

	public void OnSpawn()
	{
		EnsureSprite();
		Visible = true;
		_hasPrevPos = false;
		_prevGlobalPos = Vector2.Zero;
		_flightVelocityDir = Vector2.Zero;
		IsInteractHighlighted = false;
		IsMagnetizing = false;
		_bobTime = 0f;
		_weaponDisplay = default;
		_outlineMaterial?.SetShaderParameter("outline_enabled", 0.0f);
		if (_sprite != null && IsInstanceValid(_sprite))
		{
			_sprite.Position = Vector2.Zero;
			_sprite.Visible = _sprite.Texture != null;
		}
		if (_weaponOverlaySprite != null && IsInstanceValid(_weaponOverlaySprite))
		{
			_weaponOverlaySprite.Position = Vector2.Zero;
			_weaponOverlaySprite.Texture = null;
			_weaponOverlaySprite.Visible = false;
		}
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
		if (_weaponOverlaySprite != null && IsInstanceValid(_weaponOverlaySprite))
		{
			_weaponOverlaySprite.Position = Vector2.Zero;
			_weaponOverlaySprite.Texture = null;
			_weaponOverlaySprite.Visible = false;
		}
		_weaponDisplay = default;
		IsInteractHighlighted = false;
		_outlineMaterial?.SetShaderParameter("outline_enabled", 0.0f);
		IsMagnetizing = false;
		IsAutoMagnetResource = false;
		IsShopStand = false;
		ShopPrice = 0;
		IsWeaponBox = false;
		IsChest = false;
		_chestEffectType = ItemEffectType.None;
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
		_chestEffectType = ItemEffectType.None;

		string title;
		var color = AccentColor;

		if (IsWeaponBox)
		{
			var weapon = GameCatalog.GetWeapon(weaponId);
			title = $"武器箱:{weapon.DisplayName}";
			color = new Color(weapon.GlowColorHex);
		}
		else if (GameCatalog.TryGetItem(configId, out var item))
		{
			title = (IsAutoMagnetResource || IsChest) ? "" : item.DisplayName;
			if (IsChest)
			{
				if (item.HasEffect(ItemEffectType.OpenWeaponChest))
					_chestEffectType = ItemEffectType.OpenWeaponChest;
				else if (item.HasEffect(ItemEffectType.OpenRewardChest))
					_chestEffectType = ItemEffectType.OpenRewardChest;
			}
		}
		else
		{
			title = IsAutoMagnetResource ? "" : "道具";
		}

		ApplyVisual(title, color, showSprite: true);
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
		_chestEffectType = ItemEffectType.None;

		string title;
		Color color = new("fbbf24");
		var showSprite = shopItemConfigId != 0;

		if (shopItemConfigId == 0)
		{
			title = "已售罄";
			color = new Color("64748b");
		}
		else if (IsWeaponBox)
		{
			var weapon = GameCatalog.GetWeapon(weaponId);
			title = $"{weapon.CompactName} · {shopPrice}G";
		}
		else if (GameCatalog.TryGetItem(shopItemConfigId, out var shopItem))
		{
			title = $"{shopItem.DisplayName} · {shopPrice}G";
		}
		else
		{
			title = $"道具 · {shopPrice}G";
		}

		ApplyVisual(title, color, showSprite);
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

	private void ApplyVisual(string title, Color color, bool showSprite)
	{
		_ringColor = color;
		EnsureSprite();
		_weaponDisplay = showSprite
			? WeaponPickupDisplayResolver.Resolve(ConfigId, IsShopStand)
			: default;

		if (_sprite != null && IsInstanceValid(_sprite))
		{
			_sprite.Visible = showSprite && _weaponDisplay.ShowChestBase && _sprite.Texture != null;
			_sprite.Position = (_weaponDisplay.ShowChestBase && _weaponDisplay.ShowWeaponSprite)
				? Vector2.Zero
				: new Vector2(0, IsShopStand ? ShopItemBaseOffsetY : 0f);
		}

		if (showSprite && _weaponDisplay.ShowWeaponSprite)
		{
			var overlay = EnsureWeaponOverlaySprite();
			overlay.Texture = UiIcons.Load(_weaponDisplay.WeaponTexturePath);
			overlay.Scale = new Vector2(_weaponDisplay.WeaponSpriteScale, _weaponDisplay.WeaponSpriteScale);
			overlay.Position = new Vector2(0f, IsShopStand ? ShopItemBaseOffsetY : GroundWeaponOverlayOffsetY);
			overlay.Visible = overlay.Texture != null;
		}
		else if (_weaponOverlaySprite != null && IsInstanceValid(_weaponOverlaySprite))
		{
			_weaponOverlaySprite.Texture = null;
			_weaponOverlaySprite.Visible = false;
			_weaponOverlaySprite.Position = Vector2.Zero;
		}

		_outlineMaterial?.SetShaderParameter("outline_enabled", IsChest && IsInteractHighlighted ? 1.0f : 0.0f);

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
		if (_weaponDisplay.ShowWeaponSprite)
		{
			if (_sprite != null && IsInstanceValid(_sprite) && _weaponDisplay.ShowChestBase)
				_sprite.Position = Vector2.Zero;

			if (_weaponOverlaySprite != null && IsInstanceValid(_weaponOverlaySprite) && _weaponOverlaySprite.Visible)
			{
				var baseY = IsShopStand ? ShopItemBaseOffsetY : GroundWeaponOverlayOffsetY;
				var discreteBobY = MathF.Round(MathF.Sin(_bobTime)) * 2f;
				_weaponOverlaySprite.Position = new Vector2(0f, baseY + discreteBobY);
			}
		}
		else if (_sprite != null)
		{
			var baseY = IsShopStand ? ShopItemBaseOffsetY : 0f;
			var bobAmp = IsMagnetizing ? 0.8f : (IsAutoMagnetResource ? 2.2f : (IsChest ? 1.8f : (IsShopStand ? 2.2f : 3f)));
			_sprite.Position = new Vector2(0, baseY + MathF.Sin(_bobTime) * bobAmp);
		}
		QueueRedraw();
	}

	private static float Snap2(float v) => MathF.Round(v * 0.5f) * 2f;

	private void DrawPixelShadow(Vector2 center, int widthPx, int heightPx, float alpha)
	{
		if (widthPx <= 0 || heightPx <= 0)
			return;

		var baseX = Snap2(center.X);
		var baseY = Snap2(center.Y);
		var color = new Color(0f, 0f, 0f, alpha);

		if (heightPx >= 6)
		{
			var outerW = Math.Max(4, widthPx - 4);
			DrawRect(new Rect2(baseX - outerW * 0.5f, baseY, outerW, 2f), color);
			DrawRect(new Rect2(baseX - widthPx * 0.5f, baseY + 2f, widthPx, 2f), color);
			DrawRect(new Rect2(baseX - outerW * 0.5f, baseY + 4f, outerW, 2f), color);
			return;
		}

		var bottomW = Math.Max(2, widthPx - 4);
		DrawRect(new Rect2(baseX - widthPx * 0.5f, baseY, widthPx, 2f), color);
		DrawRect(new Rect2(baseX - bottomW * 0.5f, baseY + 2f, bottomW, 2f), color);
	}

	private void DrawPixelTrail(Color headColor, Color midColor, Color tailColor)
	{
		if (_flightVelocityDir.LengthSquared() <= 0.01f)
			return;

		var tailDir = -_flightVelocityDir;
		for (var i = 0; i < 3; i++)
		{
			var baseColor = i == 0 ? headColor : (i == 1 ? midColor : tailColor);
			var alpha = i == 0 ? 0.90f : (i == 1 ? 0.72f : 0.50f);
			var size = i == 0 ? 4f : 2f;
			var rawPos = tailDir * ((i + 1) * 6f);
			var snappedX = Snap2(rawPos.X - size * 0.5f);
			var snappedY = Snap2(rawPos.Y - size * 0.5f);
			DrawRect(new Rect2(snappedX, snappedY, size, size), new Color(baseColor.R, baseColor.G, baseColor.B, alpha));
		}
	}

	public override void _Draw()
	{
		var spec = PickupGroundVisualResolver.Resolve(ConfigId, IsShopStand, IsMagnetizing);

		if (IsAutoMagnetResource)
		{
			var isEnergyOrb = ConfigId == GameCatalog.PickupConfigEnergyOrb;
			if (isEnergyOrb)
			{
				// 像素风蓝光能量球：地面绘紧凑像素接触阴影，飞行绘 2px 网格对齐方形拖尾
				if (IsMagnetizing)
					DrawPixelTrail(new Color("e0f2fe"), new Color("7dd3fc"), new Color("38bdf8"));
				else
					DrawPixelShadow(new Vector2(0f, 6f), spec.ShadowWidthPx, spec.ShadowHeightPx, 0.34f);

				if (_sprite == null || !_sprite.Visible)
				{
					DrawRect(new Rect2(-6f, -6f, 12f, 12f), new Color("121726"));
					DrawRect(new Rect2(-4f, -4f, 8f, 8f), new Color("38bdf8"));
					DrawRect(new Rect2(-4f, -4f, 4f, 4f), new Color("7dd3fc"));
					DrawRect(new Rect2(-2f, -2f, 2f, 2f), new Color("e0f2fe"));
				}
				return;
			}

			var isLargeGold = ConfigId == GameCatalog.PickupConfigLargeGold;
			if (IsMagnetizing)
			{
				DrawPixelTrail(new Color("fef08a"), new Color("fde047"), new Color("fbbf24"));
			}
			else
			{
				DrawPixelShadow(new Vector2(0f, 6f), spec.ShadowWidthPx, spec.ShadowHeightPx, 0.35f);
				if (isLargeGold)
				{
					var phase = ((int)MathF.Floor(_bobTime * 0.8f)) & 1;
					var glintA = phase == 0 ? new Color("fef08a") : new Color("fbbf24");
					var glintB = phase == 0 ? new Color("fbbf24") : new Color("fef08a");
					var liftA = phase == 0 ? -2f : 0f;
					var liftB = phase == 1 ? -2f : 0f;
					DrawRect(new Rect2(-10f, -8f + liftA, 2f, 2f), glintA);
					DrawRect(new Rect2(8f, -4f + liftB, 2f, 2f), glintB);
				}
			}

			if (_sprite == null || !_sprite.Visible)
			{
				if (isLargeGold)
				{
					DrawRect(new Rect2(-8f, -8f, 16f, 16f), new Color("121726"));
					DrawRect(new Rect2(-6f, -6f, 12f, 12f), new Color("fbbf24"));
					DrawRect(new Rect2(-6f, -6f, 6f, 6f), new Color("fef08a"));
				}
				else
				{
					DrawRect(new Rect2(-6f, -6f, 12f, 12f), new Color("121726"));
					DrawRect(new Rect2(-4f, -4f, 8f, 8f), new Color("fbbf24"));
					DrawRect(new Rect2(-4f, -4f, 4f, 4f), new Color("fef08a"));
				}
			}
			return;
		}

		if (IsShopStand)
		{
			// 展台实景由房间内 ShopPedestal.tscn 提供；已售罄不绘制任何占位图形
			if (ConfigId == 0)
				return;

			var bobNorm = 0.5f + 0.5f * MathF.Sin(_bobTime);
			var shadowAlpha = 0.40f - 0.12f * bobNorm;
			var shadowColor = new Color(0f, 0f, 0f, shadowAlpha);
			DrawRect(new Rect2(-8f, -2f, 16f, 2f), shadowColor);
			DrawRect(new Rect2(-6f, 0f, 12f, 2f), shadowColor);
			return;
		}

		if (_chestEffectType == ItemEffectType.OpenRewardChest)
		{
			// 奖励宝箱（31）：紧凑像素阴影，高亮由 SpriteOutline.gdshader 承担
			DrawPixelShadow(new Vector2(0f, 6f), spec.ShadowWidthPx, spec.ShadowHeightPx, 0.38f);
			if (_sprite == null || !_sprite.Visible)
			{
				var rect = new Rect2(-10f, -8f, 20f, 16f);
				DrawRect(rect, new Color("fbbf24"));
				DrawRect(new Rect2(-8f, -6f, 16f, 2f), new Color("fde68a"));
				DrawRect(new Rect2(-10f, -2f, 20f, 2f), new Color("92400e"));
				if (IsInteractHighlighted)
					DrawRect(rect.Grow(2f), Colors.White, false, 2f);
			}
			return;
		}

		if (_chestEffectType == ItemEffectType.OpenWeaponChest)
		{
			// 武器宝箱（32）：宽像素阴影 + 盖角 2x2 金色闪烁像素
			DrawPixelShadow(new Vector2(0f, 6f), spec.ShadowWidthPx, spec.ShadowHeightPx, 0.38f);
			var step = ((int)MathF.Floor(_bobTime * 0.9f)) & 1;
			var sparkleColor = new Color("fef08a");
			DrawRect(new Rect2(-12f, -12f - step * 2f, 2f, 2f), sparkleColor);
			DrawRect(new Rect2(10f, -12f - (1 - step) * 2f, 2f, 2f), sparkleColor);
			if (_sprite == null || !_sprite.Visible)
			{
				var rect = new Rect2(-12f, -8f, 24f, 16f);
				DrawRect(rect, new Color("f59e0b"));
				DrawRect(new Rect2(-10f, -6f, 20f, 2f), sparkleColor);
				DrawRect(new Rect2(-12f, -2f, 24f, 2f), new Color("78350f"));
				if (IsInteractHighlighted)
					DrawRect(rect.Grow(2f), Colors.White, false, 2f);
			}
			return;
		}

		// 药水（1..5）与武器掉落箱：离散 0/2px 呼吸收缩阴影 + 稀有物双像素微光
		var shrink = MathF.Sin(_bobTime) > 0.25f ? 2 : 0;
		DrawPixelShadow(new Vector2(0f, 6f), Math.Max(4, spec.ShadowWidthPx - shrink), spec.ShadowHeightPx, 0.34f);

		if (spec.GlintPixelCount > 0)
		{
			var isRestore = ConfigId == GameCatalog.PickupConfigRestorePotion;
			var primary = isRestore ? new Color("f5d0fe") : new Color("fef08a");
			var secondary = isRestore ? new Color("fbcfe8") : _ringColor.Lightened(0.35f);
			for (var i = 0; i < spec.GlintPixelCount; i++)
			{
				var progress = (_bobTime * 0.35f + i * 0.5f) % 1.0f;
				var x = Snap2(i == 0 ? -10f : 8f);
				var y = Snap2(2f - progress * 14f);
				var alpha = Math.Clamp(1.0f - MathF.Abs(progress * 2f - 1f), 0.25f, 1.0f);
				var baseColor = i == 0 ? primary : secondary;
				DrawRect(new Rect2(x, y, 2f, 2f), new Color(baseColor.R, baseColor.G, baseColor.B, alpha));
			}
		}

		if (_sprite == null || !_sprite.Visible)
		{
			if (IsWeaponBox)
			{
				var rect = new Rect2(-10f, -8f, 20f, 16f);
				DrawRect(rect, _ringColor);
				DrawRect(rect, new Color("fef08a"), false, 2f);
			}
			else if (ConfigId == GameCatalog.PickupConfigRestorePotion)
			{
				DrawRect(new Rect2(-6f, -6f, 12f, 12f), new Color("121726"));
				DrawRect(new Rect2(-4f, -4f, 8f, 8f), new Color("c084fc"));
				DrawRect(new Rect2(-2f, -2f, 4f, 4f), new Color("f472b6"));
			}
			else
			{
				var isLargePotion = ConfigId == GameCatalog.PickupConfigLargeHealth
					|| ConfigId == GameCatalog.PickupConfigLargeEnergy;
				if (isLargePotion)
				{
					DrawRect(new Rect2(-8f, -8f, 16f, 16f), new Color("121726"));
					DrawRect(new Rect2(-6f, -6f, 12f, 12f), _ringColor);
				}
				else
				{
					DrawRect(new Rect2(-6f, -6f, 12f, 12f), new Color("121726"));
					DrawRect(new Rect2(-4f, -4f, 8f, 8f), _ringColor);
				}
			}
		}
	}
}
