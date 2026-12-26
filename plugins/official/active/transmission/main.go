// Command transmission is the HolyArrs Transmission plugin. It serves
// Transmission Downloaders in place of HolyArrs's built-in code: HolyArrs
// hands it each job with the Downloader's address and sign-in, and it
// speaks Transmission's RPC to that address.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(0)
	target := strings.TrimRight(os.Getenv("HOLYARRS_PLUGIN_TARGET"), "/")
	token := os.Getenv("HOLYARRS_PLUGIN_TOKEN")
	if target == "" || token == "" {
		log.Fatal("HOLYARRS_PLUGIN_TARGET and HOLYARRS_PLUGIN_TOKEN are not set; HolyArrs starts this plugin itself")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	h := &Hook{
		Target: target,
		Token:  token,
		// HolyArrs's own address is reached directly, never through the
		// plugin proxy; the poll waits up to 25 seconds for work.
		App:    &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: time.Minute},
		Client: &http.Client{Timeout: clientTimeout},
	}
	log.Print("started; waiting for Downloader jobs")
	h.Run(ctx)
	log.Print("stopped")
}
