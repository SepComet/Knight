package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// map_bake：房间布局烘焙（Docs/room-layout-bake.md §8）。
// 包装 Godot headless 烘焙器 res://Scenes/Tools/RoomLayoutBake.tscn：
//   - mode=bake：dotnet build → 烘焙写入两份已入库产物 → 校验两份字节一致 → 报告 git 变更；
//   - mode=check：dotnet build → 烘焙到临时目录 → 与已入库产物逐字节比对，不一致即失败（deploy 前置门禁）。

var (
	roomLayoutsServerRel = filepath.Join("Knight-Server", "internal", "world", "data", "room_layouts.json")
	roomLayoutsClientRel = filepath.Join("Knight-Client", "DataTable", "room_layouts.json")
)

const roomLayoutBakeScene = "res://Scenes/Tools/RoomLayoutBake.tscn"

// mapBakeArgs 构造烘焙器命令行（契约 §8，与 client-tiles 约定：绝对输出路径，退出码 0 = 成功）。
func mapBakeArgs(clientDir, outServer, outClient string) []string {
	return []string{
		"--headless",
		"--path", clientDir,
		roomLayoutBakeScene,
		"--",
		"--out-server=" + outServer,
		"--out-client=" + outClient,
	}
}

// firstDiffLine 返回两段文本第一处不同的行号（1 起）与双方内容；完全相同返回 0。
func firstDiffLine(a, b []byte) (int, string, string) {
	if bytes.Equal(a, b) {
		return 0, "", ""
	}
	la := strings.Split(strings.ReplaceAll(string(a), "\r\n", "\n"), "\n")
	lb := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	n := len(la)
	if len(lb) > n {
		n = len(lb)
	}
	for i := 0; i < n; i++ {
		var x, y string
		if i < len(la) {
			x = la[i]
		}
		if i < len(lb) {
			y = lb[i]
		}
		if x != y {
			return i + 1, x, y
		}
	}
	// 仅行尾 / 换行风格不同
	return 1, "(行尾或换行符不同)", "(行尾或换行符不同)"
}

