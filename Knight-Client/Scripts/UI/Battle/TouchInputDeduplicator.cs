#nullable enable
using System;
using System.Collections.Generic;

namespace SepCore.UI.Battle;

/// <summary>触屏战斗按钮枚举。</summary>
public enum TouchControlAction
{
    Attack = 0,
    SwitchWeapon = 1,
    Skill = 2,
    Interact = 3,
}

/// <summary>
/// 移动端触控防双触发决策器（纯 C#，可脱离 Godot 场景树单元测试）：
/// 1. 拦截 Android <c>emulate_mouse_from_touch</c> 合成的鼠标事件（<c>device == -1</c>，即 <c>InputEvent.DeviceIdEmulation</c>），
///    防止触屏单指点击既在 <c>_Input(InputEventScreenTouch)</c> 触发一次、又穿透到 <c>Button.Pressed</c> 再次触发；
/// 2. 在触控活跃期间及抬手短去重窗口内屏蔽同按钮合成 <c>Pressed</c> 信号；
/// 3. 完整保留真实桌面鼠标（<c>device &gt;= 0</c>）与 DevAgent 编程式触发（直接发射 <c>Pressed</c>）。
/// </summary>
public sealed class TouchInputDeduplicator
{
    /// <summary>与 Godot <c>InputEvent.DeviceIdEmulation</c> 严格一致（-1）。</summary>
    public const int EmulatedMouseDeviceId = -1;

    /// <summary>触控抬手后对同按钮合成 <c>Button.Pressed</c> 的短窗口去重时长（毫秒）。</summary>
    public const long DefaultSyntheticPressSuppressWindowMs = 150;

    private readonly long _suppressWindowMs;
    private readonly Dictionary<int, TouchControlAction> _activeTouchActions = new();
    private readonly Dictionary<TouchControlAction, long> _lastTouchActivityMs = new();

    public TouchInputDeduplicator(long suppressWindowMs = DefaultSyntheticPressSuppressWindowMs)
    {
        _suppressWindowMs = Math.Max(0, suppressWindowMs);
    }

    public static bool IsEmulatedMouse(int deviceId) => deviceId == EmulatedMouseDeviceId;

    /// <summary>
    /// 判断 <c>InputEventMouseButton</c> 是否应被 <c>TouchControlsView._Input</c> 直接消费拦截。
    /// 仅拦截触控模拟鼠标（<c>device == -1</c>）落在触控控件区域内的事件；真实鼠标（<c>device &gt;= 0</c>）一律放行。
    /// </summary>
    public static bool ShouldBlockMouseButton(int deviceId, bool isOverTouchControl)
        => deviceId == EmulatedMouseDeviceId && isOverTouchControl;

    public void RecordTouchPress(int touchIndex, TouchControlAction action, long nowMs)
    {
        _activeTouchActions[touchIndex] = action;
        _lastTouchActivityMs[action] = nowMs;
    }

    public bool RecordTouchRelease(int touchIndex, long nowMs, out TouchControlAction releasedAction)
    {
        if (_activeTouchActions.Remove(touchIndex, out releasedAction))
        {
            _lastTouchActivityMs[releasedAction] = nowMs;
            return true;
        }

        releasedAction = default;
        return false;
    }

    /// <summary>真实桌面鼠标按下时清除对应按钮的触控去重时间戳，确保真鼠点击立即可用。</summary>
    public void RecordRealMousePress(TouchControlAction action)
    {
        _lastTouchActivityMs.Remove(action);
    }

    public bool IsActionTouched(TouchControlAction action)
        => _activeTouchActions.ContainsValue(action);

    /// <summary>
    /// 判断 <c>Button.Pressed</c> 是否应放行。
    /// 当对应按钮正处于触控按压中，或刚由触控处理完（仍在去重窗口内）时返回 <c>false</c>；
    /// 真实桌面鼠标点击与 DevAgent 编程式 <c>EmitSignal(Pressed)</c> 返回 <c>true</c>。
    /// </summary>
    public bool ShouldAcceptButtonPressed(TouchControlAction action, long nowMs)
    {
        if (_activeTouchActions.ContainsValue(action))
            return false;

        if (_lastTouchActivityMs.TryGetValue(action, out var lastMs))
        {
            var elapsed = nowMs - lastMs;
            if (elapsed >= 0 && elapsed <= _suppressWindowMs)
                return false;

            _lastTouchActivityMs.Remove(action);
        }

        return true;
    }

    public void Reset()
    {
        _activeTouchActions.Clear();
        _lastTouchActivityMs.Clear();
    }
}
