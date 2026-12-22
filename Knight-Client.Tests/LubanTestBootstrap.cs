#nullable enable
using System;
using System.IO;
using System.Runtime.CompilerServices;
using System.Text.RegularExpressions;
using SepCore.Battle;
using SepCore.Definition;

namespace SepCore.Tests;

/// <summary>
/// 测试程序集启动初始化器：直接加载导出的 <c>Knight-Client/DataTable/*.tres</c> 中的 Luban bin 载荷，
/// 以与线上完全一致的 Luban 真源装配 <see cref="GameCatalog"/>（零硬编码测试替身）。
/// </summary>
internal static class LubanTestBootstrap
{
    private static readonly Regex BinRegex = new(@"metadata/bin\s*=\s*""([^""]+)""", RegexOptions.Compiled);

    public static string DataTableDir => Path.GetFullPath(Path.Combine(
        AppContext.BaseDirectory,
        "..", "..", "..", "..",
        "Knight-Client", "DataTable"));

    public static string RoomLayoutsPath => Path.Combine(DataTableDir, "room_layouts.json");

    [ModuleInitializer]
    internal static void Initialize()
    {
        ReloadFromExportedTres();
        RoomLayoutCatalog.Apply(RoomLayoutCatalog.LoadFile(RoomLayoutsPath));
    }

    public static Tables LoadTablesFromExportedTres()
    {
        var dir = DataTableDir;
        return new Tables(tableName =>
        {
            var tresPath = Path.Combine(dir, $"{tableName}.tres");
            if (!File.Exists(tresPath))
                throw new FileNotFoundException($"Missing exported Luban tres: {tresPath}", tresPath);
            var text = File.ReadAllText(tresPath);
            var match = BinRegex.Match(text);
            if (!match.Success)
                throw new InvalidOperationException($"Missing metadata/bin payload in {tresPath}");
            return new ByteBuf(Convert.FromBase64String(match.Groups[1].Value));
        });
    }

    public static void ReloadFromExportedTres()
    {
        GameCatalog.ApplyTables(LoadTablesFromExportedTres());
    }
}