// runMapBake 执行烘焙流程；返回报告文本与是否通过。环境性错误（找不到 Godot / dotnet）以 error 返回。
func runMapBake(mode, godotPathArg string, timeoutSec float64) (string, bool, error) {
	if mode != "bake" && mode != "check" {
		return "", false, fmt.Errorf("mode 只能是 bake 或 check，收到 %q", mode)
	}
	if timeoutSec <= 0 {
		timeoutSec = 600
	}
	clientDir := filepath.Join(repoRoot, "Knight-Client")
	serverOut := filepath.Join(repoRoot, roomLayoutsServerRel)
	clientOut := filepath.Join(repoRoot, roomLayoutsClientRel)

	godotExe, err := resolveGodotMonoExe(godotPathArg)
	if err != nil {
		return "", false, err
	}
	dotnet, err := lookDotnet()
	if err != nil {
		return "", false, err
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "map_bake mode=%s\ngodot: %s\n", mode, godotExe)

	// 1. dotnet build（烘焙器是 C# 场景，必须先编译程序集）
	start := time.Now()
	buildOut, buildErr := runCaptured(repoRoot, timeoutSec, dotnet, "build", clientProjRel, "--nologo")
	if errLines := grepCompileErrors(buildOut); buildErr != nil || len(errLines) > 0 {
		fmt.Fprintf(&sb, "dotnet build 失败（%.1fs）\n", time.Since(start).Seconds())
		for i, l := range errLines {
			if i >= 30 {
				break
			}
			sb.WriteString(l + "\n")
		}
		if len(errLines) == 0 {
			sb.WriteString(tailLines(buildOut, 30) + "\n")
		}
		if buildErr != nil {
			fmt.Fprintf(&sb, "进程级错误: %v\n", buildErr)
		}
		return sb.String(), false, nil
	}
	fmt.Fprintf(&sb, "dotnet build 通过（%.1fs）\n", time.Since(start).Seconds())

	// 2. 输出目标：bake 直接写入库路径；check 写临时目录
	outServer, outClient := serverOut, clientOut
	if mode == "check" {
		tmpDir, err := os.MkdirTemp("", "knight-map-bake-")
		if err != nil {
			return "", false, fmt.Errorf("创建临时目录失败: %w", err)
		}
		defer os.RemoveAll(tmpDir)
		outServer = filepath.Join(tmpDir, "server", "room_layouts.json")
		outClient = filepath.Join(tmpDir, "client", "room_layouts.json")
	}
	for _, p := range []string{outServer, outClient} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return "", false, fmt.Errorf("创建输出目录失败: %w", err)
		}
	}
	// 先记录旧内容，用于 bake 模式判断服务端与客户端产物是否均未变化
	beforeServer, errBeforeS := os.ReadFile(serverOut)
	beforeClient, errBeforeC := os.ReadFile(clientOut)

	// 3. Godot headless 烘焙
	start = time.Now()
	bakeOut, bakeErr := runCaptured(repoRoot, timeoutSec, godotExe, mapBakeArgs(clientDir, outServer, outClient)...)
	elapsed := time.Since(start).Seconds()
	if bakeErr != nil {
		fmt.Fprintf(&sb, "烘焙失败（%.1fs）：%v\n== 烘焙器输出（尾部 40 行）==\n%s\n", elapsed, bakeErr, tailLines(bakeOut, 40))
		return sb.String(), false, nil
	}
	fmt.Fprintf(&sb, "烘焙完成（%.1fs）\n", elapsed)

	gotServer, errS := os.ReadFile(outServer)
	gotClient, errC := os.ReadFile(outClient)
	if errS != nil || errC != nil {
		fmt.Fprintf(&sb, "烘焙器退出码 0 但产物缺失（server=%v client=%v）\n== 烘焙器输出（尾部 40 行）==\n%s\n", errS, errC, tailLines(bakeOut, 40))
		return sb.String(), false, nil
	}
	if !bytes.Equal(gotServer, gotClient) {
		line, a, b := firstDiffLine(gotServer, gotClient)
		fmt.Fprintf(&sb, "两份产物字节不一致（契约 §1 要求完全一致），首个差异行 %d：\n  server: %s\n  client: %s\n", line, a, b)
		return sb.String(), false, nil
	}

	if mode == "bake" {
		if errBeforeS == nil && errBeforeC == nil && bakeOutputsUnchanged(beforeServer, beforeClient, gotServer, gotClient) {
			sb.WriteString("产物内容与烘焙前一致（无变化）。\n")
		}
		files, gerr := gitStatusOf(repoRoot, serverOut, clientOut)
		switch {
		case gerr != nil:
			fmt.Fprintf(&sb, "git status 失败: %v\n", gerr)
		case len(files) == 0:
			sb.WriteString("git: 两份 room_layouts.json 均无变更。\n")
		default:
			sb.WriteString("git 变更:\n")
			for _, f := range files {
				sb.WriteString("  " + f + "\n")
			}
		}
		sb.WriteString("下一步：Knight-Server go test ./internal/world 与客户端测试验证新布局；layout_hash 变化后两端需同时发布。\n")
		return sb.String(), true, nil
	}

	// check：与入库产物逐字节比对
	ok := true
	for _, c := range []struct {
		name      string
		committed string
		baked     []byte
	}{
		{"server", serverOut, gotServer},
		{"client", clientOut, gotClient},
	} {
		committed, err := os.ReadFile(c.committed)
		if err != nil {
			fmt.Fprintf(&sb, "[%s] 读取入库产物失败: %v\n", c.name, err)
			ok = false
			continue
		}
		if line, a, b := firstDiffLine(committed, c.baked); line != 0 {
			ok = false
			rel, _ := filepath.Rel(repoRoot, c.committed)
			fmt.Fprintf(&sb, "[%s] %s 已过期，首个差异行 %d：\n  入库: %s\n  重烘: %s\n", c.name, filepath.ToSlash(rel), line, a, b)
		}
	}
	if ok {
		sb.WriteString("check 通过：入库 room_layouts.json 与当前 Room_*.tscn 重烘结果逐字节一致 ✓\n")
	} else {
		sb.WriteString("check 失败：请运行 map_bake mode=bake 重新烘焙并提交两份产物。\n")
	}
	return sb.String(), ok, nil
}

func bakeOutputsUnchanged(beforeServer, beforeClient, gotServer, gotClient []byte) bool {
	return bytes.Equal(beforeServer, gotServer) && bytes.Equal(beforeClient, gotClient)
}

func toolMapBake(args map[string]any) (string, error) {
	report, ok, err := runMapBake(
		argString(args, "mode", "check"),
		argString(args, "godot_path", ""),
		argNumber(args, "timeout_sec", 600),
	)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%s", report)
	}
	return report, nil
}
