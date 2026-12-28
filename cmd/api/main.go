package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/billing"
	"github.com/Abdirahman-Maalim/job-radar/internal/cleanup"
	"github.com/Abdirahman-Maalim/job-radar/internal/config"
	"github.com/Abdirahman-Maalim/job-radar/internal/db"
	"github.com/Abdirahman-Maalim/job-radar/internal/httpx"
	"github.com/Abdirahman-Maalim/job-radar/internal/listings"
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/manage"
	"github.com/Abdirahman-Maalim/job-radar/internal/plan"
	"github.com/Abdirahman-Maalim/job-radar/internal/signup"
	"github.com/Abdirahman-Maalim/job-radar/internal/unsub"
	"github.com/Abdirahman-Maalim/job-radar/internal/web"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL, "job-radar-api")
	if err != nil {
		return err
	}
	defer pool.Close()

	// Claim the port before starting anything in the background: if it's taken, stop
	// here with one clear error instead of background work failing on a closed pool.
	// All interfaces on purpose: in a container the proxy reaches the API from outside it,
	// and only the proxy can (Kubernetes network policy, step 17).
	ln, err := net.Listen("tcp", ":"+cfg.Port) // #nosec G102 -- see above
	if err != nil {
		return err
	}
	defer ln.Close()

	go cleanup.Loop(ctx, pool, logger, 24*time.Hour)

	signupLimiter := httpx.NewRateLimiter(2*time.Minute, 3)  // 3 quick tries, then 1 per 2 minutes per IP
	tokenLimiter := httpx.NewRateLimiter(10*time.Second, 10) // confirm and unsubscribe links
	go signupLimiter.Cleanup(ctx, 15*time.Minute)
	go tokenLimiter.Cleanup(ctx, 15*time.Minute)

	signupHandler := &signup.Handler{
		Store: signup.NewStore(pool),
		Mailer: mail.SMTP{
			Addr:       cfg.Mail.SMTPAddr,
			From:       cfg.Mail.MailFrom,
			FromName:   cfg.SiteName,
			Username:   cfg.Mail.SMTPUsername,
			Password:   cfg.Mail.SMTPPassword,
			RequireTLS: cfg.Env != "development",
		},
		BaseURL:  cfg.Mail.PublicBaseURL,
		SiteName: cfg.SiteName,
		Logger:   logger,
		ManageToken: func(userID string) string {
			return manage.Sign(cfg.UnsubscribeSecret, userID, time.Now().Add(manage.RequestLinkTTL))
		},
	}
	unsubHandler := &unsub.Handler{Pool: pool, Secret: cfg.UnsubscribeSecret, PreviousSecret: cfg.PreviousSecret, Logger: logger}
	manageHandler := &manage.Handler{Pool: pool, Secret: cfg.UnsubscribeSecret, Mailer: signupHandler.Mailer,
		BaseURL: cfg.Mail.PublicBaseURL, SiteName: cfg.SiteName, Logger: logger}
	if cfg.Billing != nil {
		manageHandler.BillingCountries = cfg.Billing.Countries
	}

	// The site: pages rendered once now, so a template or missing build fails start-up.
	site := web.Site{Name: cfg.SiteName, BaseURL: cfg.Mail.PublicBaseURL, ContactEmail: cfg.ContactEmail,
		FreePairs: plan.FreeLanguagePairs, PaidPairs: plan.PaidLanguagePairs}
	if cfg.Billing != nil {
		site.PriceMonthKES, site.PriceYearKES = cfg.Billing.PricesKES["month"], cfg.Billing.PricesKES["year"]
		site.PriceMonthUSD, site.PriceYearUSD = cfg.Billing.PricesUSD["month"], cfg.Billing.PricesUSD["year"]
	}
	pages, err := web.New(site, cfg.CountryHeader)
	if err != nil {
		return err
	}

	jobPages, err := web.NewJobPages(site)
	if err != nil {
		return err
	}
	go jobPages.Loop(ctx, func(ctx context.Context) ([]listings.Job, error) {
		return listings.Open(ctx, pool, cfg.PublicJobsDelay)
	}, 10*time.Minute, logger)

	mux := http.NewServeMux()
	pages.Register(mux)
	jobPages.Register(mux)
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", readyz(pool, logger))
	mux.Handle("POST /api/signup", signupLimiter.Middleware(http.HandlerFunc(signupHandler.Signup)))
	mux.Handle("POST /api/confirm", tokenLimiter.Middleware(http.HandlerFunc(signupHandler.Confirm)))
	mux.Handle("POST /api/unsubscribe", tokenLimiter.Middleware(http.HandlerFunc(unsubHandler.Unsubscribe)))
	// Self-service. Asking for a link sends email, so it shares sign-up's stricter limit.
	mux.Handle("POST /api/manage/link", signupLimiter.Middleware(http.HandlerFunc(manageHandler.RequestLink)))
	mux.Handle("GET /api/preferences", tokenLimiter.Middleware(http.HandlerFunc(manageHandler.Get)))
	mux.Handle("PUT /api/preferences", tokenLimiter.Middleware(http.HandlerFunc(manageHandler.Update)))
	mux.Handle("PUT /api/alerts", tokenLimiter.Middleware(http.HandlerFunc(manageHandler.Alerts)))
	mux.Handle("POST /api/account/delete-link", signupLimiter.Middleware(http.HandlerFunc(manageHandler.DeleteLink)))
	mux.Handle("DELETE /api/account", tokenLimiter.Middleware(http.HandlerFunc(manageHandler.Delete)))

	// Paid plan. Without Paystack settings these answer 503, so the site still works.
	if cfg.Billing != nil {
		billingHandler := &billing.Handler{Pool: pool, Config: cfg.Billing, Secret: cfg.UnsubscribeSecret,
			Paystack: billing.NewPaystack(cfg.Billing.SecretKey, cfg.Billing.PaystackURL),
			BaseURL:  cfg.Mail.PublicBaseURL, Logger: logger}
		mux.Handle("POST /api/billing/checkout", tokenLimiter.Middleware(http.HandlerFunc(billingHandler.Checkout)))
		mux.Handle("POST /api/billing/manage", tokenLimiter.Middleware(http.HandlerFunc(billingHandler.Manage)))
		// No per-IP limit: every Paystack event comes from the same few addresses, and
		// the signature check rejects anything else before touching the database.
		mux.HandleFunc("POST /api/webhooks/paystack", billingHandler.Webhook)
		logger.Info("billing enabled", "countries", cfg.Billing.Countries)
	} else {
		for _, route := range []string{"POST /api/billing/checkout", "POST /api/billing/manage", "POST /api/webhooks/paystack"} {
			mux.HandleFunc(route, billingOff)
		}
	}

	handler := httpx.Chain(mux,
		httpx.RealIP(cfg.TrustedProxyHeader),
		httpx.RequestID,
		httpx.Recover(logger),
		httpx.RequestLog(logger),
		httpx.SecurityHeaders,
		httpx.LimitBody(httpx.MaxBodyBytes),
	)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "port", cfg.Port, "env", cfg.Env)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// healthz answers "is the process alive?" and never touches the database.
func healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, `{"status":"ok"}`)
}

// readyz answers "can this instance serve traffic?" by pinging the database.
func readyz(pool *pgxpool.Pool, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			logger.Warn("readiness check failed", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, `{"status":"unavailable"}`)
			return
		}
		writeJSON(w, http.StatusOK, `{"status":"ok"}`)
	}
}

func billingOff(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusServiceUnavailable, `{"error":"the paid plan isn't available yet"}`)
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
