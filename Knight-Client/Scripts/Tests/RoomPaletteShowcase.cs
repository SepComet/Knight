#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Gameplay.Player;

namespace SepCore.Battle;

/// <summary>
/// 元气骑士风格「长走廊连接多房间」本地实机预览场景：
/// - 使用 Godot 原生 TileMapLayer 合批渲染（零每帧重绘卡顿）
/// - 正确切片 TilesetFloor / TilesetRelief / TilesetWater 原生图集（无错位边框条纹）
/// - 展示 3 套主题关卡（森林遗迹 / 炽热沙域 / 寒冰地牢）+ 1 套大关末尾 Boss 专用关卡
/// </summary>
public partial class RoomPaletteShowcase : Node2D
{
	private const string PlayerPrefabPath = "res://Prefabs/Entity/Player.tscn";
	private const float Tile = 32f;

	private const string FloorTilesetPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetFloor.png";
	private const string FloorDetailPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetFloorDetail.png";
	private const string ReliefTilesetPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetRelief.png";
	private const string WaterTilesetPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetWater.png";
	private const string DungeonTilesetPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetDungeon.png";

	private sealed record StageTheme(
		string Name,
		bool IsBossStage,
		Color BgColor,
		Vector2I[] RoomFloorCoords,
		Vector2I CorridorTileCoord,
		Vector2I WallCapCoord,
		Vector2I WallFaceCoord,
		Vector2I WaterCoord,
		Vector2I[] DetailCoords,
		Color WallCapModulate,
		Color AccentColor);

	// 所有坐标均为 16x16 图集网格索引（x/16, y/16）
	private static readonly StageTheme[] Themes =
	{
		new(
			Name: "主题 1 · 森林遗迹",
			IsBossStage: false,
			BgColor: new Color("141d17"),
			RoomFloorCoords: new[] { new Vector2I(1, 12), new Vector2I(2, 12), new Vector2I(3, 12), new Vector2I(2, 11) },
			CorridorTileCoord: new Vector2I(1, 8),
			WallCapCoord: new Vector2I(10, 3),   // TilesetDungeon 石块
			WallFaceCoord: new Vector2I(5, 1),   // TilesetRelief 青灰立面
			WaterCoord: new Vector2I(1, 7),      // TilesetWater 清澈绿岸水池
			DetailCoords: new[] { new Vector2I(0, 2), new Vector2I(2, 2), new Vector2I(3, 2) },
			WallCapModulate: new Color("64748b"),
			AccentColor: new Color("4ade80")),
		new(
			Name: "主题 2 · 炽热沙域",
			IsBossStage: false,
			BgColor: new Color("211711"),
			RoomFloorCoords: new[] { new Vector2I(1, 1), new Vector2I(2, 4), new Vector2I(3, 4), new Vector2I(1, 5) },
			CorridorTileCoord: new Vector2I(1, 1),
			WallCapCoord: new Vector2I(10, 3),
			WallFaceCoord: new Vector2I(5, 7),   // TilesetRelief 暖棕沙岩立面
			WaterCoord: new Vector2I(1, 1),      // TilesetWater 沙漠绿洲池
			DetailCoords: new[] { new Vector2I(1, 0), new Vector2I(5, 0), new Vector2I(6, 0) },
			WallCapModulate: new Color("926239"),
			AccentColor: new Color("fb923c")),
		new(
			Name: "主题 3 · 寒冰地牢",
			IsBossStage: false,
			BgColor: new Color("131a24"),
			RoomFloorCoords: new[] { new Vector2I(1, 19), new Vector2I(2, 19), new Vector2I(3, 19), new Vector2I(2, 18) },
			CorridorTileCoord: new Vector2I(1, 15),
			WallCapCoord: new Vector2I(10, 3),
			WallFaceCoord: new Vector2I(5, 1),
			WaterCoord: new Vector2I(14, 1),     // TilesetWater 寒冰水面
			DetailCoords: new[] { new Vector2I(0, 3), new Vector2I(2, 3), new Vector2I(10, 0) },
			WallCapModulate: new Color("7c8ea6"),
			AccentColor: new Color("38bdf8")),
		new(
			Name: "大关 Boss 战专用房",
			IsBossStage: true,
			BgColor: new Color("141018"),
			RoomFloorCoords: new[] { new Vector2I(12, 15), new Vector2I(13, 19), new Vector2I(14, 19), new Vector2I(15, 19) },
			CorridorTileCoord: new Vector2I(12, 15),
			WallCapCoord: new Vector2I(10, 3),
			WallFaceCoord: new Vector2I(5, 1),
			WaterCoord: new Vector2I(14, 7),     // TilesetWater 虚空紫池
			DetailCoords: new[] { new Vector2I(13, 0), new Vector2I(14, 0), new Vector2I(5, 0) },
			WallCapModulate: new Color("4b4259"),
			AccentColor: new Color("e879f9")),
	};

