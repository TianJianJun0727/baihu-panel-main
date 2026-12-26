package services

import (
	"runtime"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

type HostMetrics struct {
	CPUPercent float64
	VMem       *mem.VirtualMemoryStat
	DiskUsage  *disk.UsageStat
	HostInfo   *host.InfoStat
}

type MonitorService struct {
	hostMu     sync.RWMutex
	lastUpdate time.Time
	metrics    HostMetrics
}

var (
	monitorServiceInstance *MonitorService
	monitorServiceOnce     sync.Once
)

// GetMonitorService 获取系统监控服务单例
func GetMonitorService() *MonitorService {
	monitorServiceOnce.Do(func() {
		monitorServiceInstance = &MonitorService{}
	})
	return monitorServiceInstance
}

// GetHostMetrics 获取并返回物理机状态（带有缓存）
func (ms *MonitorService) GetHostMetrics() HostMetrics {
	ms.hostMu.Lock()
	defer ms.hostMu.Unlock()

	// 缓存 2 秒
	if time.Since(ms.lastUpdate) < 2*time.Second && ms.metrics.VMem != nil {
		return ms.metrics
	}

	cpuPercents, _ := cpu.Percent(0, false)
	if len(cpuPercents) > 0 {
		ms.metrics.CPUPercent = cpuPercents[0]
	}
	ms.metrics.VMem, _ = mem.VirtualMemory()
	ms.metrics.DiskUsage, _ = disk.Usage("/")
	ms.metrics.HostInfo, _ = host.Info()
	ms.lastUpdate = time.Now()

	// 提供默认值防空指针
	if ms.metrics.VMem == nil {
		ms.metrics.VMem = &mem.VirtualMemoryStat{}
	}
	if ms.metrics.DiskUsage == nil {
		ms.metrics.DiskUsage = &disk.UsageStat{}
	}
	if ms.metrics.HostInfo == nil {
		ms.metrics.HostInfo = &host.InfoStat{}
	}

	return ms.metrics
}

type RuntimeMetrics struct {
	NumGoroutine int
	MemStats     runtime.MemStats
}

var (
	runtimeMu     sync.RWMutex
	lastRuntime   time.Time
	cachedRuntime RuntimeMetrics
)

// GetRuntimeMetrics 获取 Go 运行时指标（缓存 2 秒，防止高并发下频繁触发 STW）
func (ms *MonitorService) GetRuntimeMetrics() RuntimeMetrics {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()

	if time.Since(lastRuntime) < 2*time.Second && cachedRuntime.NumGoroutine > 0 {
		return cachedRuntime
	}

	cachedRuntime.NumGoroutine = runtime.NumGoroutine()
	runtime.ReadMemStats(&cachedRuntime.MemStats)
	lastRuntime = time.Now()

	return cachedRuntime
}
