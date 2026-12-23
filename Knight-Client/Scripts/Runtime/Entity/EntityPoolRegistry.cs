#nullable enable
using System;
using System.Collections.Generic;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Runtime.Entity;

/// <summary>
/// 实体池与活跃实例追踪注册表（纯 C#、零 Godot 依赖，便于独立单测）。
/// 按 <c>assetName</c> 管理独立 <see cref="ObjectPool{T}"/>，并统一追踪池化与非池化活跃实例。
/// </summary>
public sealed class EntityPoolRegistry<T> where T : class
{
    private readonly record struct ActiveRecord(string AssetName, bool Pooled);

    private readonly Func<string, T> _factory;
    private readonly int _defaultMaxCapacity;
    private readonly Dictionary<string, ObjectPool<T>> _pools = new(StringComparer.Ordinal);
    private readonly Dictionary<T, ActiveRecord> _active = new();

    public EntityPoolRegistry(Func<string, T> factory, int defaultMaxCapacity = 100)
    {
        _factory = factory ?? throw new ArgumentNullException(nameof(factory));
        if (defaultMaxCapacity < 0)
            throw new ArgumentOutOfRangeException(nameof(defaultMaxCapacity), defaultMaxCapacity, "默认最大容量不能为负数");

        _defaultMaxCapacity = defaultMaxCapacity;
    }

    /// <summary>当前处于活跃状态的实体总数（含池化与非池化）。</summary>
    public int ActiveCount => _active.Count;

    /// <summary>
    /// 显示（获取/创建）一个实体实例。
    /// 当 <paramref name="usePool"/> 为 <c>true</c> 时，从对应 <c>assetName</c> 的 <see cref="ObjectPool{T}"/> 取出（自动触发 <see cref="IPoolable.OnSpawn"/>）；
    /// 当为 <c>false</c> 时，直接调用工厂创建并在实现 <see cref="IPoolable"/> 时调用 <see cref="IPoolable.OnSpawn"/>。
    /// </summary>
    public T Show(string assetName, bool usePool = true)
    {
        if (string.IsNullOrWhiteSpace(assetName))
            throw new ArgumentException("实体资源名不能为空", nameof(assetName));

        T instance;
        if (usePool)
        {
            var pool = GetOrCreatePool(assetName);
            instance = pool.Get();
            _active[instance] = new ActiveRecord(assetName, Pooled: true);
        }
        else
        {
            instance = _factory(assetName)
                ?? throw new InvalidOperationException($"实体工厂返回了 null:{assetName}");
            if (instance is IPoolable poolable)
                poolable.OnSpawn();
            _active[instance] = new ActiveRecord(assetName, Pooled: false);
        }

        return instance;
    }

    /// <summary>
    /// 隐藏（回收/销毁）一个由本注册表追踪的实体实例。
    /// 若实例未知或已被隐藏，安全返回 <c>false</c>。
    /// </summary>
    public bool Hide(T? instance, Action<T>? onUnpooledDispose = null)
    {
        if (instance == null || !_active.Remove(instance, out var record))
            return false;

        if (record.Pooled)
        {
            if (_pools.TryGetValue(record.AssetName, out var pool))
            {
                pool.Return(instance);
            }
            else if (instance is IPoolable poolable)
            {
                poolable.OnDespawn();
            }
        }
        else
        {
            if (instance is IPoolable poolable)
                poolable.OnDespawn();
            onUnpooledDispose?.Invoke(instance);
        }

        return true;
    }

    /// <summary>
    /// 安全快照并隐藏所有满足 <paramref name="filter"/> 的活跃实体；<paramref name="filter"/> 为 <c>null</c> 时隐藏全部。
    /// 返回本次实际隐藏的数量。
    /// </summary>
    public int HideAll(Predicate<T>? filter = null, Action<T>? onUnpooledDispose = null)
    {
        if (_active.Count == 0)
            return 0;

        var snapshot = new List<T>();
        foreach (var instance in _active.Keys)
        {
            if (filter == null || filter(instance))
                snapshot.Add(instance);
        }

        var hidden = 0;
        foreach (var instance in snapshot)
        {
            if (Hide(instance, onUnpooledDispose))
                hidden++;
        }

        return hidden;
    }

    /// <summary>
    /// 预热指定 <paramref name="assetName"/> 的对象池，仅填充闲置对象而不将其标记为活跃。
    /// </summary>
    public void Preload(string assetName, int count, int maxCapacity = 100)
    {
        if (string.IsNullOrWhiteSpace(assetName))
            throw new ArgumentException("实体资源名不能为空", nameof(assetName));
        if (count < 0)
            throw new ArgumentOutOfRangeException(nameof(count), count, "预热数量不能为负数");
        if (maxCapacity < 0)
            throw new ArgumentOutOfRangeException(nameof(maxCapacity), maxCapacity, "最大容量不能为负数");

        if (_pools.ContainsKey(assetName))
            return;

        var effectiveMax = Math.Max(count, maxCapacity);
        _pools[assetName] = new ObjectPool<T>(
            () => _factory(assetName),
            initialCapacity: count,
            maxCapacity: effectiveMax);
    }

    /// <summary>检查实例当前是否由本注册表作为活跃实体管理。</summary>
    public bool IsManaged(T? instance) => instance != null && _active.ContainsKey(instance);

    /// <summary>查询指定 <paramref name="assetName"/> 的闲置与活跃实例统计。</summary>
    public (int Available, int Active) GetPoolStats(string assetName)
    {
        if (string.IsNullOrWhiteSpace(assetName))
            return (0, 0);

        var available = _pools.TryGetValue(assetName, out var pool) ? pool.CountAvailable : 0;
        var active = 0;
        foreach (var record in _active.Values)
        {
            if (string.Equals(record.AssetName, assetName, StringComparison.Ordinal))
                active++;
        }

        return (available, active);
    }

    /// <summary>清空所有对象池中的闲置对象并对每个被清理对象调用 <paramref name="onClear"/>（借出中的活跃对象不受影响）。</summary>
    public void Clear(Action<T>? onClear = null)
    {
        List<string>? removablePools = null;
        foreach (var (assetName, pool) in _pools)
        {
            pool.Clear(onClear);
            if (pool.CountActive == 0)
            {
                removablePools ??= new List<string>();
                removablePools.Add(assetName);
            }
        }

        if (removablePools != null)
        {
            foreach (var assetName in removablePools)
                _pools.Remove(assetName);
        }
    }

    private ObjectPool<T> GetOrCreatePool(string assetName)
    {
        if (!_pools.TryGetValue(assetName, out var pool))
        {
            pool = new ObjectPool<T>(
                () => _factory(assetName),
                initialCapacity: 0,
                maxCapacity: _defaultMaxCapacity);
            _pools[assetName] = pool;
        }

        return pool;
    }
}