	private const int SrcFloor = 0;
	private const int SrcDetail = 1;
	private const int SrcRelief = 2;
	private const int SrcWater = 3;
	private const int SrcDungeon = 4;

	private TileMapLayer _floorLayer = null!;
	private TileMapLayer _detailLayer = null!;
	private TileMapLayer _wallLayer = null!;
	private ExitGateOverlay _exitOverlay = null!;
	private Node2D _wallsRoot = null!;

	private PlayerMotor _player = null!;
	private PlayerPresentation _presentation = null!;
	private PlayerCamera _camera = null!;
	private Label _infoLabel = null!;
	private readonly List<Button> _themeButtons = new();

	private readonly List<Rect2I> _roomTileRects = new();
	private readonly List<Rect2I> _corridorTileRects = new();
	private readonly List<Rect2I> _wallTileRects = new();
	private readonly List<Rect2I> _waterTileRects = new();
	private readonly List<(Vector2 Pos, string Text)> _roomLabels = new();
	private Rect2 _stageBounds;
	private Rect2 _exitRect;
	private Vector2 _spawnPos;

	private int _themeIndex;
	private bool _doorOpen = true;
	private float _shotCooldown;

	private StageTheme CurrentTheme => Themes[_themeIndex];

	public override void _Ready()
	{
		TextureFilter = TextureFilterEnum.Nearest;

		var tileSet = BuildTileSet();
		_floorLayer = CreateLayer("FloorLayer", tileSet, 0);
		_detailLayer = CreateLayer("DetailLayer", tileSet, 1);
		_wallLayer = CreateLayer("WallLayer", tileSet, 2);

		_exitOverlay = new ExitGateOverlay { ZIndex = 3 };
		AddChild(_exitOverlay);

		_wallsRoot = new Node2D { Name = "WallsRoot" };
		AddChild(_wallsRoot);

		_player = GD.Load<PackedScene>(PlayerPrefabPath).Instantiate<PlayerMotor>();
		_player.ZIndex = 10;
		AddChild(_player);
		_presentation = _player.GetNode<PlayerPresentation>("Presentation");

		var input = _player.GetNode<LocalPlayerInput>("%LocalInput");
		input.CommandSampled += OnPlayerCommand;
		input.SkillRequested += () =>
		{
			_camera.AddTrauma(0.42f);
			_presentation.TriggerSquash(new Vector2(0.75f, 1.32f));
			_presentation.TriggerDashTrail(0.22f);
		};

		_camera = new PlayerCamera { Target = _player, Zoom = new Vector2(1.5f, 1.5f) };
		AddChild(_camera);

		BuildOverlayHud();
		LoadTheme(0);
	}

	private TileMapLayer CreateLayer(string name, TileSet tileSet, int zIndex)
	{
		var layer = new TileMapLayer
		{
			Name = name,
			TileSet = tileSet,
			Scale = new Vector2(2f, 2f),
			TextureFilter = TextureFilterEnum.Nearest,
			ZIndex = zIndex,
		};
		AddChild(layer);
		return layer;
	}

	private static TileSet BuildTileSet()
	{
		var ts = new TileSet { TileSize = new Vector2I(16, 16) };
		AddAtlasSource(ts, SrcFloor, FloorTilesetPath);
		AddAtlasSource(ts, SrcDetail, FloorDetailPath);
		AddAtlasSource(ts, SrcRelief, ReliefTilesetPath);
		AddAtlasSource(ts, SrcWater, WaterTilesetPath);
		AddAtlasSource(ts, SrcDungeon, DungeonTilesetPath);
		return ts;
	}

