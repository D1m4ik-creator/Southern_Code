package main

import (
	"context"
	"errors"
	"flag"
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
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/catalog"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/gigachat"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/store"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "check readiness on the local port and exit")
	flag.Parse()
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

func run(addr string) error {
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dataDir := os.Getenv("DATA_DIR")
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
	if err := db.Init(startup, os.Getenv("MENTOR_PASSWORD"), os.Getenv("TRAINEE_PASSWORD")); err != nil {
		return err
	}
	cancel()
	specPath := os.Getenv("OPENAPI_PATH")
	if specPath == "" {
		specPath = "../docs/openapi.yaml"
	}
	handler := api.New(api.Config{Store: db, Assistant: engine, DataDir: dataDir, MCPToken: token, Origins: origins, OpenAPIPath: specPath})
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	slog.Info("Southern Code", "address", addr, "assistant", engine.Mode(), "mcp", token != "", "catalog", library.Stats())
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
