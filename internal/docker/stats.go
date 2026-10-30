package docker

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/kidyoh/tailbee/internal/model"
)

// sample streams a running container's resource usage (Docker sends one sample a second)
// and passes one on every StatsEvery, until ctx ends (the container stopped).
func (w *Watcher) sample(ctx context.Context, c model.Container, ss StatsSink) {
	res, err := w.cli.ContainerStats(ctx, c.ID, client.ContainerStatsOptions{Stream: true})
	if err != nil {
		if ctx.Err() == nil {
			w.log.Debug("docker: no stats", "name", c.Name, "err", err)
		}
		return
	}
	defer res.Body.Close()
	dec := json.NewDecoder(res.Body)
	var last time.Time
	for {
		var s container.StatsResponse
		if err := dec.Decode(&s); err != nil {
			return
		}
		if s.Read.IsZero() || s.Read.Sub(last) < w.opts.StatsEvery-500*time.Millisecond {
			continue
		}
		last = s.Read
		ss.Stats(c.SourceID, ToStats(s))
	}
}

// ToStats converts Docker's sample the way docker stats does: CPU from the change since
// the previous sample, memory without the page cache.
func ToStats(s container.StatsResponse) model.Stats {
	out := model.Stats{TS: s.Read, MemLimit: s.MemoryStats.Limit, PIDs: s.PidsStats.Current}
	cpuDelta := float64(s.CPUStats.CPUUsage.TotalUsage) - float64(s.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(s.CPUStats.SystemUsage) - float64(s.PreCPUStats.SystemUsage)
	online := float64(s.CPUStats.OnlineCPUs)
	if online == 0 {
		online = float64(len(s.CPUStats.CPUUsage.PercpuUsage))
	}
	if cpuDelta > 0 && sysDelta > 0 {
		out.CPU = cpuDelta / sysDelta * online * 100
	}
	mem := s.MemoryStats.Usage
	cache := s.MemoryStats.Stats["inactive_file"]                // cgroup v2
	if v, ok := s.MemoryStats.Stats["total_inactive_file"]; ok { // cgroup v1
		cache = v
	}
	if cache < mem {
		mem -= cache
	}
	out.Mem = mem
	for _, n := range s.Networks {
		out.NetRx += n.RxBytes
		out.NetTx += n.TxBytes
	}
	for _, e := range s.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(e.Op) {
		case "read":
			out.BlkRead += e.Value
		case "write":
			out.BlkWrite += e.Value
		}
	}
	return out
}
