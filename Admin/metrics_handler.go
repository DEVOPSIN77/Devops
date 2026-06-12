package admin

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/api"
	prometheusv1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"
)

// MetricsHandler предоставляет API для встроенных графиков в
// админ-панели — без необходимости заходить в Grafana.
type MetricsHandler struct {
	promAPI prometheusv1.API
}

// NewMetricsHandler создаёт обработчик, подключённый к Prometheus.
// promURL пример: "http://prometheus-operated.monitoring.svc:9090"
func NewMetricsHandler(promURL string) (*MetricsHandler, error) {
	client, err := api.NewClient(api.Config{Address: promURL})
	if err != nil {
		return nil, err
	}
	return &MetricsHandler{promAPI: prometheusv1.NewAPI(client)}, nil
}

// predefinedQueries — готовые PromQL-запросы для главных карточек
// админ-панели.
var predefinedQueries = map[string]string{
	"active_students_total": `sum(business_daily_active_students)`,
	"active_students_by_group": `sum(business_daily_active_students) by (group_id)`,
	"monthly_active_students": `sum(business_monthly_active_students)`,
	"total_projects_created": `sum(student_projects_created_total)`,
	"running_projects_by_group": `sum(student_running_projects_total) by (group_id)`,
	"error_rate_1h": `sum(rate(api_http_requests_total{status_code=~"5.."}[1h])) / sum(rate(api_http_requests_total[1h]))`,
	"p95_latency_5m": `histogram_quantile(0.95, sum(rate(api_http_request_duration_seconds_bucket[5m])) by (le))`,
	"first_attempt_success_rate": `sum(rate(business_first_attempt_success_total[1h])) / sum(rate(student_projects_started_total[1h]))`,
	"top_students_week": `topk(10, sum(increase(student_actions_total[7d])) by (student_id, group_id))`,
	"top_disk_usage": `topk(20, business_student_disk_usage_bytes)`,
	"avg_startup_by_group": `avg(rate(student_project_startup_duration_seconds_sum[1h]) / rate(student_project_startup_duration_seconds_count[1h])) by (group_id)`,
	"logger_buffer_status": `logger_kim_buffer_size`,
	"logger_dropped_rate": `rate(logger_kim_dropped_events_total[5m])`,
}

// GetDashboardMetrics возвращает JSON со всеми ключевыми метриками
// для отображения карточек на главной странице админ-панели.
// GET /admin/api/metrics/dashboard
func (h *MetricsHandler) GetDashboardMetrics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	results := make(map[string]interface{})

	for name, query := range predefinedQueries {
		val, _, err := h.promAPI.Query(ctx, query, time.Now())
		if err != nil {
			log.Printf("prometheus query %q failed: %v", name, err)
			results[name] = nil
			continue
		}
		results[name] = formatVector(val)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

// GetMetricRange выполняет произвольный range-query, удобно для
// построения графиков на фронтенде (Chart.js / Recharts).
// GET /admin/api/metrics/range?query=...&start=...&end=...&step=15s
func (h *MetricsHandler) GetMetricRange(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := q.Get("query")
	if query == "" {
		http.Error(w, "missing query param", http.StatusBadRequest)
		return
	}

	end := time.Now()
	start := end.Add(-1 * time.Hour)
	step := 15 * time.Second

	if v := q.Get("start"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			start = t
		}
	}
	if v := q.Get("end"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			end = t
		}
	}
	if v := q.Get("step"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			step = d
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	val, _, err := h.promAPI.QueryRange(ctx, query, prometheusv1.Range{
		Start: start,
		End:   end,
		Step:  step,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(formatMatrix(val))
}

// ============================================================
// WebSocket streaming для realtime-обновлений (карточки активных
// сессий, активных проектов, ошибок за последние секунды).
// ============================================================

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true }, // настройте под свой CORS
}

// StreamMetrics открывает WebSocket и каждые 5 секунд отправляет
// снимок ключевых realtime-метрик.
// GET /admin/api/metrics/stream (upgrade to ws)
func (h *MetricsHandler) StreamMetrics(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	ctx := r.Context()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			snapshot := h.realtimeSnapshot(ctx)
			if err := conn.WriteJSON(snapshot); err != nil {
				return
			}
		}
	}
}

func (h *MetricsHandler) realtimeSnapshot(ctx context.Context) map[string]interface{} {
	queries := map[string]string{
		"active_projects": `sum(student_running_projects_total)`,
		"active_sessions": `sum(api_active_sessions_total)`,
		"errors_last_5m":  `sum(increase(student_project_errors_total[5m]))`,
		"requests_per_sec": `sum(rate(api_http_requests_total[1m]))`,
	}

	out := make(map[string]interface{})
	for name, query := range queries {
		val, _, err := h.promAPI.Query(ctx, query, time.Now())
		if err != nil {
			out[name] = nil
			continue
		}
		out[name] = formatVector(val)
	}
	out["timestamp"] = time.Now().Unix()
	return out
}

// ============================================================
// Helpers: преобразование model.Value в простой JSON
// ============================================================

func formatVector(val model.Value) interface{} {
	vec, ok := val.(model.Vector)
	if !ok {
		return val.String()
	}

	out := make([]map[string]interface{}, 0, len(vec))
	for _, sample := range vec {
		entry := map[string]interface{}{
			"value": float64(sample.Value),
		}
		for k, v := range sample.Metric {
			entry[string(k)] = string(v)
		}
		out = append(out, entry)
	}
	return out
}

func formatMatrix(val model.Value) interface{} {
	mat, ok := val.(model.Matrix)
	if !ok {
		return val.String()
	}

	out := make([]map[string]interface{}, 0, len(mat))
	for _, series := range mat {
		points := make([][2]interface{}, 0, len(series.Values))
		for _, p := range series.Values {
			points = append(points, [2]interface{}{p.Timestamp.Unix(), float64(p.Value)})
		}
		entry := map[string]interface{}{
			"labels": series.Metric,
			"points": points,
		}
		out = append(out, entry)
	}
	return out
}

// RegisterRoutes регистрирует все эндпоинты метрик в роутере.
func (h *MetricsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/api/metrics/dashboard", h.GetDashboardMetrics)
	mux.HandleFunc("/admin/api/metrics/range", h.GetMetricRange)
	mux.HandleFunc("/admin/api/metrics/stream", h.StreamMetrics)
}
