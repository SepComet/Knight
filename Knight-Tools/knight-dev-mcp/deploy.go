package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// lookDocker 解析 docker CLI（Docker Desktop 装机路径兜底，引擎随 Desktop 启动）。
func lookDocker() (string, error) {
	return lookExecutable("docker",
		`C:\Program Files\Docker\Docker\resources\bin\docker.exe`,
	)
}

// toolDeploy 一键部署：docker compose up -d --build。
// 默认只重建 server 服务并 --force-recreate（规避"镜像 tag 相同但运行中容器不换新"的坑）；
// service=all 时重建整栈（首次部署用，不做 force-recreate）。
// 构建前先跑 map_bake mode=check（布局产物过期即中止）；默认等待 server 的 kcp listening 日志，随后附容器状态与近期日志。
func toolDeploy(args map[string]any) (string, error) {
	dockerExe, err := lookDocker()
	if err != nil {
		return "", err
	}
	serverDir := filepath.Join(repoRoot, "Knight-Server")
	if _, err := os.Stat(filepath.Join(serverDir, "docker-compose.yml")); err != nil {
		return "", fmt.Errorf("Knight-Server/docker-compose.yml 尚不存在（服务端容器栈尚未配置），deploy 暂不可用")
	}
	service := argString(args, "service", "server")
	timeoutSec := argNumber(args, "timeout_sec", 600)
	wait := argBoolDefault(args, "wait_listen", true)

	// 构建镜像前的房间布局门禁：入库 room_layouts.json 必须与当前 Room_*.tscn 重烘结果一致。
	var sb strings.Builder
	if argBoolDefault(args, "skip_map_check", false) {
		sb.WriteString("警告：已跳过 map_bake check 门禁（skip_map_check=true）\n")
	} else {
		report, ok, err := runMapBake("check", argString(args, "godot_path", ""), timeoutSec)
		if err != nil {
			return "", fmt.Errorf("deploy 前置 map_bake check 无法执行: %w", err)
		}
		if !ok {
			return "", fmt.Errorf("deploy 已中止：map_bake check 未通过\n%s", report)
		}
		sb.WriteString("map_bake check 通过 ✓\n")
	}

	composeArgs := []string{"compose", "up", "-d", "--build"}
	if service != "all" {
		composeArgs = append(composeArgs, "--force-recreate", service)
	}

	start := time.Now()
	upOut, upErr := runCaptured(serverDir, timeoutSec, dockerExe, composeArgs...)
	elapsed := time.Since(start).Seconds()

	if upErr != nil {
		fmt.Fprintf(&sb, "deploy 失败（%.1fs）\n", elapsed)
		sb.WriteString(tailLines(upOut, 30))
		combined := upOut + upErr.Error()
		if strings.Contains(combined, "error during connect") ||
			strings.Contains(combined, "cannot connect to the Docker daemon") {
			sb.WriteString("\n（Docker 引擎未运行——启动 Docker Desktop 等鲸鱼图标变绿后重试）\n")
		}
		sb.WriteString("\n-- 进程级错误 --\n" + upErr.Error() + "\n")
		return sb.String(), nil
	}
	fmt.Fprintf(&sb, "compose up 完成（%.1fs）\n", elapsed)

	if wait {
		listening := false
		for i := 0; i < 10; i++ {
			logs, logErr := runCaptured(serverDir, 30, dockerExe, "compose", "logs", "--since", "2m", "server")
			if logErr == nil && strings.Contains(logs, "kcp listening") {
				listening = true
				break
			}
			time.Sleep(3 * time.Second)
		}
		if listening {
			sb.WriteString("服务器已监听 ✓\n")
		} else {
			sb.WriteString("警告：30 秒内未在 server 日志中看到 kcp listening——用 compose logs 排查\n")
		}
	}

	psOut, psErr := runCaptured(serverDir, 30, dockerExe, "compose", "ps")
	if psErr == nil && strings.TrimSpace(psOut) != "" {
		sb.WriteString("\n== compose ps ==\n" + strings.TrimRight(psOut, "\n"))
	}
	logsOut, logErr := runCaptured(serverDir, 30, dockerExe, "compose", "logs", "--since", "2m", "server")
	if logErr == nil && strings.TrimSpace(logsOut) != "" {
		sb.WriteString("\n\n== server 近期日志 ==\n" + tailLines(strings.TrimRight(logsOut, "\n"), 10))
	}
	sb.WriteString("\n\n下一步：用 smoke 工具跑 HTTP 账号冒烟（healthz + 注册/登录）。\n")
	return sb.String(), nil
}
