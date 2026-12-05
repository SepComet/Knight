#nullable enable
namespace SepCore.Gameplay.Player;

/// <summary>主按钮自适应交互语义：无交互时为持续攻击，靠近拾取物切为拾取，靠近商店展台切为购买。</summary>
public enum PrimaryInteractKind
{
    None = 0,
    Pickup = 1,
    Buy = 2,
}

/// <summary>Defaults to attack. Explicit interaction permission is sampled once per press.</summary>
public sealed class PrimaryActionState
{
    private bool _held;
    private PrimaryInteractKind _pressedInteractKind;
    private bool _pendingInteraction;

    public bool AttackHeld => _held && _pressedInteractKind == PrimaryInteractKind.None;

    public PrimaryInteractKind GetEffectiveInteractKind(PrimaryInteractKind available)
        => _held ? _pressedInteractKind : available;

    public bool IsInteractionMode(bool available)
        => IsInteractionMode(available ? PrimaryInteractKind.Pickup : PrimaryInteractKind.None);

    public bool IsInteractionMode(PrimaryInteractKind available)
        => GetEffectiveInteractKind(available) != PrimaryInteractKind.None;

    public void SetHeld(bool held, bool interactionAvailable)
        => SetHeld(held, interactionAvailable ? PrimaryInteractKind.Pickup : PrimaryInteractKind.None);

    public void SetHeld(bool held, PrimaryInteractKind interactKind)
    {
        if (held && !_held)
        {
            _pressedInteractKind = interactKind;
            if (_pressedInteractKind != PrimaryInteractKind.None)
                _pendingInteraction = true;
        }
        else if (!held)
        {
            _pressedInteractKind = PrimaryInteractKind.None;
        }
        _held = held;
    }

    public bool ConsumeInteraction()
    {
        var pending = _pendingInteraction;
        _pendingInteraction = false;
        return pending;
    }

    public void Reset()
    {
        _held = false;
        _pressedInteractKind = PrimaryInteractKind.None;
        _pendingInteraction = false;
    }
}
