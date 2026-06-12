Нужно спроектировать **полную платформу с аутентификацией** для 120 студентов (4 группы по 30 человек) на Kubernetes с использованием готового логгера `logger_kim`, системой метрик (Prometheus/Grafana) и OpenSearch для логов.

## Ключевое требование: безопасная аутентификация с логинами и паролями

### 1. Система аутентификации:

**Поддерживаемые роли:**
- `super_admin` (полный доступ)
- `admin` (управление группами, просмотр всех студентов)
- `teacher` (просмотр своих групп, без управления системой)
- `student` (только свои проекты)
- `auditor` (только чтение логов и метрик, без действий)

**Функциональность:**
- Регистрация студентов (только через админа)
- Смена пароля (студент/админ)
- Сброс пароля (админ → студент)
- Двухфакторная аутентификация (опционально, для админов)
- Сессии с refresh токенами (JWT + Redis)
- Блокировка аккаунта после N неудачных попыток
- Ограничение сессий (макс 2 активные сессии на студента)

### 2. Технический стек аутентификации:

```yaml
Components:
├── JWT (access + refresh tokens)
├── Redis (session storage, blacklist)
├── bcrypt (password hashing, cost=12)
├── PostgreSQL (users, roles, permissions)
├── OAuth2 (опционально: Google/GitHub для студентов)
└── Rate limiting (per user, per IP)
3. Структура базы данных:
sql
-- Users table
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(50) UNIQUE NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role VARCHAR(20) NOT NULL, -- super_admin, admin, teacher, student, auditor
    group_id INTEGER REFERENCES groups(id),
    is_active BOOLEAN DEFAULT true,
    is_locked BOOLEAN DEFAULT false,
    locked_until TIMESTAMP,
    failed_login_attempts INTEGER DEFAULT 0,
    last_login_at TIMESTAMP,
    last_login_ip INET,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    deleted_at TIMESTAMP -- soft delete
);

-- Groups table
CREATE TABLE groups (
    id SERIAL PRIMARY KEY,
    name VARCHAR(50) NOT NULL,
    teacher_id UUID REFERENCES users(id),
    max_students INTEGER DEFAULT 30,
    quota_disk_gb INTEGER DEFAULT 1,
    quota_max_projects INTEGER DEFAULT 5,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Sessions table (Redis + PostgreSQL backup)
CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    access_token VARCHAR(500) NOT NULL,
    refresh_token VARCHAR(500) NOT NULL,
    user_agent TEXT,
    ip_address INET,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    revoked_at TIMESTAMP -- для инвалидации
);

-- Password reset tokens
CREATE TABLE password_resets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    token VARCHAR(255) UNIQUE NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    used_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Audit log (для sensitive действий)
CREATE TABLE audit_logs (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID REFERENCES users(id),
    action VARCHAR(100) NOT NULL, -- login, logout, password_change, role_change, etc
    details JSONB,
    ip_address INET,
    user_agent TEXT,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Indexes
CREATE INDEX idx_users_username ON users(username);
CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_role ON users(role);
CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_refresh_token ON sessions(refresh_token);
CREATE INDEX idx_audit_logs_user_id ON audit_logs(user_id);
CREATE INDEX idx_audit_logs_created_at ON audit_logs(created_at);
4. Go реализация аутентификации:
go
// auth/service.go
package auth

import (
    "context"
    "errors"
    "time"
    "github.com/golang-jwt/jwt/v5"
    "golang.org/x/crypto/bcrypt"
    "github.com/redis/go-redis/v9"
)

type AuthService struct {
    db       *sql.DB
    redis    *redis.Client
    logger   logger_kim.Logger
    config   AuthConfig
}

type AuthConfig struct {
    JWTSecret          string
    AccessTokenTTL     time.Duration // 15 minutes
    RefreshTokenTTL    time.Duration // 7 days
    MaxLoginAttempts   int           // 5
    LockoutDuration    time.Duration // 15 minutes
    MaxActiveSessions  int           // 2
}

type Claims struct {
    UserID    string `json:"user_id"`
    Username  string `json:"username"`
    Role      string `json:"role"`
    GroupID   *int   `json:"group_id,omitempty"`
    jwt.RegisteredClaims
}

// Login handler with metrics and logging
func (s *AuthService) Login(ctx context.Context, req LoginRequest) (*LoginResponse, error) {
    start := time.Now()
    defer func() {
        // Метрика: время логина
        loginDuration.WithLabelValues(req.Username).Observe(time.Since(start).Seconds())
    }()
    
    // Логируем попытку входа
    s.logger.Info("login attempt",
        "username", req.Username,
        "ip", req.IP,
        "user_agent", req.UserAgent,
    )
    
    // 1. Проверка на блокировку
    user, err := s.getUserByUsername(ctx, req.Username)
    if err != nil {
        s.logger.Warn("user not found", "username", req.Username)
        loginAttempts.WithLabelValues("failure", "user_not_found").Inc()
        return nil, ErrInvalidCredentials
    }
    
    if user.IsLocked {
        if time.Now().Before(user.LockedUntil) {
            s.logger.Warn("account locked", "user_id", user.ID, "until", user.LockedUntil)
            loginAttempts.WithLabelValues("failure", "account_locked").Inc()
            return nil, ErrAccountLocked
        }
        // Разблокируем после истечения срока
        s.resetFailedAttempts(ctx, user.ID)
    }
    
    // 2. Проверка пароля
    if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
        s.incrementFailedAttempts(ctx, user.ID)
        s.logger.Warn("invalid password", "user_id", user.ID, "username", user.Username)
        loginAttempts.WithLabelValues("failure", "invalid_password").Inc()
        
        // Метрика для алертинга
        failedLoginTotal.WithLabelValues(user.Username, user.Role).Inc()
        
        return nil, ErrInvalidCredentials
    }
    
    // 3. Проверка активных сессий
    activeSessions, err := s.countActiveSessions(ctx, user.ID)
    if err == nil && activeSessions >= s.config.MaxActiveSessions {
        s.logger.Warn("max sessions exceeded", "user_id", user.ID, "sessions", activeSessions)
        loginAttempts.WithLabelValues("failure", "max_sessions").Inc()
        return nil, ErrMaxSessionsExceeded
    }
    
    // 4. Генерация токенов
    accessToken, refreshToken, err := s.generateTokens(user)
    if err != nil {
        s.logger.Error("token generation failed", "error", err)
        loginAttempts.WithLabelValues("failure", "token_error").Inc()
        return nil, ErrInternal
    }
    
    // 5. Сохраняем сессию
    session := &Session{
        UserID:       user.ID,
        AccessToken:  accessToken,
        RefreshToken: refreshToken,
        UserAgent:    req.UserAgent,
        IPAddress:    req.IP,
        ExpiresAt:    time.Now().Add(s.config.RefreshTokenTTL),
    }
    
    if err := s.saveSession(ctx, session); err != nil {
        s.logger.Error("failed to save session", "error", err)
        return nil, ErrInternal
    }
    
    // 6. Обновляем last_login
    s.updateLastLogin(ctx, user.ID, req.IP)
    
    // 7. Сбрасываем failed attempts
    s.resetFailedAttempts(ctx, user.ID)
    
    // 8. Логируем успешный вход
    s.logger.Info("login successful", 
        "user_id", user.ID,
        "username", user.Username,
        "role", user.Role,
        "group_id", user.GroupID,
    )
    
    // Метрики
    activeSessionsGauge.WithLabelValues(user.Role).Inc()
    loginAttempts.WithLabelValues("success", user.Role).Inc()
    
    // Audit log
    s.auditLog(ctx, user.ID, "login", map[string]interface{}{
        "ip": req.IP,
        "user_agent": req.UserAgent,
    })
    
    return &LoginResponse{
        AccessToken:  accessToken,
        RefreshToken: refreshToken,
        ExpiresIn:    int(s.config.AccessTokenTTL.Seconds()),
        User:         user.ToDTO(),
    }, nil
}

// Middleware для проверки JWT
func (s *AuthService) AuthMiddleware(requiredRole string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            start := time.Now()
            
            // Extract token
            token := extractToken(r)
            if token == "" {
                s.logger.Warn("missing token", "path", r.URL.Path)
                authFailures.WithLabelValues("missing_token").Inc()
                respondWithError(w, ErrUnauthorized, http.StatusUnauthorized)
                return
            }
            
            // Validate token
            claims, err := s.validateToken(token)
            if err != nil {
                s.logger.Warn("invalid token", "error", err)
                authFailures.WithLabelValues("invalid_token").Inc()
                respondWithError(w, ErrUnauthorized, http.StatusUnauthorized)
                return
            }
            
            // Check token blacklist (logout)
            if s.isTokenBlacklisted(r.Context(), token) {
                s.logger.Warn("blacklisted token", "user_id", claims.UserID)
                authFailures.WithLabelValues("blacklisted_token").Inc()
                respondWithError(w, ErrUnauthorized, http.StatusUnauthorized)
                return
            }
            
            // Check role
            if !s.hasRequiredRole(claims.Role, requiredRole) {
                s.logger.Warn("insufficient permissions", 
                    "user_id", claims.UserID, 
                    "required", requiredRole,
                    "has", claims.Role,
                )
                authFailures.WithLabelValues("insufficient_permissions").Inc()
                respondWithError(w, ErrForbidden, http.StatusForbidden)
                return
            }
            
            // Add user to context
            ctx := context.WithValue(r.Context(), "user_id", claims.UserID)
            ctx = context.WithValue(ctx, "username", claims.Username)
            ctx = context.WithValue(ctx, "role", claims.Role)
            ctx = context.WithValue(ctx, "group_id", claims.GroupID)
            
            // Метрика: время аутентификации
            authDuration.WithLabelValues(claims.Role).Observe(time.Since(start).Seconds())
            
            next.ServeHTTP(w, r.WithContext(ctx))
        })
    }
}

// Refresh token endpoint
func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (*LoginResponse, error) {
    // Validate refresh token
    session, err := s.getSessionByRefreshToken(ctx, refreshToken)
    if err != nil {
        s.logger.Warn("invalid refresh token", "error", err)
        refreshFailures.WithLabelValues("invalid_token").Inc()
        return nil, ErrInvalidRefreshToken
    }
    
    if session.RevokedAt != nil || session.ExpiresAt.Before(time.Now()) {
        s.logger.Warn("expired or revoked refresh token", "session_id", session.ID)
        refreshFailures.WithLabelValues("expired_token").Inc()
        return nil, ErrRefreshTokenExpired
    }
    
    // Get user
    user, err := s.getUserByID(ctx, session.UserID)
    if err != nil {
        return nil, ErrUserNotFound
    }
    
    // Revoke old session
    s.revokeSession(ctx, session.ID)
    
    // Generate new tokens
    accessToken, newRefreshToken, err := s.generateTokens(user)
    if err != nil {
        return nil, ErrInternal
    }
    
    // Save new session
    newSession := &Session{
        UserID:       user.ID,
        AccessToken:  accessToken,
        RefreshToken: newRefreshToken,
        UserAgent:    session.UserAgent,
        IPAddress:    session.IPAddress,
        ExpiresAt:    time.Now().Add(s.config.RefreshTokenTTL),
    }
    s.saveSession(ctx, newSession)
    
    s.logger.Info("token refreshed", "user_id", user.ID)
    refreshSuccess.WithLabelValues(user.Role).Inc()
    
    return &LoginResponse{
        AccessToken:  accessToken,
        RefreshToken: newRefreshToken,
        ExpiresIn:    int(s.config.AccessTokenTTL.Seconds()),
        User:         user.ToDTO(),
    }, nil
}

// Logout handler
func (s *AuthService) Logout(ctx context.Context, userID string, token string) error {
    // Add token to blacklist (Redis)
    claims, _ := s.validateToken(token)
    ttl := time.Until(claims.ExpiresAt.Time)
    s.blacklistToken(ctx, token, ttl)
    
    // Revoke session in DB
    s.revokeSessionByToken(ctx, token)
    
    // Метрики
    activeSessionsGauge.WithLabelValues(claims.Role).Dec()
    logoutTotal.WithLabelValues(claims.Role).Inc()
    
    s.logger.Info("user logged out", "user_id", userID)
    s.auditLog(ctx, userID, "logout", nil)
    
    return nil
}
5. API эндпоинты для аутентификации:
go
// routes/auth_routes.go
func SetupAuthRoutes(r *gin.RouterGroup, auth *AuthService, logger logger_kim.Logger) {
    authGroup := r.Group("/auth")
    {
        // Публичные endpoints
        authGroup.POST("/login", rateLimitMiddleware(5, time.Minute), 
            metricsMiddleware("login"), 
            loggingMiddleware(logger),
            func(c *gin.Context) {
                var req LoginRequest
                if err := c.ShouldBindJSON(&req); err != nil {
                    c.JSON(400, gin.H{"error": err.Error()})
                    return
                }
                
                resp, err := auth.Login(c.Request.Context(), req)
                if err != nil {
                    c.JSON(getHTTPStatus(err), gin.H{"error": err.Error()})
                    return
                }
                
                c.JSON(200, resp)
            })
        
        authGroup.POST("/refresh", func(c *gin.Context) {
            var req RefreshRequest
            if err := c.ShouldBindJSON(&req); err != nil {
                c.JSON(400, gin.H{"error": err.Error()})
                return
            }
            
            resp, err := auth.RefreshToken(c.Request.Context(), req.RefreshToken)
            if err != nil {
                c.JSON(401, gin.H{"error": err.Error()})
                return
            }
            
            c.JSON(200, resp)
        })
        
        // Защищенные endpoints (требуют аутентификации)
        protected := authGroup.Group("/", auth.AuthMiddleware("student"))
        {
            protected.POST("/logout", func(c *gin.Context) {
                token := extractToken(c.Request)
                userID := c.GetString("user_id")
                
                if err := auth.Logout(c.Request.Context(), userID, token); err != nil {
                    c.JSON(500, gin.H{"error": err.Error()})
                    return
                }
                
                c.JSON(200, gin.H{"message": "logged out successfully"})
            })
            
            protected.POST("/change-password", rateLimitMiddleware(3, time.Hour), 
                func(c *gin.Context) {
                    var req ChangePasswordRequest
                    if err := c.ShouldBindJSON(&req); err != nil {
                        c.JSON(400, gin.H{"error": err.Error()})
                        return
                    }
                    
                    userID := c.GetString("user_id")
                    if err := auth.ChangePassword(c.Request.Context(), userID, req); err != nil {
                        c.JSON(400, gin.H{"error": err.Error()})
                        return
                    }
                    
                    c.JSON(200, gin.H{"message": "password changed successfully"})
                })
            
            protected.GET("/sessions", func(c *gin.Context) {
                userID := c.GetString("user_id")
                sessions, err := auth.GetActiveSessions(c.Request.Context(), userID)
                if err != nil {
                    c.JSON(500, gin.H{"error": err.Error()})
                    return
                }
                c.JSON(200, sessions)
            })
            
            protected.DELETE("/sessions/:session_id", func(c *gin.Context) {
                userID := c.GetString("user_id")
                sessionID := c.Param("session_id")
                
                if err := auth.RevokeSession(c.Request.Context(), userID, sessionID); err != nil {
                    c.JSON(500, gin.H{"error": err.Error()})
                    return
                }
                
                c.JSON(200, gin.H{"message": "session revoked"})
            })
        }
        
        // Admin only endpoints
        admin := authGroup.Group("/admin", auth.AuthMiddleware("admin"))
        {
            admin.POST("/users", func(c *gin.Context) {
                var req CreateUserRequest
                if err := c.ShouldBindJSON(&req); err != nil {
                    c.JSON(400, gin.H{"error": err.Error()})
                    return
                }
                
                user, err := auth.CreateUser(c.Request.Context(), req)
                if err != nil {
                    c.JSON(400, gin.H{"error": err.Error()})
                    return
                }
                
                c.JSON(201, user)
            })
            
            admin.POST("/users/:user_id/reset-password", func(c *gin.Context) {
                userID := c.Param("user_id")
                newPassword, err := auth.ResetPassword(c.Request.Context(), userID)
                if err != nil {
                    c.JSON(400, gin.H{"error": err.Error()})
                    return
                }
                
                c.JSON(200, gin.H{"temp_password": newPassword})
            })
            
            admin.POST("/users/:user_id/lock", func(c *gin.Context) {
                userID := c.Param("user_id")
                if err := auth.LockUser(c.Request.Context(), userID, 30*time.Minute); err != nil {
                    c.JSON(400, gin.H{"error": err.Error()})
                    return
                }
                
                c.JSON(200, gin.H{"message": "user locked"})
            })
            
            admin.GET("/metrics/auth", func(c *gin.Context) {
                metrics := auth.GetAuthMetrics()
                c.JSON(200, metrics)
            })
        }
    }
}
6. Prometheus метрики для аутентификации:
go
// auth/metrics.go
package auth

import "github.com/prometheus/client_golang/prometheus"

var (
    // Login metrics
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
    
    // Session metrics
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
    
    // User metrics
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
)
7. Интеграция с logger_kim для аудита:
go
// audit/logger.go
func (s *AuthService) auditLog(ctx context.Context, userID string, action string, details map[string]interface{}) {
    // Логируем в logger_kim с отдельным уровнем
    s.logger.Info("audit",
        "action", action,
        "user_id", userID,
        "details", details,
        "audit", true, // специальный флаг для фильтрации в OpenSearch
    )
    
    // Также сохраняем в PostgreSQL для долгосрочного хранения
    go func() {
        _, err := s.db.ExecContext(ctx, `
            INSERT INTO audit_logs (user_id, action, details, ip_address, user_agent)
            VALUES ($1, $2, $3, $4, $5)
        `, userID, action, details,
           details["ip"], details["user_agent"])
        
        if err != nil {
            s.logger.Error("failed to save audit log", "error", err)
        }
    }()
}
8. UI компоненты для аутентификации (React):
tsx
// components/LoginForm.tsx
import React, { useState } from 'react';
import { useAuth } from '../hooks/useAuth';
import { useMetrics } from '../hooks/useMetrics';

export const LoginForm: React.FC = () => {
    const [username, setUsername] = useState('');
    const [password, setPassword] = useState('');
    const [error, setError] = useState('');
    const { login, isLoading } = useAuth();
    const { trackEvent } = useMetrics();
    
    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError('');
        
        const startTime = performance.now();
        
        try {
            await login(username, password);
            
            // Метрика на клиенте
            trackEvent('login_success', {
                username,
                duration: performance.now() - startTime
            });
            
        } catch (err: any) {
            setError(err.message);
            trackEvent('login_failure', {
                username,
                error: err.message,
                duration: performance.now() - startTime
            });
        }
    };
    
    return (
        <form onSubmit={handleSubmit} className="login-form">
            <h2>Вход в систему</h2>
            
            {error && <div className="error">{error}</div>}
            
            <div className="form-group">
                <label>Логин / Email</label>
                <input
                    type="text"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    required
                    autoFocus
                />
            </div>
            
            <div className="form-group">
                <label>Пароль</label>
                <input
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    required
                />
            </div>
            
            <button type="submit" disabled={isLoading}>
                {isLoading ? 'Вход...' : 'Войти'}
            </button>
            
            <div className="links">
                <a href="/forgot-password">Забыли пароль?</a>
            </div>
        </form>
    );
};

// components/AdminPanel/UserManagement.tsx
export const UserManagement: React.FC = () => {
    const { users, createUser, resetPassword, lockUser } = useAdminAPI();
    const [newUser, setNewUser] = useState({
        username: '',
        email: '',
        role: 'student',
        group_id: null
    });
    
    const handleCreateUser = async () => {
        try {
            const user = await createUser(newUser);
            // Показываем временный пароль
            alert(`Пользователь создан. Временный пароль: ${user.temp_password}`);
            
            // Метрика
            trackEvent('user_created', {
                role: newUser.role,
                created_by: currentUser.id
            });
        } catch (err) {
            console.error('Failed to create user', err);
        }
    };
    
    const handleResetPassword = async (userId: string) => {
        const newPassword = await resetPassword(userId);
        alert(`Новый пароль для ${userId}: ${newPassword}`);
        
        // Audit log через logger_kim
        await fetch('/api/admin/audit', {
            method: 'POST',
            body: JSON.stringify({
                action: 'password_reset',
                target_user: userId,
                reason: 'manual_reset'
            })
        });
    };
    
    return (
        <div className="user-management">
            <h2>Управление пользователями</h2>
            
            <div className="create-user">
                <h3>Создать пользователя</h3>
                <select value={newUser.role} onChange={...}>
                    <option value="student">Студент</option>
                    <option value="teacher">Преподаватель</option>
                    <option value="admin">Администратор</option>
                </select>
                {/* остальные поля */}
                <button onClick={handleCreateUser}>Создать</button>
            </div>
            
            <table>
                <thead>
                    <tr><th>Логин</th><th>Email</th><th>Роль</th><th>Статус</th><th>Действия</th></tr>
                </thead>
                <tbody>
                    {users.map(user => (
                        <tr key={user.id}>
                            <td>{user.username}</td>
                            <td>{user.email}</td>
                            <td>{user.role}</td>
                            <td>{user.is_locked ? '🔒 Заблокирован' : '✅ Активен'}</td>
                            <td>
                                <button onClick={() => handleResetPassword(user.id)}>
                                    Сброс пароля
                                </button>
                                <button onClick={() => lockUser(user.id)}>
                                    Заблокировать
                                </button>
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
};
9. Kubernetes манифесты для аутентификации:
yaml
# k8s/auth-secrets.yaml
apiVersion: v1
kind: Secret
metadata:
  name: auth-secrets
type: Opaque
data:
  jwt-secret: <base64-encoded-secret>
  redis-password: <base64-encoded-password>
  admin-password-hash: <bcrypt-hash>

---
# k8s/auth-configmap.yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: auth-config
data:
  auth-config.yaml: |
    jwt:
      access_token_ttl: 900  # 15 minutes
      refresh_token_ttl: 604800  # 7 days
    security:
      max_login_attempts: 5
      lockout_duration: 900  # 15 minutes
      max_active_sessions: 2
      password_policy:
        min_length: 8
        require_numbers: true
        require_special: true
    rate_limits:
      login: "5 per minute"
      password_reset: "3 per hour"
      api: "100 per minute per user"
    session:
      redis_host: "redis-service"
      redis_db: 0

---
# k8s/redis-deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: redis
spec:
  replicas: 1
  selector:
    matchLabels:
      app: redis
  template:
    metadata:
      labels:
        app: redis
    spec:
      containers:
      - name: redis
        image: redis:7-alpine
        command: ["redis-server"]
        args: ["--appendonly", "yes", "--requirepass", "$(REDIS_PASSWORD)"]
        ports:
        - containerPort: 6379
        resources:
          requests:
            memory: "256Mi"
            cpu: "100m"
          limits:
            memory: "512Mi"
            cpu: "500m"
        volumeMounts:
        - name: redis-data
          mountPath: /data
        env:
        - name: REDIS_PASSWORD
          valueFrom:
            secretKeyRef:
              name: auth-secrets
              key: redis-password
      volumes:
      - name: redis-data
        persistentVolumeClaim:
          claimName: redis-pvc
Что нужно выдать в ответе:
Полный код Go-сервиса аутентификации:

JWT генерация и валидация

Хранение сессий в Redis

Rate limiting middleware

Audit logging через logger_kim

SQL миграции для всех таблиц (users, sessions, audit_logs)

API endpoints с документацией (OpenAPI/Swagger)

React компоненты:

LoginForm, PasswordReset, ChangePassword

UserManagement (для админов)

SessionManager (список активных сессий)

Prometheus метрики для мониторинга аутентификации

Alert rules для подозрительной активности:

Множество неудачных логинов (брутфорс)

Создание необычного количества сессий

Доступ из подозрительных IP

Интеграция с logger_kim для всех auth-событий

Инструкция по первоначальной настройке:

Создание super_admin аккаунта

Настройка Redis и PostgreSQL

Генерация JWT секретов

Выдай готовое решение с файлами, готовыми к деплою в Kubernetes.

text

---

## Резюме:

Этот промпт добавляет **полноценную систему аутентификации** с:

✅ JWT токены (access + refresh)  
✅ Redis для сессий и blacklist  
✅ bcrypt для хеширования паролей  
✅ Ролевая модель (5 ролей)  
✅ Rate limiting и защита от брутфорса  
✅ Audit logging через `logger_kim`  
✅ Метрики для мониторинга безопасности  
✅ UI компоненты для логина и управления пользователями  
✅ Интеграция с Kubernetes (Secrets, ConfigMap, Redis)

Вся система готова к деплою и масштабированию на 120+ студентов!


