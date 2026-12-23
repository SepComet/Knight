#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Runtime.Component;
using SepCore.Runtime.Luban;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Runtime.Entity;

/// <summary>
/// 实体组件（UGF 风格全局组件）：
/// 按 Luban 表 <c>TbEntityConfig</c> 解析并缓存实体 <see cref="PackedScene"/>，
/// 复用 <see cref="NodePool"/> 提供按 <c>assetName</c> 分池的对象池管理与活跃实例生命周期追踪。
/// </summary>
public partial class EntityComponent : GlobalComponent
{
    public const string EntityPrefabRoot = "res://Prefabs/Entity/";
    private const int DefaultPoolMaxCapacity = 100;

    public static EntityComponent? Instance { get; private set; }

    private readonly Dictionary<string, PackedScene> _sceneCache = new(StringComparer.Ordinal);
    private readonly Dictionary<string, NodePool> _pools = new(StringComparer.Ordinal);
    private readonly Dictionary<Node, (string AssetName, NodePool? Pool)> _active = new();

    /// <summary>当前由本组件追踪的活跃实体总数。</summary>
    public int ActiveEntityCount => _active.Count;

    public override void _EnterTree()
    {
        Instance = this;
    }

    public override void _ExitTree()
    {
        foreach (var pool in _pools.Values)
        {
            pool.Clear(static node =>
            {
                if (GodotObject.IsInstanceValid(node))
                    node.QueueFree();
            });
        }

        _pools.Clear();
        _active.Clear();
        _sceneCache.Clear();

        if (Instance == this)
            Instance = null;
    }

    /// <summary>将 <c>TbEntityConfig.TscnPath</c> 解析为完整的 Godot <c>res://</c> 场景路径。</summary>
    public static string ResolveScenePath(string? tscnPath)
    {
        if (string.IsNullOrWhiteSpace(tscnPath))
            return string.Empty;

        var trimmed = tscnPath.Trim();
        if (trimmed.StartsWith("res://", StringComparison.OrdinalIgnoreCase))
            return trimmed;

        return EntityPrefabRoot + trimmed.TrimStart('/');
    }

    /// <summary>
    /// 显示（生成或从池取出）实体并挂载到 <paramref name="parent"/> 下。
    /// 池化路径会经 <see cref="NodePool.Get"/> 触发 <see cref="IPoolable.OnSpawn"/> 并挂载；
    /// 非池化路径直接实例化场景、挂载并触发 <see cref="IPoolable.OnSpawn"/>。
    /// </summary>
    public T ShowEntity<T>(string assetName, Node parent, bool usePool = true) where T : Node
    {
        if (string.IsNullOrWhiteSpace(assetName))
            throw new ArgumentException("实体资源名不能为空", nameof(assetName));
        ArgumentNullException.ThrowIfNull(parent);

        if (usePool)
        {
            var pool = GetOrCreatePool(assetName);
            var node = pool.Get(parent);
            if (node is not T typed)
            {
                var availableBefore = pool.CountAvailable;
                pool.Return(node);
                if (pool.CountAvailable == availableBefore && IsInstanceValid(node))
                    node.QueueFree();
                throw new InvalidOperationException(
                    $"实体场景根节点类型不匹配:{assetName}(期望 {typeof(T).Name}, 实际 {node.GetType().Name})");
            }

            _active[typed] = (assetName, pool);
            return typed;
        }
        else
        {
            var scene = RequireScene(assetName);
            var node = scene.Instantiate();
            if (node is not T typed)
            {
                node.Free();
                throw new InvalidOperationException(
                    $"实体场景根节点类型不匹配:{assetName}(期望 {typeof(T).Name}, 实际 {node.GetType().Name})");
            }

            parent.AddChild(typed);
            if (typed is IPoolable poolable)
                poolable.OnSpawn();

            _active[typed] = (assetName, null);
            return typed;
        }
    }

