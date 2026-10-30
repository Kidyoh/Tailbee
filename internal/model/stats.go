package model

import "time"

// Stats is one resource sample of a container, as docker stats shows it.
type Stats struct {
	TS       time.Time `json:"ts"`
	CPU      float64   `json:"cpu" doc:"Percent of one CPU core (200 = two cores busy)"`
	Mem      uint64    `json:"mem" doc:"Bytes in use, without the page cache"`
	MemLimit uint64    `json:"memLimit" doc:"The container's memory limit, or the host's memory"`
	NetRx    uint64    `json:"netRx" doc:"Bytes received since the container started"`
	NetTx    uint64    `json:"netTx" doc:"Bytes sent since the container started"`
	BlkRead  uint64    `json:"blkRead" doc:"Bytes read from disk since the container started"`
	BlkWrite uint64    `json:"blkWrite" doc:"Bytes written to disk since the container started"`
	PIDs     uint64    `json:"pids"`
}

// Capacity is a host's CPUs and memory.
type Capacity struct {
	Host string `json:"host"`
	CPUs int    `json:"cpus"`
	Mem  uint64 `json:"mem"`
}
