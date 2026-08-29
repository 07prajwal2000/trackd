package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/manua/track-mcp/internal/config"
	"github.com/manua/track-mcp/internal/httpapi"
	"github.com/manua/track-mcp/internal/semantic"
	"github.com/manua/track-mcp/internal/store"
)

func main() {
	appConfig, err := config.Load()
	if err != nil {
		log.Fatalf("load configuration: %v", err)
	}

	dataDir := flag.String("data-dir", appConfig.DataDir, "directory for the project database")
	listenAddr := flag.String("listen", "127.0.0.1:9483", "HTTP listen address")
	mcpAllowRemote := flag.Bool("mcp-allow-remote", false, "allow non-loopback connections to the MCP endpoint")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatalf("create data directory: %v", err)
	}

	db, err := store.Open(filepath.Join(*dataDir, "track.db"))
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	semanticSearch := semantic.New(context.Background(), db, appConfig.ModelDir, appConfig.ModelDownloadEnabled)
	defer semanticSearch.Close()

	server := &http.Server{
		Addr:              *listenAddr,
		Handler:           httpapi.NewServerWithMCPURL(db, semanticSearch, mcpURL(*listenAddr), *mcpAllowRemote).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("trackd listening on http://%s", *listenAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve HTTP: %v", err)
		}
	}()

	shutdownSignal := make(chan os.Signal, 1)
	signal.Notify(shutdownSignal, os.Interrupt, syscall.SIGTERM)
	<-shutdownSignal

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func mcpURL(listenAddr string) string {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "http://" + listenAddr + "/mcp"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/mcp"
}
