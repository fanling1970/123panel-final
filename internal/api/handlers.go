package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fanling1970/123panel/internal/config"
	containertypes "github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	volumetypes "github.com/docker/docker/api/types/volume"
	"github.com/docker/go-connections/nat"
	"github.com/gin-gonic/gin"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

// ---------- 容器 ----------

type containerItem struct {
	ID      string   `json:"id"`
	Names   []string `json:"names"`
	Image   string   `json:"image"`
	State   string   `json:"state"`
	Status  string   `json:"status"`
	Created int64    `json:"created"`
	Ports   []string `json:"ports"`
	// 实时用量（仅运行中容器）
	CPUPercent float64 `json:"cpuPercent"`
	MemUsage   uint64  `json:"memUsage"`
	MemLimit   uint64  `json:"memLimit"`
}

func listContainers(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		list, err := d.cli.ContainerList(ctx, containertypes.ListOptions{All: true})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		items := make([]containerItem, 0, len(list))
		for _, ct := range list {
			item := containerItem{
				ID: ct.ID[:12], Names: ct.Names, Image: ct.Image,
				State: ct.State, Status: ct.Status, Created: ct.Created,
				Ports: []string{}, // 避免序列化为 null 导致前端崩溃
			}
			for _, p := range ct.Ports {
				var s string
				if p.PublicPort > 0 {
					s = fmt.Sprintf("%s:%d->%d/%s", p.IP, p.PublicPort, p.PrivatePort, p.Type)
				} else {
					s = fmt.Sprintf("%d/%s (unmapped)", p.PrivatePort, p.Type)
				}
				item.Ports = append(item.Ports, s)
			}
			items = append(items, item)
		}
		// 并行获取运行中容器的实时用量
		var wg sync.WaitGroup
		var mu sync.Mutex
		usage := map[string]containertypes.StatsResponse{}
		for _, item := range items {
			if item.State != "running" {
				continue
			}
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				if st, err := oneShotStats(d, id); err == nil {
					mu.Lock()
					usage[id] = st
					mu.Unlock()
				}
			}(item.ID)
		}
		wg.Wait()
		for i := range items {
			if st, ok := usage[items[i].ID]; ok {
				items[i].CPUPercent = calcCPU(&st)
				items[i].MemUsage = st.MemoryStats.Usage
				items[i].MemLimit = st.MemoryStats.Limit
			}
		}
		c.JSON(http.StatusOK, items)
	}
}

const statsTimeout = 15 // seconds

func oneShotStats(d *DockerService, id string) (containertypes.StatsResponse, error) {
	ctx, cancel := context.WithTimeout(d.ctx, statsTimeout*time.Second)
	defer cancel()
	reader, err := d.cli.ContainerStatsOneShot(ctx, id)
	if err != nil {
		return containertypes.StatsResponse{}, err
	}
	defer reader.Body.Close()
	var st containertypes.StatsResponse
	if err := json.NewDecoder(reader.Body).Decode(&st); err != nil {
		return containertypes.StatsResponse{}, err
	}
	return st, nil
}

func calcCPU(st *containertypes.StatsResponse) float64 {
	cpuDelta := float64(st.CPUStats.SystemUsage - st.PreCPUStats.SystemUsage)
	if cpuDelta <= 0 || len(st.CPUStats.CPUUsage.PercpuUsage) == 0 {
		return 0
	}
	online := float64(len(st.CPUStats.CPUUsage.PercpuUsage))
	total := float64(st.CPUStats.CPUUsage.TotalUsage - st.PreCPUStats.CPUUsage.TotalUsage)
	v := total / cpuDelta * online * 100
	if v < 0 {
		return 0
	}
	return float64(int(v*10)/10)
}

func inspectContainer(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		info, err := d.cli.ContainerInspect(ctx, c.Param("id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "container not found"})
			return
		}
		c.JSON(http.StatusOK, info)
	}
}

func containerStatsHandler(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		st, err := oneShotStats(d, c.Param("id"))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, st)
	}
}

