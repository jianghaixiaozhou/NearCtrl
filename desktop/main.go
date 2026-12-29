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
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/auth"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/capture"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/config"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/discovery"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/input"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/server"
	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/tray"
)

func main() {
	port := flag.Int("port", 0, "override TCP service port (default 48901)")
	noWindow := flag.Bool("no-window", false, "start silently in tray without opening the standalone window")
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
		log.Printf("warning: LAN UDP discovery unavailable (%v), manual/Tailscale IP still works", err)
	}

	srv := server.New(cfgPath, cfg, authMgr, disc, capture.New(), input.New())
	httpSrv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.ServicePort),
		Handler: srv.Handler(),
	}

	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
			stop()
		}
	}()

	uiURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.ServicePort)
	profileDir := filepath.Join(filepath.Dir(cfgPath), "window-profile")
	log.Printf("NearCtrl %s started (ID: %s, Temp: %s, UI: %s)",
		server.AppVersion, auth.FormatDeviceID(authMgr.DeviceID()), authMgr.TempCode(), uiURL)

	openApp := func() {
		openStandaloneWindow(uiURL, profileDir)
	}

	if !*noWindow {
		go func() {
			time.Sleep(350 * time.Millisecond)
			openApp()
		}()
	}

	tray.Run(ctx, tray.Callbacks{
		Tooltip: fmt.Sprintf("NearCtrl - ID: %s", auth.FormatDeviceID(authMgr.DeviceID())),
		OnOpen:  openApp,
		OnRefreshTemp: func() {
			_, _ = authMgr.RefreshTempCode()
		},
		OnQuit: stop,
	})

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}

// openStandaloneWindow launches the local UI in a frameless standalone app window
// using Edge/Chrome --app mode when available, falling back to the default browser.
func openStandaloneWindow(url, profileDir string) {
	switch runtime.GOOS {
	case "windows":
		candidates := []string{
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
		}
		for _, bin := range candidates {
			if bin == "" {
				continue
			}
			if _, err := os.Stat(bin); err == nil {
				cmd := exec.Command(
					bin,
					"--app="+url,
					"--window-size=1020,760",
					"--user-data-dir="+profileDir,
				)
				if err := cmd.Start(); err == nil {
					return
				}
			}
		}
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
