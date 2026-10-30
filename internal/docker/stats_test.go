package docker

import (
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
)

func TestToStats(t *testing.T) {
	var s container.StatsResponse
	s.Read = time.Unix(100, 0)
	s.CPUStats.CPUUsage.TotalUsage, s.PreCPUStats.CPUUsage.TotalUsage = 3_000_000_000, 1_000_000_000
	s.CPUStats.SystemUsage, s.PreCPUStats.SystemUsage = 20_000_000_000, 12_000_000_000
	s.CPUStats.OnlineCPUs = 4
	s.MemoryStats.Usage, s.MemoryStats.Limit = 300<<20, 1<<30
	s.MemoryStats.Stats = map[string]uint64{"inactive_file": 100 << 20}
	s.Networks = map[string]container.NetworkStats{"eth0": {RxBytes: 10, TxBytes: 20}, "eth1": {RxBytes: 1, TxBytes: 2}}
	s.BlkioStats.IoServiceBytesRecursive = []container.BlkioStatEntry{{Op: "read", Value: 5}, {Op: "Write", Value: 7}, {Op: "read", Value: 1}}
	s.PidsStats.Current = 12
	got := ToStats(s)
	// 2e9 of 8e9 system ns over 4 CPUs: one core busy = 100%.
	if got.CPU != 100 || got.Mem != 200<<20 || got.MemLimit != 1<<30 || got.NetRx != 11 || got.NetTx != 22 || got.BlkRead != 6 || got.BlkWrite != 7 || got.PIDs != 12 {
		t.Fatalf("%+v", got)
	}
	// First sample (no previous): no CPU figure rather than a bogus one.
	s.PreCPUStats = container.CPUStats{}
	s.PreCPUStats.CPUUsage.TotalUsage = 5_000_000_000
	if ToStats(s).CPU != 0 {
		t.Fatal("cpu without a valid previous sample")
	}
}
