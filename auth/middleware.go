package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *AuthService) AuthMiddleware(requiredRole string) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		clientIP := c.ClientIP()
		path := c.Request.URL.Path

		token := extractToken(c.Request)
		if token == "" {
			s.log.Warn("AUTH FAILED: missing token",
				"ip", clientIP,
				"path", path,
				"reason", "missing_token",
			)
			authFailures.WithLabelValues("missing_token").Inc()
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing authorization token"})
			return
		}

		claims, err := s.validateToken(token)
		if err != nil {
			s.log.Warn("AUTH FAILED: invalid token",
				"ip", clientIP,
				"path", path,
				"reason", "invalid_token",
				"error", err.Error(),
			)
			authFailures.WithLabelValues("invalid_token").Inc()
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		if s.isTokenBlacklisted(c.Request.Context(), token) {
			s.log.Warn("AUTH FAILED: blacklisted token",
				"user_id", claims.UserID,
				"username", claims.Username,
				"ip", clientIP,
				"path", path,
				"reason", "blacklisted_token",
			)
			authFailures.WithLabelValues("blacklisted_token").Inc()
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "token has been revoked"})
			return
		}

		if !s.hasRequiredRole(claims.Role, requiredRole) {
			s.log.Warn("AUTH FAILED: insufficient permissions",
				"user_id", claims.UserID,
				"username", claims.Username,
				"role", string(claims.Role),
				"required_role", requiredRole,
				"ip", clientIP,
				"path", path,
				"reason", "insufficient_permissions",
			)
			authFailures.WithLabelValues("insufficient_permissions").Inc()
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
			return
		}

		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", string(claims.Role))
		c.Set("group_id", claims.GroupID)

		authDuration.WithLabelValues(string(claims.Role)).Observe(time.Since(start).Seconds())

		c.Next()
	}
}

func extractToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return ""
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return ""
	}

	return parts[1]
}

func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
