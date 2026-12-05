using Godot;
using SepCore.Battle;

namespace SepCore.Gameplay.Player;

/// <summary>Input intent only. Short interaction/skill/swap presses survive until the next simulation step.</summary>
public sealed class PlayerInputBuffer
{
    public Vector2 Movement { get; set; }
    public bool AttackHeld { get; set; }
    private bool _interact;
    private bool _skill;
    private bool _switchWeapon;

    public void RequestInteraction() => _interact = true;
    public void RequestSkill() => _skill = true;
    public void RequestSwitchWeapon() => _switchWeapon = true;

    public PlayerCommand Consume(float aimRadians, bool canAttack = true)
    {
        var movement = Movement.LengthSquared() > GameCatalog.Global.MoveInputDeadzoneSq ? Movement.Normalized() : Vector2.Zero;
        var command = new PlayerCommand(movement, aimRadians, AttackHeld && canAttack, _interact, _skill, _switchWeapon);
        _interact = false;
        _skill = false;
        _switchWeapon = false;
        return command;
    }

    public void Reset()
    {
        Movement = Vector2.Zero;
        AttackHeld = false;
        _interact = false;
        _skill = false;
        _switchWeapon = false;
    }
}