func containerAction(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		action := c.Param("action")
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		var err error
		switch action {
		case "start":
			err = d.cli.ContainerStart(ctx, id, containertypes.StartOptions{})
		case "stop":
			err = d.cli.ContainerStop(ctx, id, containertypes.StopOptions{})
		case "restart":
			err = d.cli.ContainerRestart(ctx, id, containertypes.StopOptions{})
		case "pause":
			err = d.cli.ContainerPause(ctx, id)
		case "unpause":
			err = d.cli.ContainerUnpause(ctx, id)
		case "kill":
			err = d.cli.ContainerKill(ctx, id, "SIGKILL")
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "unknown action"})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func removeContainer(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		force := c.Query("force") == "1"
		err := d.cli.ContainerRemove(ctx, c.Param("id"), containertypes.RemoveOptions{Force: force})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

type createReq struct {
	Name        string   `json:"name"`
	Image       string   `json:"image"`
	Cmd         []string `json:"cmd"`
	Env         []string `json:"env"`
	Ports       []string `json:"ports"`   // e.g. ["8080:80", "5353:5353/udp"]
	Volumes     []string `json:"volumes"` // e.g. ["/data:/data"]
	Restart     string   `json:"restart"` // always|unless-stopped|no
	NetworkMode string   `json:"networkMode"`
	Privileged  bool     `json:"privileged"`
}

func createContainer(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req createReq
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
			return
		}
		if req.Image == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "image is required"})
			return
		}
		portBindings, _, err := parsePorts(req.Ports)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid ports: " + err.Error()})
			return
		}
		ctx, cancel := d.timeoutCtx()
		defer cancel()

		restart := containertypes.RestartPolicyMode(req.Restart)
		if restart == "" {
			restart = containertypes.RestartPolicyUnlessStopped
		}
		hostCfg := &containertypes.HostConfig{
			PortBindings:  portBindings,
			Binds:         req.Volumes,
			Privileged:    req.Privileged,
			RestartPolicy: containertypes.RestartPolicy{Name: restart},
		}
		if req.NetworkMode != "" && req.NetworkMode != "default" {
			hostCfg.NetworkMode = containertypes.NetworkMode(req.NetworkMode)
		}
		netCfg := &network.NetworkingConfig{}
		cfg := &containertypes.Config{Image: req.Image, Cmd: req.Cmd, Env: req.Env}

		resp, err := d.cli.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, req.Name)
		if err != nil && (strings.Contains(err.Error(), "No such image") || strings.Contains(err.Error(), "image pull")) {
			// image missing: pull once then retry
			pullCtx, pc := context.WithTimeout(d.ctx, 900*time.Second)
			defer pc()
			r, perr := d.cli.ImagePull(pullCtx, req.Image, image.PullOptions{})
			if perr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "image pull failed: " + perr.Error()})
				return
			}
			drainAndClose(r)
			resp, err = d.cli.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, req.Name)
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if err := d.cli.ContainerStart(ctx, resp.ID, containertypes.StartOptions{}); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "created but start failed: " + err.Error(), "id": resp.ID})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "id": resp.ID[:12]})
	}
}

func parsePorts(list []string) (nat.PortMap, nat.PortSet, error) {
	bindings := nat.PortMap{}
	exposed := nat.PortSet{}
	for _, p := range list {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		// forms: 8080:80, 8080:80/udp, 127.0.0.1:8080:80
		parts := strings.Split(p, ":")
		proto := "tcp"
		if strings.HasSuffix(parts[len(parts)-1], "/udp") {
			proto = "udp"
			parts[len(parts)-1] = strings.TrimSuffix(parts[len(parts)-1], "/udp")
		}
		var hostPort, containerPort string
		switch len(parts) {
		case 1:
			containerPort, hostPort = parts[0], parts[0]
		case 2:
			hostPort, containerPort = parts[0], parts[1]
		case 3:
			hostPort, containerPort = parts[1], parts[2]
		default:
			return nil, nil, fmt.Errorf("cannot parse %q", p)
		}
		nport, err := nat.NewPort(proto, containerPort)
		if err != nil {
			return nil, nil, err
		}
		if _, err := strconv.ParseUint(hostPort, 10, 16); err != nil {
			return nil, nil, fmt.Errorf("invalid host port: %s", hostPort)
		}
		bindings[nport] = append(bindings[nport], nat.PortBinding{HostPort: hostPort})
		exposed[nport] = struct{}{}
	}
	return bindings, exposed, nil
}

func drainAndClose(r io.ReadCloser) {
	_, _ = io.Copy(io.Discard, r)
	_ = r.Close()
}

// ---------- images ----------

type imageItem struct {
	ID         string   `json:"id"`
	Tags       []string `json:"tags"`
	Created    int64    `json:"created"`
	Size       int64    `json:"size"`
	SharedSize int64    `json:"sharedSize"`
}

func listImages(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		list, err := d.cli.ImageList(ctx, image.ListOptions{All: false})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		items := make([]imageItem, 0, len(list))
		for _, im := range list {
			id := im.ID
			if strings.HasPrefix(id, "sha256:") {
				id = id[7:19]
			}
			items = append(items, imageItem{
				ID: id, Tags: im.RepoTags, Created: im.Created,
				Size: im.Size, SharedSize: im.SharedSize,
			})
		}
		c.JSON(http.StatusOK, items)
	}
}

