#nullable enable
using Godot;

namespace SepCore.Battle;

/// <summary>
/// 投射物实体视图（实现 <see cref="IBattleEntityView"/>）。
/// 按服务端 config_id 区分 7 种玩家武器弹道（含狙击高速细长弹、等离子激光弹等）、远程怪火球与 Boss 弹幕。
/// </summary>
public partial class BattleProjectileView : Node2D, IBattleEntityView
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }

    private Color _coreColor = new("fff4a3");
    private Color _glowColor = new("ff9f43", 0.45f);
    private float _radius = 4.5f;
    private float _lengthScale = 3.2f;
    private bool _elongated = true;

    public void Configure(uint configId)
    {
        ConfigId = configId;
        if (configId >= 1 && configId <= GameCatalog.Weapons.Count)
        {
            var wp = GameCatalog.GetWeapon(configId);
            _radius = wp.ProjectileRadius;
            _coreColor = new Color(wp.CoreColorHex);
            var glow = new Color(wp.GlowColorHex);
            _glowColor = new Color(glow.R, glow.G, glow.B, 0.52f);
            _elongated = wp.Elongated;
            _lengthScale = wp.LengthScale;
        }
        else
        {
            (_radius, _coreColor, _glowColor, _elongated, _lengthScale) = configId switch
            {
                // 11 = 远程怪火球
                11 => (5.5f, new Color("ff595e"), new Color("ff924c", 0.55f), false, 1.0f),
                // 12 = Boss 暗影弹
                12 => (7.5f, new Color("d66bff"), new Color("7b2cbf", 0.6f), false, 1.0f),
                // 13 = 狙击怪高速弹
                13 => (4.0f, new Color("fca5a5"), new Color("ef4444", 0.55f), true, 4.6f),
                _ => (4.5f, new Color("ffffff"), new Color("74b9ff", 0.45f), false, 1.0f),
            };
        }
        QueueRedraw();
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
            GlobalPosition = godotPosition;
        if (float.IsFinite(facingRadians))
            Rotation = facingRadians;
        Visible = alive;
    }

    public override void _Draw()
    {
        if (_elongated)
        {
            var halfLen = _radius * _lengthScale * 0.5f;
            var halfWidth = _radius * 0.6f;
            DrawRect(new Rect2(-halfLen * 1.15f, -halfWidth * 1.55f, halfLen * 2.3f, halfWidth * 3.1f), _glowColor);
            DrawRect(new Rect2(-halfLen, -halfWidth, halfLen * 2f, halfWidth * 2f), _coreColor);
        }
        else
        {
            DrawCircle(Vector2.Zero, _radius * 1.8f, _glowColor);
            DrawCircle(Vector2.Zero, _radius, _coreColor);
            DrawCircle(Vector2.Zero, _radius * 0.45f, Colors.White);
        }
    }
}