    /// <summary>
    /// 隐藏（归还至对象池或销毁）由本组件管理的实体。
    /// 若实体为空或未被本组件追踪，安全返回 <c>false</c>。
    /// </summary>
    public bool HideEntity(Node? entity)
    {
        if (entity == null || !_active.Remove(entity, out var record))
            return false;

        if (!IsInstanceValid(entity))
            return true;

        if (record.Pool != null)
        {
            var availableBefore = record.Pool.CountAvailable;
            record.Pool.Return(entity);
            // 若池已满导致节点被 ObjectPool 丢弃，必须释放以避免游离孤儿节点泄漏
            if (record.Pool.CountAvailable == availableBefore && IsInstanceValid(entity))
                entity.QueueFree();
        }
        else
        {
            entity.GetParent()?.RemoveChild(entity);
            if (entity is IPoolable poolable)
                poolable.OnDespawn();
            entity.QueueFree();
        }

        return true;
    }

    /// <summary>
    /// 批量隐藏活跃实体；若指定 <paramref name="onlyUnderParent"/>，则仅隐藏当前直接父节点等于它的实体。
    /// 返回本次实际隐藏的数量。
    /// </summary>
    public int HideAllEntities(Node? onlyUnderParent = null)
    {
        if (_active.Count == 0)
            return 0;

        var snapshot = new List<Node>();
        foreach (var entity in _active.Keys)
        {
            if (onlyUnderParent == null)
            {
                snapshot.Add(entity);
                continue;
            }

            if (IsInstanceValid(entity) && entity.GetParent() == onlyUnderParent)
                snapshot.Add(entity);
        }

        var hidden = 0;
        foreach (var entity in snapshot)
        {
            if (HideEntity(entity))
                hidden++;
        }

        return hidden;
    }

    /// <summary>
    /// 预热指定实体对象池；若数据表尚未就绪或目标场景缺失则安全无操作。
    /// </summary>
    public void PreloadEntity(string assetName, int count, int maxCapacity = DefaultPoolMaxCapacity)
    {
        if (string.IsNullOrWhiteSpace(assetName) || count < 0 || maxCapacity < 0)
            return;

        if (_pools.ContainsKey(assetName))
            return;

        var scene = TryLoadScene(assetName);
        if (scene == null)
            return;

        _pools[assetName] = new NodePool(
            scene,
            initialCapacity: count,
            maxCapacity: Math.Max(count, maxCapacity));
    }

    /// <summary>检查实体节点当前是否由本组件追踪。</summary>
    public bool IsManagedEntity(Node? entity) => entity != null && _active.ContainsKey(entity);

    /// <summary>查询指定 <paramref name="assetName"/> 的池内闲置数与当前活跃数。</summary>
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

    // —— 内部辅助 ——

    private NodePool GetOrCreatePool(string assetName)
    {
        if (!_pools.TryGetValue(assetName, out var pool))
        {
            var scene = RequireScene(assetName);
            pool = new NodePool(scene, initialCapacity: 0, maxCapacity: DefaultPoolMaxCapacity);
            _pools[assetName] = pool;
        }

        return pool;
    }

    private PackedScene RequireScene(string assetName)
    {
        if (_sceneCache.TryGetValue(assetName, out var cached))
            return cached;

        var tables = LubanComponent.Instance?.Tables
            ?? throw new InvalidOperationException($"数据表未加载，无法加载实体:{assetName}");
        var cfg = tables.TbEntityConfig.GetOrDefault(assetName)
            ?? throw new InvalidOperationException($"实体配置缺失:{assetName}");

        var path = ResolveScenePath(cfg.TscnPath);
        if (string.IsNullOrEmpty(path) || !ResourceLoader.Exists(path))
            throw new InvalidOperationException($"实体场景缺失:{assetName} -> {path}");

        var scene = ResourceLoader.Load<PackedScene>(path)
            ?? throw new InvalidOperationException($"实体场景加载失败:{assetName} -> {path}");

        _sceneCache[assetName] = scene;
        return scene;
    }

    private PackedScene? TryLoadScene(string assetName)
    {
        if (_sceneCache.TryGetValue(assetName, out var cached))
            return cached;

        var cfg = LubanComponent.Instance?.Tables?.TbEntityConfig.GetOrDefault(assetName);
        if (cfg == null)
            return null;

        var path = ResolveScenePath(cfg.TscnPath);
        if (string.IsNullOrEmpty(path) || !ResourceLoader.Exists(path))
            return null;

        var scene = ResourceLoader.Load<PackedScene>(path);
        if (scene != null)
            _sceneCache[assetName] = scene;

        return scene;
    }
}