	private static void AddAtlasSource(TileSet ts, int sourceId, string path)
	{
		if (!ResourceLoader.Exists(path))
			return;
		var tex = GD.Load<Texture2D>(path);
		if (tex == null)
			return;

		var src = new TileSetAtlasSource
		{
			Texture = tex,
			TextureRegionSize = new Vector2I(16, 16),
		};
		var cols = tex.GetWidth() / 16;
		var rows = tex.GetHeight() / 16;
		for (var y = 0; y < rows; y++)
		{
			for (var x = 0; x < cols; x++)
				src.CreateTile(new Vector2I(x, y));
		}
		ts.AddSource(src, sourceId);
	}

	public override void _Process(double delta)
	{
		var dt = (float)Math.Clamp(delta, 0.0, 0.1);
		_shotCooldown = Math.Max(0f, _shotCooldown - dt);
	}

	public override void _UnhandledInput(InputEvent @event)
	{
		if (@event is not InputEventKey key || !key.Pressed || key.Echo)
			return;

		if (key.Keycode is >= Key.Key1 and <= Key.Key4)
			LoadTheme((int)(key.Keycode - Key.Key1));
		else if (key.Keycode == Key.Tab)
			LoadTheme((_themeIndex + 1) % Themes.Length);
		else if (key.Keycode == Key.E)
			ToggleDoor();
	}

	private void OnPlayerCommand(PlayerCommand command)
	{
		if (command.AttackHeld && _shotCooldown <= 0f)
		{
			_shotCooldown = 0.16f;
			_camera.AddTrauma(0.08f);
			_presentation.TriggerAttackVisual();
		}
	}

	private void LoadTheme(int index)
	{
		_themeIndex = Math.Clamp(index, 0, Themes.Length - 1);
		var theme = CurrentTheme;
		RenderingServer.SetDefaultClearColor(theme.BgColor);

		BuildStageGeometry(theme.IsBossStage);
		PopulateTileMaps(theme);
		RebuildWallColliders();

		_exitOverlay.Configure(
			_exitRect,
			_doorOpen,
			theme.IsBossStage ? _roomTileRects[^1] : null,
			theme.AccentColor,
			_roomLabels,
			ResourceLoader.Exists(DungeonTilesetPath) ? GD.Load<Texture2D>(DungeonTilesetPath) : null);

		_player.Teleport(_spawnPos);
		_camera.SetRoomBounds(_stageBounds);
		_camera.SnapToTarget();

		RefreshHud();
	}