func pullImage(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Image string `json:"image"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || body.Image == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "image name required"})
			return
		}
		ctx, cancel := context.WithTimeout(d.ctx, 900*time.Second)
		defer cancel()
		reader, err := d.cli.ImagePull(ctx, body.Image, image.PullOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer reader.Close()
		drainAndClose(reader)
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func removeImage(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		_, err := d.cli.ImageRemove(ctx, c.Param("id"), image.RemoveOptions{Force: true})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

// ---------- networks / volumes ----------

func listNetworks(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		list, err := d.cli.NetworkList(ctx, network.ListOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func listVolumes(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		list, err := d.cli.VolumeList(ctx, volumetypes.ListOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list.Volumes)
	}
}

func removeVolume(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		if err := d.cli.VolumeRemove(ctx, c.Param("name"), true); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

// ---------- system ----------

func systemInfo(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := d.timeoutCtx()
		defer cancel()
		info, err := d.cli.Info(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		ver, _ := d.cli.ServerVersion(ctx)
		c.JSON(http.StatusOK, gin.H{
			"containers":        info.Containers,
			"containersRunning": info.ContainersRunning,
			"images":            info.Images,
			"operatingSystem":   info.OperatingSystem,
			"osType":            info.OSType,
			"arch":              info.Architecture,
			"kernelVersion":     info.KernelVersion,
			"name":              info.Name,
			"version":           ver.Version,
		})
	}
}

func systemStats(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		out := gin.H{}
		if v, err := mem.VirtualMemory(); err == nil {
			out["memTotal"] = v.Total
			out["memUsed"] = v.Used
			out["memPercent"] = float64(int(v.UsedPercent*10)/10)
		}
		if p, err := disk.Usage("/"); err == nil {
			out["diskTotal"] = p.Total
			out["diskUsed"] = p.Used
			out["diskPercent"] = float64(int(p.UsedPercent*10)/10)
		}
		if s, err := cpuPercent(); err == nil {
			out["cpuPercent"] = s
		}
		c.JSON(http.StatusOK, out)
	}
}

// cpuPercent samples twice (~300ms) to compute CPU usage.
func cpuPercent() (float64, error) {
	t1, err := cpu.Times(false)
	if err != nil || len(t1) == 0 {
		return 0, err
	}
	time.Sleep(300 * time.Millisecond)
	t2, err := cpu.Times(false)
	if err != nil || len(t2) == 0 {
		return 0, err
	}
	idleDelta := t2[0].Idle - t1[0].Idle
	totalDelta := idleDelta + (t2[0].User - t1[0].User) + (t2[0].System - t1[0].System) +
		(t2[0].Iowait - t1[0].Iowait) + (t2[0].Irq - t1[0].Irq) + (t2[0].Softirq - t1[0].Softirq) +
		(t2[0].Steal - t1[0].Steal)
	if totalDelta <= 0 {
		return 0, nil
	}
	v := (totalDelta - idleDelta) / totalDelta * 100
	return float64(int(v*10)/10), nil
}

// ---------- 主题 ----------

// getTheme 公开接口：登录页也需要主题（登录背景图）。
func getTheme(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, cfg.GetTheme())
	}
}

// saveTheme 保存主题配置（需登录）。
func saveTheme(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		var t config.Theme
		if err := c.ShouldBindJSON(&t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
			return
		}
		if t.LoginBg != "" && !(strings.HasPrefix(t.LoginBg, "http://") ||
			strings.HasPrefix(t.LoginBg, "https://") || strings.HasPrefix(t.LoginBg, "/")) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "背景图地址无效（需 http(s):// 或 / 开头）"})
			return
		}
		if err := cfg.UpdateTheme(t); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, cfg.GetTheme())
	}
}

// uploadLoginBg 上传登录页背景图，存到 <数据目录>/theme/login-bg.<ext>。
func uploadLoginBg(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 4<<20))
		if err != nil || len(body) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无图片数据（最大 4MB）"})
			return
		}
		ext := ".png"
		switch c.ContentType() {
		case "image/jpeg", "image/jpg":
			ext = ".jpg"
		case "image/gif":
			ext = ".gif"
		case "image/webp":
			ext = ".webp"
		}
		dir := filepath.Join(cfg.DataDir, "theme")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		// 清理旧背景文件，避免遗留
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), "login-bg") {
					_ = os.Remove(filepath.Join(dir, e.Name()))
				}
			}
		}
		name := "login-bg" + ext
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		t := cfg.GetTheme()
		t.LoginBg = "/theme/" + name + "?v=" + strconv.FormatInt(time.Now().Unix(), 10)
		if err := cfg.UpdateTheme(t); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, cfg.GetTheme())
	}
}