package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/auth"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/capture"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/config"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/discovery"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/input"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/server"
)

func main() {
	port := flag.Int("port", 0, "override TCP service port (default 48901)")
	noBrowser := flag.Bool("no-browser", false, "do not open the local UI automatically")
	flag.Parse()

	cfgPath, err := config.DefaultPath()
	if err != nil {
		log.Fatalf("resolve config path: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *port > 0 {
		cfg.ServicePort = *port
	}

	authMgr, err := auth.NewManager(
		cfg.DeviceID,
		cfg.TempEnabled,
		cfg.AutoRotateTemp,
		cfg.PermanentHash,
		cfg.PermanentEnabled,
	)
	if err != nil {
		log.Fatalf("init auth manager: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	disc := discovery.NewService(authMgr.DeviceID(), cfg.DeviceName, cfg.ServicePort, cfg.DiscoveryPort, server.AppVersion)
	if err := disc.Start(ctx); err != nil {
		log.Printf("warning: LAN UDP discovery unavailable (%v), manual IP connection still works", err)
	}

	srv := server.New(cfgPath, cfg, authMgr, disc, capture.New(), input.New())
	httpSrv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.ServicePort),
		Handler: srv.Handler(),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	uiURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.ServicePort)
	log.Printf("NearCtrl %s started", server.AppVersion)
	log.Printf("Device ID   : %s", auth.FormatDeviceID(authMgr.DeviceID()))
	log.Printf("Temp Code   : %s", authMgr.TempCode())
	log.Printf("Local UI    : %s", uiURL)

	if !*noBrowser {
		go openBrowser(uiURL)
	}

	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server error: %v", err)
	}
}

func openBrowser(url string) {
	time.Sleep(300 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