	private void BuildStageGeometry(bool isBossStage)
	{
		_roomTileRects.Clear();
		_corridorTileRects.Clear();
		_wallTileRects.Clear();
		_waterTileRects.Clear();
		_roomLabels.Clear();

		// 1. 入口房间：x=[1..11], y=[5..15]
		_roomTileRects.Add(new Rect2I(1, 5, 10, 10));
		_roomLabels.Add((new Vector2(6 * Tile, 4.2f * Tile), "入口房间"));
		_spawnPos = new Vector2(5 * Tile, 10 * Tile);

		// 2. 长走廊 1：x=[11..19], y=[8..12]
		_corridorTileRects.Add(new Rect2I(11, 8, 8, 4));
		_roomLabels.Add((new Vector2(15 * Tile, 7.3f * Tile), "长走廊"));

		// 3. 中央战斗房间：x=[19..33], y=[3..17]
		_roomTileRects.Add(new Rect2I(19, 3, 14, 14));
		_roomLabels.Add((new Vector2(26 * Tile, 2.2f * Tile), isBossStage ? "前哨准备室" : "主题战斗房"));

		// 4. 长走廊 2：x=[33..41], y=[8..12]
		_corridorTileRects.Add(new Rect2I(33, 8, 8, 4));
		_roomLabels.Add((new Vector2(37 * Tile, 7.3f * Tile), "长走廊"));

		// 5. 出口房间 / Boss 专用房
		var endW = isBossStage ? 18 : 10;
		var endY = isBossStage ? 1 : 5;
		var endH = isBossStage ? 18 : 10;
		_roomTileRects.Add(new Rect2I(41, endY, endW, endH));
		_roomLabels.Add((new Vector2((41 + endW * 0.5f) * Tile, (endY - 0.8f) * Tile),
			isBossStage ? "Boss 专用圣殿（最终小关）" : "出口房间"));

		_stageBounds = new Rect2(0, 0, (42 + endW) * Tile, 20 * Tile);
		_exitRect = new Rect2((41 + endW - 2.2f) * Tile, 8.5f * Tile, 1.8f * Tile, 3f * Tile);

		// 外围封闭墙体（保留走廊通道 y=[8..12]）
		_wallTileRects.Add(new Rect2I(0, 4, 12, 1));
		_wallTileRects.Add(new Rect2I(0, 15, 12, 1));
		_wallTileRects.Add(new Rect2I(0, 5, 1, 10));
		_wallTileRects.Add(new Rect2I(11, 5, 1, 3));
		_wallTileRects.Add(new Rect2I(11, 12, 1, 3));

		_wallTileRects.Add(new Rect2I(12, 7, 7, 1));
		_wallTileRects.Add(new Rect2I(12, 12, 7, 1));

		_wallTileRects.Add(new Rect2I(18, 2, 16, 1));
		_wallTileRects.Add(new Rect2I(18, 17, 16, 1));
		_wallTileRects.Add(new Rect2I(18, 3, 1, 5));
		_wallTileRects.Add(new Rect2I(18, 12, 1, 5));
		_wallTileRects.Add(new Rect2I(33, 3, 1, 5));
		_wallTileRects.Add(new Rect2I(33, 12, 1, 5));

		_wallTileRects.Add(new Rect2I(34, 7, 7, 1));
		_wallTileRects.Add(new Rect2I(34, 12, 7, 1));

		_wallTileRects.Add(new Rect2I(40, endY - 1, endW + 2, 1));
		_wallTileRects.Add(new Rect2I(40, endY + endH, endW + 2, 1));
		_wallTileRects.Add(new Rect2I(40, endY, 1, 8 - endY));
		_wallTileRects.Add(new Rect2I(40, 12, 1, endY + endH - 12));
		_wallTileRects.Add(new Rect2I(41 + endW, endY, 1, endH));

		if (!isBossStage)
		{
			_wallTileRects.Add(new Rect2I(22, 5, 2, 2));
			_wallTileRects.Add(new Rect2I(28, 5, 2, 2));
			_wallTileRects.Add(new Rect2I(22, 13, 2, 2));
			_wallTileRects.Add(new Rect2I(28, 13, 2, 2));
			_waterTileRects.Add(new Rect2I(25, 5, 2, 2));
			_waterTileRects.Add(new Rect2I(25, 13, 2, 2));
		}
		else
		{
			_wallTileRects.Add(new Rect2I(44, 4, 2, 2));
			_wallTileRects.Add(new Rect2I(54, 4, 2, 2));
			_wallTileRects.Add(new Rect2I(44, 14, 2, 2));
			_wallTileRects.Add(new Rect2I(54, 14, 2, 2));
			_waterTileRects.Add(new Rect2I(48, 2, 4, 2));
			_waterTileRects.Add(new Rect2I(48, 16, 4, 2));
		}
	}

	private void PopulateTileMaps(StageTheme theme)
	{
		_floorLayer.Clear();
		_detailLayer.Clear();
		_wallLayer.Clear();

		// 1. 房间地面
		foreach (var room in _roomTileRects)
		{
			for (var y = room.Position.Y; y < room.End.Y; y++)
			{
				for (var x = room.Position.X; x < room.End.X; x++)
				{
					var h = HashTile((uint)_themeIndex + 1u, x, y);
					var coord = theme.RoomFloorCoords[h % (uint)theme.RoomFloorCoords.Length];
					_floorLayer.SetCell(new Vector2I(x, y), SrcFloor, coord);

					if ((h % 16u) == 0u)
					{
						var dCoord = theme.DetailCoords[(h >> 4) % (uint)theme.DetailCoords.Length];
						_detailLayer.SetCell(new Vector2I(x, y), SrcDetail, dCoord);
					}
				}
			}
		}

		// 2. 长走廊地面（纯净石板/沙道，无错位条纹）
		foreach (var corr in _corridorTileRects)
		{
			for (var y = corr.Position.Y; y < corr.End.Y; y++)
			{
				for (var x = corr.Position.X; x < corr.End.X; x++)
					_floorLayer.SetCell(new Vector2I(x, y), SrcFloor, theme.CorridorTileCoord);
			}
		}

		// 3. 装饰水池（清除该格子上的地面细节）
		foreach (var pool in _waterTileRects)
		{
			for (var y = pool.Position.Y; y < pool.End.Y; y++)
			{
				for (var x = pool.Position.X; x < pool.End.X; x++)
				{
					_detailLayer.SetCell(new Vector2I(x, y), SrcWater, theme.WaterCoord);
				}
			}
		}

		// 4. 墙体（先收集所有墙格，底边暴露于地面的墙格用立体石墙立面，其余用深色石顶块）
		var wallSet = new HashSet<Vector2I>();
		foreach (var w in _wallTileRects)
		{
			for (var y = w.Position.Y; y < w.End.Y; y++)
			{
				for (var x = w.Position.X; x < w.End.X; x++)
					wallSet.Add(new Vector2I(x, y));
			}
		}

		_wallLayer.Modulate = Colors.White;
		foreach (var cell in wallSet)
		{
			var hasWallBelow = wallSet.Contains(cell + new Vector2I(0, 1));
			if (!hasWallBelow)
				_wallLayer.SetCell(cell, SrcRelief, theme.WallFaceCoord);
			else
				_wallLayer.SetCell(cell, SrcDungeon, theme.WallCapCoord);
		}
	}

