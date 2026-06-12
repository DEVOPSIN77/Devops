package auth

import "github.com/prometheus/client_golang/prometheus"

var (
	loginAttempts = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_login_attempts_total",
			Help: "Total login attempts",
		},
		[]string{"result", "role"},
	)

	failedLoginTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_failed_login_total",
			Help: "Failed login attempts per user",
		},
		[]string{"username", "role"},
	)

	loginDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "auth_login_duration_seconds",
			Help:    "Login request duration",
			Buckets: []float64{0.1, 0.5, 1, 2, 5},
		},
		[]string{"username"},
	)

	activeSessionsGauge = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "auth_active_sessions_total",
			Help: "Currently active sessions",
		},
		[]string{"role"},
	)

	authFailures = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_middleware_failures_total",
			Help: "Auth middleware failures",
		},
		[]string{"reason"},
	)

	authDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "auth_middleware_duration_seconds",
			Help:    "Auth middleware processing time",
			Buckets: []float64{0.001, 0.005, 0.01, 0.05, 0.1},
		},
		[]string{"role"},
	)

	refreshSuccess = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_refresh_token_success_total",
			Help: "Successful token refreshes",
		},
		[]string{"role"},
	)

	refreshFailures = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_refresh_token_failures_total",
			Help: "Failed token refreshes",
		},
		[]string{"reason"},
	)

	logoutTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_logout_total",
			Help: "Total logouts",
		},
		[]string{"role"},
	)

	totalUsers = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "auth_total_users",
			Help: "Total registered users",
		},
	)

	lockedAccounts = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "auth_locked_accounts_total",
			Help: "Currently locked accounts",
		},
	)

	passwordChanges = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_password_changes_total",
			Help: "Total password changes",
		},
		[]string{"role"},
	)

	sessionRevocations = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "auth_session_revocations_total",
			Help: "Total session revocations",
		},
		[]string{"role"},
	)
)

func init() {
	prometheus.MustRegister(loginAttempts)
	prometheus.MustRegister(failedLoginTotal)
	prometheus.MustRegister(loginDuration)
	prometheus.MustRegister(activeSessionsGauge)
	prometheus.MustRegister(authFailures)
	prometheus.MustRegister(authDuration)
	prometheus.MustRegister(refreshSuccess)
	prometheus.MustRegister(refreshFailures)
	prometheus.MustRegister(logoutTotal)
	prometheus.MustRegister(totalUsers)
	prometheus.MustRegister(lockedAccounts)
	prometheus.MustRegister(passwordChanges)
	prometheus.MustRegister(sessionRevocations)
}
