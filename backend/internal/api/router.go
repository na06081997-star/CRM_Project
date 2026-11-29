// Package api exposes the REST + WebSocket interface.
package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/na06081997-star/CRM_Project/backend/internal/auth"
	"github.com/na06081997-star/CRM_Project/backend/internal/config"
	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/realtime"
	"github.com/na06081997-star/CRM_Project/backend/internal/release"
	"github.com/na06081997-star/CRM_Project/backend/internal/service"
	"github.com/na06081997-star/CRM_Project/backend/internal/storage"
)

type Server struct {
	cfg      *config.Config
	svc      *service.Service
	verifier auth.Verifier
	hub      *realtime.Hub
	files    storage.Store
	build    release.Info
	metrics  *metrics
}

func NewServer(cfg *config.Config, svc *service.Service, hub *realtime.Hub, files storage.Store, build release.Info) *Server {
	return &Server{cfg: cfg, svc: svc, verifier: svc.Sessions(), hub: hub, files: files, build: build,
		metrics: newMetrics(svc.Store().PoolStat, hub.ConnectionCount)}
}

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, recoverer, requestLogger, s.metrics.instrument, securityHeaders, cors(s.cfg.CORSOrigins))
	r.Use(s.authenticate)

	r.Get("/api/health", s.health)

	// ── Public (no login) ──
	r.Route("/api/public", func(r chi.Router) {
		r.Get("/config", s.publicConfig)
		r.Get("/signage", s.publicSignage)
		// Per-IP limits on the routes that take a secret in the URL: a
		// signer opens a contract a few times, a display loads a few images.
		r.With(newRateLimiter(300, time.Minute).middleware).Get("/files/{id}", s.downloadFile)
		r.Group(func(r chi.Router) {
			r.Use(newRateLimiter(30, time.Minute).middleware)
			r.Get("/contracts/{token}", s.publicContract)
			r.Post("/contracts/{token}/sign", s.signContract)
		})
	})
	r.Get("/ws/signage", func(w http.ResponseWriter, r *http.Request) {
		s.hub.Serve(w, r, []string{realtime.TopicSignage})
	})
	// Session-opening routes: password + e-mail code, or the demo picker.
	// Nothing else issues a session token.
	r.Route("/api/auth", func(r chi.Router) {
		r.Use(noStore)
		r.Post("/logout", s.logout)
		r.With(requireAuth).Post("/logout-all", s.logoutEverywhere)
		if s.cfg.PasswordAuth() {
			r.Post("/login", s.login)
			r.Post("/verify", s.verifyCode)
			r.Post("/resend", s.resendCode)
			r.Post("/link", s.checkLink)
			r.Post("/activate", s.activate)
			r.Post("/forgot", s.forgotPassword)
			r.Post("/reset", s.resetPassword)
		}
		if s.cfg.AuthMode == "dev" {
			r.Get("/dev-users", s.devUsers)
			r.Post("/dev-login", s.devLogin)
		}
	})

	// ── Authenticated ──
	r.Group(func(r chi.Router) {
		r.Use(requireAuth)
		r.Get("/ws", s.ws)

		r.Route("/api", func(r chi.Router) {
			r.Get("/me", s.me)
			r.Put("/me", s.updateMe)
			r.Put("/organization", s.saveOrganization)
			r.Get("/notification-settings", s.notificationSettings)
			r.Put("/notification-settings", s.saveNotificationSettings)
			r.Get("/dashboard", s.dashboard)
			r.Get("/reports", s.report)
			r.Get("/availability", s.availability)
			r.Get("/availability/calendar", s.availabilityCalendar)
			r.Post("/availability/check", s.checkSlot)

			r.Route("/bookings", func(r chi.Router) {
				r.Get("/", s.listBookings)
				r.Get("/export.xlsx", s.exportBookings)
				r.Post("/", s.createBooking)
				r.Post("/check", s.checkBooking)
				r.Get("/{id}", s.getBooking)
				r.Put("/{id}", s.updateBooking)
				r.Delete("/{id}", s.deleteBooking)
				r.Post("/{id}/move", s.moveBooking)
				r.Post("/{id}/cancel", s.cancelBooking)
				r.Post("/{id}/cancel-request", s.requestCancellation)
				r.Post("/{id}/cancel-request/resolve", s.resolveCancellation)
			})
			r.Route("/requests", func(r chi.Router) {
				r.Get("/", s.listRequests)
				r.Post("/", s.submitRequest)
				r.Post("/{id}/review", s.reviewRequest)
				r.Post("/{id}/cancel", s.cancelRequest)
			})
			r.Route("/buildings", func(r chi.Router) {
				r.Get("/", s.listBuildings)
				r.Post("/", s.saveBuilding)
				r.Put("/{id}", s.saveBuilding)
			})
			r.Route("/rooms", func(r chi.Router) {
				r.Get("/", s.listRooms)
				r.Post("/", s.saveRoom)
				r.Put("/{id}", s.saveRoom)
			})
			r.Route("/equipment", func(r chi.Router) {
				r.Get("/", s.listEquipment)
				r.Post("/", s.saveEquipment)
			})
			r.Route("/activities", func(r chi.Router) {
				r.Get("/", s.listActivities)
				r.Post("/", s.saveActivity)
				r.Put("/{id}", s.saveActivity)
			})
			r.Route("/customers", func(r chi.Router) {
				r.Get("/", s.listCustomers)
				r.Post("/", s.saveCustomer)
				r.Get("/{id}", s.getCustomer)
				r.Put("/{id}", s.saveCustomer)
				r.Delete("/{id}", s.deleteCustomer)
				r.Post("/{id}/contract", s.customerContract)
			})
			r.Route("/payments", func(r chi.Router) {
				r.Get("/", s.listPayments)
				r.Get("/export.xlsx", s.exportPayments)
				r.Post("/", s.recordPayment)
				r.Get("/summary", s.paymentSummary)
				r.Get("/balances", s.balances)
				r.Get("/billing", s.billing)
				r.Delete("/{id}", s.deletePayment)
			})
			r.Route("/tasks", func(r chi.Router) {
				r.Get("/", s.listTasks)
				r.Post("/", s.saveTask)
				r.Post("/issues", s.reportIssue)
				r.Put("/{id}", s.saveTask)
				r.Post("/{id}/status", s.taskStatus)
				r.Post("/{id}/assign", s.assignTask)
				r.Delete("/{id}", s.deleteTask)
			})
			r.Route("/task-schedules", func(r chi.Router) {
				r.Get("/", s.listSchedules)
				r.Post("/", s.saveSchedule)
				r.Put("/{id}", s.saveSchedule)
				r.Delete("/{id}", s.deleteSchedule)
			})
			r.Post("/coordinators", s.createCoordinator)
			r.Route("/contracts", func(r chi.Router) {
				r.Get("/", s.listContracts)
				r.Post("/", s.createContract)
				r.Post("/{id}/resend", s.resendContract)
				r.Post("/{id}/mark-signed", s.markContractSigned)
				r.Post("/{id}/cancel", s.cancelContract)
			})
			r.Route("/users", func(r chi.Router) {
				r.Get("/", s.listUsers)
				r.Post("/", s.saveUser)
				r.Post("/invite", s.inviteUser)
				r.Put("/{id}", s.saveUser)
				r.Post("/{id}/invite", s.resendInvitation)
				r.Post("/{id}/password-reset", s.sendPasswordReset)
			})
			r.Route("/mcp-tokens", func(r chi.Router) {
				r.Get("/", s.listMCPTokens)
				r.Get("/my-ip", s.myIP)
				r.Post("/", s.createMCPToken)
				r.Delete("/{id}", s.revokeMCPToken)
			})
			r.Route("/signage", func(r chi.Router) {
				r.Get("/screens", s.listScreens)
				r.Post("/screens", s.saveScreen)
				r.Put("/screens/{id}", s.saveScreen)
				r.Delete("/screens/{id}", s.deleteScreen)
				r.Get("/announcements", s.listAnnouncements)
				r.Post("/announcements", s.saveAnnouncement)
				r.Put("/announcements/{id}", s.saveAnnouncement)
				r.Delete("/announcements/{id}", s.deleteAnnouncement)
			})
			r.Route("/files", func(r chi.Router) {
				r.Get("/", s.listFiles)
				r.Post("/", s.uploadFile)
				r.Get("/{id}", s.downloadFile)
				r.Delete("/{id}", s.deleteFile)
			})
			r.Get("/notifications", s.listNotifications)
			r.Post("/notifications/read", s.readNotifications)
			r.Get("/audit", s.listAudit)
		})
	})

	// /metrics sits outside the API router: no session, no request metrics of
	// its own, only the whitelist (and token).
	root := http.NewServeMux()
	root.Handle("/metrics", metricsAccess(s.cfg.MetricsAllowed, s.cfg.MetricsToken)(s.metrics.handler()))
	// /mcp authenticates with its own tokens (per-token IP allowlist), never a session.
	root.Handle("/mcp", s.mcpHandler())
	root.Handle("/", r)
	return root
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	status := map[string]any{"status": "ok", "version": s.build.Version, "release": s.build.Release,
		"ref": s.build.Ref, "sha": s.build.SHA, "channel": s.build.Channel, "builtAt": s.build.BuiltAt, "time": time.Now()}
	if err := s.svc.Store().Ping(ctx); err != nil {
		status["status"], status["db"] = "degraded", err.Error()
		writeJSON(w, http.StatusServiceUnavailable, status)
		return
	}
	status["storage"] = "ok"
	if err := s.files.Ready(ctx); err != nil {
		status["storage"] = err.Error()
	}
	status["wsClients"] = s.hub.ConnectionCount()
	ok(w, status)
}

func (s *Server) publicConfig(w http.ResponseWriter, r *http.Request) {
	org, err := s.svc.Organization(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	ok(w, map[string]any{
		"appName":          s.cfg.AppName,
		"organization":     org,
		"authMode":         s.cfg.AuthMode,
		"passwordPolicy":   map[string]any{"minLength": 10, "maxBytes": 72},
		"demoCodeRequired": s.cfg.AuthMode == "dev" && s.cfg.DemoAccessCode != "",
		"timezone":         s.cfg.Location.String(),
		"version":          s.build.Version,
	})
}

func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	a := mustActor(r)
	topics := []string{realtime.UserTopic(a.User.ID.String())}
	if a.Can(domain.ActViewCalendar) {
		topics = append(topics, realtime.TopicStaff)
	} else if a.Can(domain.ActViewAvailability) {
		topics = append(topics, realtime.TopicAvailability)
	}
	s.hub.Serve(w, r, topics)
}