	private void RebuildWallColliders()
	{
		foreach (var child in _wallsRoot.GetChildren())
			child.QueueFree();

		foreach (var w in _wallTileRects)
		{
			var rect = new Rect2(w.Position.X * Tile, w.Position.Y * Tile, w.Size.X * Tile, w.Size.Y * Tile);
			var body = new StaticBody2D
			{
				Position = rect.GetCenter(),
				CollisionLayer = 1,
				CollisionMask = 0,
			};
			body.AddChild(new CollisionShape2D { Shape = new RectangleShape2D { Size = rect.Size } });
			_wallsRoot.AddChild(body);
		}
	}

	private void ToggleDoor()
	{
		_doorOpen = !_doorOpen;
		_exitOverlay.SetDoorOpen(_doorOpen);
		RefreshHud();
	}

	private static uint HashTile(uint seed, int x, int y)
	{
		unchecked
		{
			var h = seed * 374761393u + (uint)x * 668265263u + (uint)y * 2147483647u;
			h = (h ^ (h >> 13)) * 1274126177u;
			return h ^ (h >> 16);
		}
	}

	private void BuildOverlayHud()
	{
		var canvas = new CanvasLayer();
		AddChild(canvas);

		var infoPanel = new PanelContainer
		{
			Position = new Vector2(18, 18),
			MouseFilter = Control.MouseFilterEnum.Ignore,
		};
		infoPanel.AddThemeStyleboxOverride("panel", new StyleBoxFlat
		{
			BgColor = new Color(0.07f, 0.09f, 0.14f, 0.88f),
			BorderWidthLeft = 2, BorderWidthTop = 2, BorderWidthRight = 2, BorderWidthBottom = 2,
			BorderColor = new Color(0.28f, 0.36f, 0.50f, 1f),
			ContentMarginLeft = 14, ContentMarginRight = 14, ContentMarginTop = 10, ContentMarginBottom = 10,
		});
		canvas.AddChild(infoPanel);

		_infoLabel = new Label { MouseFilter = Control.MouseFilterEnum.Ignore };
		_infoLabel.AddThemeFontSizeOverride("font_size", 15);
		infoPanel.AddChild(_infoLabel);

		var listPanel = new PanelContainer
		{
			AnchorLeft = 1f, AnchorRight = 1f,
			OffsetLeft = -246f, OffsetRight = -18f, OffsetTop = 18f,
		};
		listPanel.AddThemeStyleboxOverride("panel", new StyleBoxFlat
		{
			BgColor = new Color(0.07f, 0.09f, 0.14f, 0.88f),
			BorderWidthLeft = 2, BorderWidthTop = 2, BorderWidthRight = 2, BorderWidthBottom = 2,
			BorderColor = new Color(0.28f, 0.36f, 0.50f, 1f),
			ContentMarginLeft = 10, ContentMarginRight = 10, ContentMarginTop = 10, ContentMarginBottom = 10,
		});
		canvas.AddChild(listPanel);

		var vbox = new VBoxContainer();
		vbox.AddThemeConstantOverride("separation", 6);
		listPanel.AddChild(vbox);

		var header = new Label { Text = "关卡主题切换 [1-4 / Tab]" };
		header.AddThemeFontSizeOverride("font_size", 14);
		header.Modulate = new Color("fbbf24");
		vbox.AddChild(header);

		for (var i = 0; i < Themes.Length; i++)
		{
			var idx = i;
			var btn = new Button
			{
				Text = $"[{i + 1}] {Themes[i].Name}",
				CustomMinimumSize = new Vector2(216, 32),
				Alignment = HorizontalAlignment.Left,
			};
			btn.AddThemeFontSizeOverride("font_size", 13);
			btn.Pressed += () => LoadTheme(idx);
			vbox.AddChild(btn);
			_themeButtons.Add(btn);
		}

		var doorBtn = new Button
		{
			Text = "切换出口门状态 [E]",
			CustomMinimumSize = new Vector2(216, 32),
		};
		doorBtn.AddThemeFontSizeOverride("font_size", 13);
		doorBtn.Pressed += ToggleDoor;
		vbox.AddChild(doorBtn);
	}

