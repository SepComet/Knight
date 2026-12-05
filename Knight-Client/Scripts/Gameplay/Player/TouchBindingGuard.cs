#nullable enable
using System;

namespace SepCore.Gameplay.Player;

/// <summary>
/// 纯 C# 触控视图绑定生命周期守卫：
/// - 在目标视图被释放/标记失效时自动安全解绑并执行清理回调，杜绝每帧访问已释放对象抛出 ObjectDisposedException；
/// - 输入禁用期间自动抑制帧级推送；
/// - 不依赖 Godot 场景树，可直接单元测试。
/// </summary>
public sealed class TouchBindingGuard<T> where T : class
{
    private readonly Func<T, bool> _isValid;
    private T? _bound;

    public TouchBindingGuard(Func<T, bool> isValid)
    {
        _isValid = isValid ?? throw new ArgumentNullException(nameof(isValid));
    }

    public T? Bound => _bound;
    public bool HasBinding => _bound != null;

    public void Bind(T target)
    {
        _bound = target ?? throw new ArgumentNullException(nameof(target));
    }

    /// <summary>
    /// 若当前绑定已失效，自动清空引用并触发 <paramref name="onInvalidated"/>；
    /// 仅在绑定存活时返回有效引用。
    /// </summary>
    public T? ResolveValid(Action? onInvalidated = null)
    {
        var current = _bound;
        if (current == null)
            return null;

        if (!_isValid(current))
        {
            _bound = null;
            onInvalidated?.Invoke();
            return null;
        }

        return current;
    }

    /// <summary>在输入启用且绑定有效时安全推送帧状态；失效时自动解绑且绝不调用 <paramref name="push"/>。</summary>
    public bool TryPushFrameUpdate(bool inputEnabled, Action<T> push, Action? onInvalidated = null)
    {
        ArgumentNullException.ThrowIfNull(push);
        var valid = ResolveValid(onInvalidated);
        if (!inputEnabled || valid == null)
            return false;

        push(valid);
        return true;
    }

    /// <summary>显式解绑：仅在对象仍存活时调用 <paramref name="unsubscribe"/>，随后无条件清空引用。</summary>
    public bool Unbind(Action<T>? unsubscribe = null)
    {
        var current = _bound;
        if (current == null)
            return false;

        _bound = null;
        if (_isValid(current))
            unsubscribe?.Invoke(current);
        return true;
    }
}
