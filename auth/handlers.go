package auth

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func SetupRoutes(r *gin.RouterGroup, s *AuthService) {
	authGroup := r.Group("/auth")
	{
		authGroup.POST("/login", rateLimitMiddleware(5, time.Minute), func(c *gin.Context) {
			var req LoginRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			req.IP = c.ClientIP()
			req.UserAgent = c.GetHeader("User-Agent")

			resp, err := s.Login(c.Request.Context(), req)
			if err != nil {
				c.JSON(getHTTPStatus(err), gin.H{"error": err.Error()})
				return
			}

			c.JSON(http.StatusOK, resp)
		})

		authGroup.POST("/refresh", func(c *gin.Context) {
			var req RefreshRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}

			resp, err := s.RefreshToken(c.Request.Context(), req.RefreshToken)
			if err != nil {
				c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
				return
			}

			c.JSON(http.StatusOK, resp)
		})

		protected := authGroup.Group("/", s.AuthMiddleware("student"))
		{
			protected.POST("/logout", func(c *gin.Context) {
				token := extractToken(c.Request)
				userID := c.GetString("user_id")

				if err := s.Logout(c.Request.Context(), userID, token); err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusOK, gin.H{"message": "logged out successfully"})
			})

			protected.POST("/change-password", rateLimitMiddleware(3, time.Hour), func(c *gin.Context) {
				var req ChangePasswordRequest
				if err := c.ShouldBindJSON(&req); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				userID := c.GetString("user_id")
				if err := s.ChangePassword(c.Request.Context(), userID, req); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusOK, gin.H{"message": "password changed successfully"})
			})

			protected.GET("/sessions", func(c *gin.Context) {
				userID := c.GetString("user_id")
				sessions, err := s.GetActiveSessions(c.Request.Context(), userID)
				if err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
					return
				}
				c.JSON(http.StatusOK, sessions)
			})

			protected.DELETE("/sessions/:session_id", func(c *gin.Context) {
				userID := c.GetString("user_id")
				sessionID := c.Param("session_id")

				if err := s.RevokeSession(c.Request.Context(), userID, sessionID); err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusOK, gin.H{"message": "session revoked"})
			})
		}

		admin := authGroup.Group("/admin", s.AuthMiddleware("admin"))
		{
			admin.GET("/users", func(c *gin.Context) {
				role := c.Query("role")
				users, err := s.ListUsers(c.Request.Context(), role)
				if err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
					return
				}
				c.JSON(http.StatusOK, users)
			})

			admin.POST("/users", func(c *gin.Context) {
				var req CreateUserRequest
				if err := c.ShouldBindJSON(&req); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				adminID := c.GetString("user_id")
				user, err := s.CreateUser(c.Request.Context(), req, adminID)
				if err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusCreated, user)
			})

			admin.POST("/users/:user_id/reset-password", func(c *gin.Context) {
				userID := c.Param("user_id")
				adminID := c.GetString("user_id")

				newPassword, err := s.ResetPassword(c.Request.Context(), adminID, userID)
				if err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusOK, ResetPasswordResponse{TempPassword: newPassword})
			})

			admin.POST("/users/:user_id/lock", func(c *gin.Context) {
				userID := c.Param("user_id")
				adminID := c.GetString("user_id")

				if err := s.LockUser(c.Request.Context(), adminID, userID, 30*time.Minute); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusOK, gin.H{"message": "user locked"})
			})

			admin.POST("/users/:user_id/unlock", func(c *gin.Context) {
				adminID := c.GetString("user_id")
				userID := c.Param("user_id")

				if err := s.UnlockUser(c.Request.Context(), adminID, userID); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusOK, gin.H{"message": "user unlocked"})
			})

			admin.GET("/groups", func(c *gin.Context) {
				groups, err := s.GetGroups(c.Request.Context())
				if err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
					return
				}
				c.JSON(http.StatusOK, groups)
			})

			admin.POST("/groups", func(c *gin.Context) {
				var req struct {
					Name      string  `json:"name" binding:"required"`
					TeacherID *string `json:"teacher_id"`
				}
				if err := c.ShouldBindJSON(&req); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				group, err := s.CreateGroup(c.Request.Context(), req.Name, req.TeacherID)
				if err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
					return
				}

				c.JSON(http.StatusCreated, group)
			})

			admin.GET("/metrics/auth", func(c *gin.Context) {
				metrics := s.GetAuthMetrics()
				c.JSON(http.StatusOK, metrics)
			})
		}

		superAdmin := authGroup.Group("/super-admin", s.AuthMiddleware("super_admin"))
		{
		superAdmin.GET("/audit-logs", func(c *gin.Context) {
			logs, err := s.QueryAuditLogs(c.Request.Context(), 100)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, logs)
		})
		})
	}

	projectGroup := r.Group("/projects", s.AuthMiddleware("student"))
	{
		projectGroup.GET("", func(c *gin.Context) {
			userID := c.GetString("user_id")
			projects, err := s.ListProjects(c.Request.Context(), userID)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			if projects == nil {
				projects = []Project{}
			}
			c.JSON(http.StatusOK, projects)
		})

		projectGroup.POST("", func(c *gin.Context) {
			var req CreateProjectRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			userID := c.GetString("user_id")
			project, err := s.CreateProject(c.Request.Context(), userID, req)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, project)
		})

		projectGroup.GET("/:project_id", func(c *gin.Context) {
			userID := c.GetString("user_id")
			project, err := s.GetProject(c.Request.Context(), c.Param("project_id"), userID)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
				return
			}
			c.JSON(http.StatusOK, project)
		})

		projectGroup.DELETE("/:project_id", func(c *gin.Context) {
			userID := c.GetString("user_id")
			if err := s.DeleteProject(c.Request.Context(), c.Param("project_id"), userID); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.Status(http.StatusNoContent)
		})

		projectGroup.POST("/:project_id/start", func(c *gin.Context) {
			userID := c.GetString("user_id")
			project, err := s.StartProject(c.Request.Context(), c.Param("project_id"), userID)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
				return
			}
			c.JSON(http.StatusOK, project)
		})

		projectGroup.POST("/:project_id/stop", func(c *gin.Context) {
			userID := c.GetString("user_id")
			project, err := s.StopProject(c.Request.Context(), c.Param("project_id"), userID)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "project not found"})
				return
			}
			c.JSON(http.StatusOK, project)
		})
	}
}

