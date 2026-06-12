package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HttpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "api_http_requests_total",
			Help: "Total HTTP requests count",
		},
		[]string{"method", "endpoint", "status_code", "student_group"},
	)

	HttpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "api_http_request_duration_seconds",
			Help:    "HTTP request latency",
			Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 2, 5, 10},
		},
		[]string{"method", "endpoint"},
	)

	ActiveSessions = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "api_active_sessions_total",
			Help: "Number of active student sessions",
		},
		[]string{"group_id"},
	)

	LoginAttempts = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "api_login_attempts_total",
			Help: "Login attempts count",
		},
		[]string{"status"},
	)

	ProjectsCreated = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "student_projects_created_total",
			Help: "Total projects created",
		},
		[]string{"student_id", "group_id", "template"},
	)

	ProjectsStarted = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "student_projects_started_total",
			Help: "Projects started count",
		},
		[]string{"student_id", "group_id"},
	)

	ProjectStartupDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "student_project_startup_duration_seconds",
			Help:    "Time from start command to ready state",
			Buckets: []float64{5, 10, 20, 30, 45, 60, 90, 120},
		},
		[]string{"template", "group_id"},
	)

	RunningProjects = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "student_running_projects_total",
			Help: "Currently running projects",
		},
		[]string{"group_id"},
	)

	ProjectErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "student_project_errors_total",
			Help: "Project errors count",
		},
		[]string{"error_type", "group_id"},
	)

	StudentActionsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "student_actions_total",
			Help: "All tracked student actions",
		},
		[]string{"student_id", "group_id", "action_type"},
	)

	AdminLoginAttempts = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "admin_login_attempts_total",
			Help: "Admin login attempts",
		},
		[]string{"status"},
	)

	AdminConfigChanges = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "admin_config_changes_total",
			Help: "Configuration changes made via admin panel",
		},
		[]string{"section", "admin_id"},
	)

	AdminExportRequests = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "admin_export_requests_total",
			Help: "Data export requests",
		},
		[]string{"export_type", "admin_id"},
	)

	DailyActiveStudents = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "business_daily_active_students",
			Help: "Students with any activity in last 24h",
		},
		[]string{"group_id"},
	)

	MonthlyActiveStudents = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "business_monthly_active_students",
			Help: "Students with any activity in last 30d",
		},
		[]string{"group_id"},
	)

	StudentSessionDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "business_student_session_duration_seconds",
			Help:    "Duration of student sessions",
			Buckets: []float64{60, 300, 600, 1800, 3600, 7200, 14400},
		},
		[]string{"group_id"},
	)

	StudentDiskUsage = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "business_student_disk_usage_bytes",
			Help: "Disk usage per student",
		},
		[]string{"student_id", "group_id"},
	)

	StudentCPUUsage = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "business_student_cpu_usage_cores",
			Help: "CPU usage per student",
		},
		[]string{"student_id", "group_id"},
	)

	StudentMemoryUsage = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "business_student_memory_usage_bytes",
			Help: "Memory usage per student",
		},
		[]string{"student_id", "group_id"},
	)

	StudentProjectCount = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "business_student_projects_total",
			Help: "Total projects per student",
		},
		[]string{"student_id", "group_id"},
	)

	FirstAttemptSuccess = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "business_first_attempt_success_total",
			Help: "Projects that started successfully on first attempt",
		},
		[]string{"group_id", "template"},
	)

	ProjectResourceEfficiency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "business_project_resource_efficiency_ratio",
			Help:    "Actual usage vs requested resources",
			Buckets: []float64{0.1, 0.3, 0.5, 0.7, 0.9, 1.0, 1.2, 1.5},
		},
		[]string{"resource_type", "student_id"},
	)

	LoggerEventsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "logger_kim_events_total",
			Help: "Total log events processed",
		},
		[]string{"level", "service", "handler"},
	)

	LoggerBufferSize = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "logger_kim_buffer_size",
			Help: "Current buffer size in async handler",
		},
		[]string{"service"},
	)

	LoggerDroppedEvents = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "logger_kim_dropped_events_total",
			Help: "Events dropped due to buffer full",
		},
		[]string{"service", "handler"},
	)

	OpenSearchSendLatency = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "logger_kim_opensearch_send_duration_seconds",
			Help:    "OpenSearch bulk send latency",
			Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 2, 5},
		},
	)

	OpenSearchSendErrors = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "logger_kim_opensearch_send_errors_total",
			Help: "OpenSearch send errors count",
		},
	)
)

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		wrapped := &responseWriter{ResponseWriter: w, statusCode: 200}

		next.ServeHTTP(wrapped, r)

		duration := time.Since(start).Seconds()

		groupID := "unknown"
		if ctxGroup, ok := r.Context().Value("group_id").(string); ok && ctxGroup != "" {
			groupID = ctxGroup
		}

		HttpRequestsTotal.WithLabelValues(
			r.Method,
			r.URL.Path,
			strconv.Itoa(wrapped.statusCode),
			groupID,
		).Inc()

		HttpRequestDuration.WithLabelValues(
			r.Method,
			r.URL.Path,
		).Observe(duration)
	})
}
