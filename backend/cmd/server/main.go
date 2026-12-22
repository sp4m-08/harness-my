package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"harness_custom/internal/appserver"
)

func main() {
	rs, err := appserver.Start(appserver.Options{})
	if err != nil {
		log.Fatalf("startup failed: %v", err)
	}
	log.Printf("backend listening on %s", rs.URL)

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGINT, syscall.SIGTERM)
	<-stopCh

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rs.Shutdown(shutCtx)
}