	private void RefreshHud()
	{
		var theme = CurrentTheme;
		_infoLabel.Text =
			$"当前关卡：{theme.Name}（入口房 — 长走廊 — 中央房 — 长走廊 — {(theme.IsBossStage ? "Boss专用房" : "出口房")}）\n" +
			$"操作：WASD 走过长走廊 · 左键开火 · Space 冲刺 · 1-4/Tab 切换主题 · E 开关出口门";

		for (var i = 0; i < _themeButtons.Count; i++)
			_themeButtons[i].Modulate = i == _themeIndex ? new Color("fde047") : Colors.White;
	}

	private sealed partial class ExitGateOverlay : Node2D
	{
		private Rect2 _exitRect;
		private bool _doorOpen;
		private Rect2I? _bossArena;
		private Color _accentColor;
		private List<(Vector2 Pos, string Text)> _labels = new();
		private Texture2D? _dungeonTex;
		private float _pulseTime;

		public void Configure(
			Rect2 exitRect,
			bool doorOpen,
			Rect2I? bossArena,
			Color accentColor,
			List<(Vector2 Pos, string Text)> labels,
			Texture2D? dungeonTex)
		{
			_exitRect = exitRect;
			_doorOpen = doorOpen;
			_bossArena = bossArena;
			_accentColor = accentColor;
			_labels = labels;
			_dungeonTex = dungeonTex;
			QueueRedraw();
		}

		public void SetDoorOpen(bool open)
		{
			_doorOpen = open;
			QueueRedraw();
		}

		public override void _Process(double delta)
		{
			if (_doorOpen)
			{
				_pulseTime += (float)Math.Clamp(delta, 0.0, 0.1) * 4f;
				QueueRedraw();
			}
		}

		public override void _Draw()
		{
			if (_bossArena is { } arena)
			{
				var center = new Vector2(
					(arena.Position.X + arena.Size.X * 0.5f) * Tile,
					(arena.Position.Y + arena.Size.Y * 0.5f) * Tile);
				DrawArc(center, 118f, 0f, Mathf.Tau, 48, new Color(_accentColor, 0.28f), 3f);
				DrawArc(center, 82f, 0f, Mathf.Tau, 36, new Color(_accentColor, 0.22f), 2f);
			}

			if (_doorOpen)
			{
				var pulse = 0.28f + 0.14f * MathF.Sin(_pulseTime);
				DrawRect(_exitRect, new Color(0.18f, 0.85f, 0.45f, pulse));
				DrawRect(_exitRect, new Color("4ade80"), false, 2.5f);
			}
			else
			{
				DrawRect(_exitRect, new Color(0.75f, 0.22f, 0.22f, 0.22f));
				DrawRect(_exitRect, new Color("ef4444", 0.8f), false, 2f);
			}

			if (_dungeonTex != null)
			{
				var orb = _doorOpen ? new Rect2(64, 32, 16, 16) : new Rect2(96, 32, 16, 16);
				DrawTextureRectRegion(_dungeonTex, new Rect2(_exitRect.Position.X - 4f, _exitRect.Position.Y - 26f, 28f, 28f), orb);
				DrawTextureRectRegion(_dungeonTex, new Rect2(_exitRect.Position.X - 4f, _exitRect.End.Y - 2f, 28f, 28f), orb);
			}

			foreach (var (pos, text) in _labels)
			{
				DrawString(ThemeDB.FallbackFont, pos + new Vector2(-42f, 0f), text,
					HorizontalAlignment.Center, 140f, 13, new Color(_accentColor, 0.85f));
			}
		}
	}
}
