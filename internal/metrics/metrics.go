// Package metrics declares Tailbee's own Prometheus metrics.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

var (
	Registry = prometheus.NewRegistry()

	IngestLines = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tailbee_ingest_lines_total", Help: "Log lines ingested, by level.",
	}, []string{"level"})
	IngestBytes = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "tailbee_ingest_bytes_total", Help: "Raw log bytes ingested.",
	})
	IngestQueueDepth = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "tailbee_ingest_queue_depth", Help: "Lines waiting to be parsed.",
	})
	IngestBatchSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: "tailbee_ingest_batch_write_seconds", Help: "Time to persist one batch.",
		Buckets: prometheus.ExponentialBuckets(0.001, 2, 14),
	})
	IngestWriteErrors = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "tailbee_ingest_write_errors_total", Help: "Batches that failed to persist.",
	})
	StreamDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "tailbee_stream_dropped_lines_total", Help: "Lines dropped for slow live-tail subscribers.",
	})
	StreamSubscribers = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "tailbee_stream_subscribers", Help: "Active live-tail subscribers.",
	})
	DockerReaders = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "tailbee_docker_log_readers", Help: "Containers currently being tailed.",
	})
	StorageBytes = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "tailbee_storage_bytes", Help: "Bytes used by the data directory.",
	})
	SearchSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: "tailbee_search_seconds", Help: "Search latency.",
		Buckets: prometheus.ExponentialBuckets(0.001, 2, 14),
	})
)

func init() {
	Registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		IngestLines, IngestBytes, IngestQueueDepth, IngestBatchSeconds, IngestWriteErrors,
		StreamDropped, StreamSubscribers, DockerReaders, StorageBytes, SearchSeconds,
	)
}