func getHTTPStatus(err error) int {
	switch err {
	case ErrInvalidCredentials, ErrAccountLocked, ErrMaxSessionsExceeded:
		return http.StatusUnauthorized
	case ErrForbidden:
		return http.StatusForbidden
	case ErrUserNotFound, ErrUserAlreadyExists, ErrWeakPassword:
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func rateLimitMiddleware(maxRequests int, window time.Duration) gin.HandlerFunc {
	type visitor struct {
		count    int
		lastSeen time.Time
	}
	visitors := make(map[string]*visitor)

	go func() {
		for {
			time.Sleep(window)
			now := time.Now()
			for ip, v := range visitors {
				if now.Sub(v.lastSeen) > window {
					delete(visitors, ip)
				}
			}
		}
	}()

	return func(c *gin.Context) {
		ip := c.ClientIP()
		v, exists := visitors[ip]
		if !exists {
			visitors[ip] = &visitor{count: 1, lastSeen: time.Now()}
			c.Next()
			return
		}

		if time.Since(v.lastSeen) > window {
			v.count = 1
			v.lastSeen = time.Now()
			c.Next()
			return
		}

		v.count++
		v.lastSeen = time.Now()

		if v.count > maxRequests {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded, try again later",
			})
			return
		}

		c.Next()
	}
}
