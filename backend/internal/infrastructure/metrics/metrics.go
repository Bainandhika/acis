package metrics

import (
	"database/sql"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_http_requests_total",
			Help: "Total HTTP requests served by route pattern and status code.",
		},
		[]string{"method", "route", "status"},
	)

	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "acis_http_request_duration_seconds",
			Help:    "HTTP request latency distribution in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "route"},
	)

	GRPCRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_grpc_requests_total",
			Help: "Total gRPC requests by role (server/client), method, and status code.",
		},
		[]string{"role", "method", "code"},
	)

	GRPCRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "acis_grpc_request_duration_seconds",
			Help:    "gRPC request latency distribution in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"role", "method"},
	)

	RedisCacheHitsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_redis_cache_hits_total",
			Help: "Total Redis Cache-Aside hits.",
		},
		[]string{"cache"},
	)

	RedisCacheMissesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_redis_cache_misses_total",
			Help: "Total Redis Cache-Aside misses.",
		},
		[]string{"cache"},
	)

	RedisCacheErrorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_redis_cache_errors_total",
			Help: "Total Redis errors triggering fail-open PostgreSQL fallback.",
		},
		[]string{"cache"},
	)

	OutboxPublishedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_outbox_published_total",
			Help: "Total outbox events published to Apache Kafka.",
		},
		[]string{"event_type"},
	)

	OutboxFailedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_outbox_failed_total",
			Help: "Total outbox publish failures.",
		},
		[]string{"event_type"},
	)

	OutboxCleanedTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "acis_outbox_cleaned_total",
			Help: "Total sent outbox rows cleaned up after retention period.",
		},
	)

	KafkaConsumedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_kafka_consumed_total",
			Help: "Total Kafka domain events processed by acis_worker.",
		},
		[]string{"event_type", "status"},
	)

	KafkaDedupSkippedTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "acis_kafka_dedup_skipped_total",
			Help: "Total duplicate Kafka events skipped via Redis SETNX idempotency.",
		},
	)

	KafkaDLQTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "acis_kafka_dlq_total",
			Help: "Total poison-pill events routed to the Dead-Letter Queue.",
		},
		[]string{"reason"},
	)
)

// DBPoolCollector exposes sql.DBStats for userDB and adminDB pools to Prometheus.
type DBPoolCollector struct {
	pools map[string]*sql.DB
	open  *prometheus.Desc
	inUse *prometheus.Desc
	idle  *prometheus.Desc
}

var dbCollectorOnce sync.Once

// RegisterDBPools registers Prometheus gauges for named PostgreSQL pools once.
func RegisterDBPools(pools map[string]*sql.DB) {
	dbCollectorOnce.Do(func() {
		prometheus.MustRegister(&DBPoolCollector{
			pools: pools,
			open: prometheus.NewDesc(
				"acis_db_pool_open_connections",
				"Current number of open connections in the PostgreSQL pool.",
				[]string{"pool"}, nil,
			),
			inUse: prometheus.NewDesc(
				"acis_db_pool_in_use_connections",
				"Current number of in-use connections in the PostgreSQL pool.",
				[]string{"pool"}, nil,
			),
			idle: prometheus.NewDesc(
				"acis_db_pool_idle_connections",
				"Current number of idle connections in the PostgreSQL pool.",
				[]string{"pool"}, nil,
			),
		})
	})
}

func (c *DBPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.open
	ch <- c.inUse
	ch <- c.idle
}

func (c *DBPoolCollector) Collect(ch chan<- prometheus.Metric) {
	for name, db := range c.pools {
		if db == nil {
			continue
		}
		stats := db.Stats()
		ch <- prometheus.MustNewConstMetric(c.open, prometheus.GaugeValue, float64(stats.OpenConnections), name)
		ch <- prometheus.MustNewConstMetric(c.inUse, prometheus.GaugeValue, float64(stats.InUse), name)
		ch <- prometheus.MustNewConstMetric(c.idle, prometheus.GaugeValue, float64(stats.Idle), name)
	}
}
