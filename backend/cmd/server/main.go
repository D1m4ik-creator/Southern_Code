package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/api"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/assistant"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/auth"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/catalog"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/gigachat"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/store"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "check readiness on the local port and exit")
	createMentor := flag.String("create-mentor", "", "create a mentor account (login), reading the password from stdin")
	displayName := flag.String("name", "", "display name for -create-mentor")
	flag.Parse()
	if *createMentor != "" || *displayName != "" {
		if err := provisionMentor(*createMentor, *displayName); err != nil {
			slog.Error("cannot create mentor", "reason", err)
			os.Exit(1)
		}
		return
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18080"
	}
	if *healthcheck {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			os.Exit(1)
		}
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		resp.Body.Close()
		return
	}
	if err := run(addr); err != nil {
		slog.Error("server stopped", "reason", err)
		os.Exit(1)
	}
}

func provisionMentor(login, name string) error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 75))
	if err != nil || len(raw) >= 75 {
		return errors.New("expected a password of 12–72 bytes on stdin")
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if strings.ContainsAny(password, "\r\n") {
		return errors.New("expected one line on stdin")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := store.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	return db.CreateMentor(ctx, login, name, password)
}

func run(addr string) error {
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dataDir := os.Getenv("DATA_DIR")
	signer, err := auth.New(os.Getenv("JWT_ACCESS_KEY"), os.Getenv("JWT_REFRESH_KEY"))
	if err != nil {
		return err
	}
	library, err := catalog.Load(dataDir)
	if err != nil {
		return err
	}
	engine := assistant.Engine{Catalog: library}
	cloudKey := strings.TrimSpace(os.Getenv("CLOUDRU_API_KEY"))
	credentials := strings.TrimSpace(os.Getenv("GIGACHAT_CREDENTIALS"))
	if cloudKey != "" && credentials != "" {
		return errors.New("configure either CLOUDRU_API_KEY or GIGACHAT_CREDENTIALS")
	}
	if cloudKey != "" {
		engine.Model, err = gigachat.NewCloud(cloudKey)
	} else if credentials != "" {
		engine.Model, err = gigachat.New(gigachat.Config{
			Credentials: credentials, Scope: os.Getenv("GIGACHAT_SCOPE"), Model: os.Getenv("GIGACHAT_MODEL"), CAFile: os.Getenv("GIGACHAT_CA_FILE"),
		})
	}
	if err != nil {
		return err
	}
	token := strings.TrimSpace(os.Getenv("MCP_TOKEN"))
	if token != "" && len(token) < 32 {
		return errors.New("MCP_TOKEN must contain at least 32 characters")
	}
	origins := []string{}
	for _, origin := range strings.Split(os.Getenv("FRONTEND_ORIGINS"), ",") {
		if v := strings.TrimSpace(origin); v != "" && v != "*" {
			origins = append(origins, v)
		}
	}
	startup, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	db, err := store.Open(startup, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.InitWithAdmin(startup, os.Getenv("ADMIN_LOGIN"), os.Getenv("ADMIN_PASSWORD"), os.Getenv("MENTOR_PASSWORD"), os.Getenv("TRAINEE_PASSWORD")); err != nil {
		return err
	}
	cancel()
	workerCtx, stopWorker := context.WithCancel(parent)
	defer stopWorker()
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			tickCtx, tickCancel := context.WithTimeout(workerCtx, 10*time.Second)
			if err := db.GenerateOverdue(tickCtx); err != nil && workerCtx.Err() == nil {
				slog.Error("overdue notification worker", "error", err)
			}
			tickCancel()
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	specPath := os.Getenv("OPENAPI_PATH")
	if specPath == "" {
		specPath = "../docs/openapi.yaml"
	}
	mcpEnabled := token != "" || strings.EqualFold(os.Getenv("MCP_ENABLED"), "true")
	handler := api.New(api.Config{Store: db, Signer: signer, Assistant: engine, DataDir: dataDir, MCPToken: token, MCPEnabled: mcpEnabled, Origins: origins, OpenAPIPath: specPath})
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	slog.Info("Southern Code", "address", addr, "assistant", engine.Mode(), "mcp", mcpEnabled, "catalog", library.Stats())
	select {
	case err := <-stopped:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-parent.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	}
}
