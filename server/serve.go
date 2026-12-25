package internal

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Mopsgamer/draqun/server/environment"
	"github.com/Mopsgamer/draqun/server/model"
	"github.com/Mopsgamer/draqun/server/session"
	"github.com/cloudflare/tableflip"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
)

const (
	shutdownTimeout       = 30 * time.Second
	websocketShutdownWait = 5 * time.Second
)

func Serve(embedFS fs.FS, clientEmbedded bool) {
	if len(os.Args) > 1 && os.Args[1] == upgradeCommand {
		if err := runUpgradeCommand(embedFS); err != nil {
			log.Fatal(err)
		}
		return
	}

	environment.LoadMeta(embedFS)
	meta := metaString(clientEmbedded)

	err := environment.LoadEnv(embedFS)
	if err != nil {
		fmt.Println(meta)
		log.Fatal(err)
	}
	err = model.LoadDB()
	if err != nil {
		fmt.Println(meta)
		log.Fatal(err)
	}

	app, err := NewApp(embedFS, clientEmbedded)
	if err != nil {
		log.Fatal(err)
	}

	serveErr := runServer(app)
	if model.Sqlx != nil {
		_ = model.Sqlx.Close()
	}
	cleanupPIDFile(environment.PIDFile)
	if serveErr != nil {
		log.Fatal(serveErr)
	}
}

func runServer(app *fiber.App) error {
	upg, err := tableflip.New(tableflip.Options{
		PIDFile:        environment.PIDFile,
		UpgradeTimeout: upgradeTimeout,
	})
	if errors.Is(err, tableflip.ErrNotSupported) {
		upg = nil
	} else if err != nil {
		return err
	}
	if upg != nil {
		defer upg.Stop()
	}

	ln, err := openListener(upg)
	if err != nil {
		return err
	}
	defer func() {
		_ = ln.Close()
	}()

	var (
		readyOnce sync.Once
		readyErr  error
	)
	markReady := func() error {
		readyOnce.Do(func() {
			if upg != nil {
				readyErr = upg.Ready()
			} else {
				readyErr = writePIDFile(environment.PIDFile, os.Getpid())
			}
		})
		return readyErr
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- app.Listener(ln, fiber.ListenConfig{
			BeforeServeFunc: func(*fiber.App) error {
				return markReady()
			},
		})
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigCh)

	var exitC <-chan struct{}
	if upg != nil {
		exitC = upg.Exit()
	}

	for {
		select {
		case err := <-serveErr:
			return err
		case sig := <-sigCh:
			if sig == syscall.SIGHUP {
				if upg == nil {
					log.Warnf("Upgrade is not supported on this platform.")
					continue
				}
				go func() {
					log.Infof("Received SIGHUP, starting upgrade...")
					if err := upg.Upgrade(); err != nil {
						log.Errorf("Upgrade failed, keeping the current process running: %v", err)
					}
				}()
				continue
			}

			log.Infof("Received signal %q, shutting down...", sig)
			if upg != nil {
				upg.Stop()
			}
			return shutdownApp(app)
		case <-exitC:
			log.Infof("New process is ready, shutting down the old process...")
			return shutdownApp(app)
		}
	}
}

func openListener(upg *tableflip.Upgrader) (net.Listener, error) {
	listen := func() (net.Listener, error) {
		addr := ":" + environment.Port
		if upg != nil {
			return upg.Listen("tcp", addr)
		}
		return net.Listen("tcp", addr)
	}

	ln, err := listen()
	if err == nil {
		return ln, nil
	}
	if environment.BuildEnvironment == environment.BuildModeProduction {
		return nil, err
	}

	switch environment.Port {
	case "3000":
		environment.Port = "8080"
	case "8080":
		environment.Port = "3000"
	default:
		environment.Port = "0"
	}
	// Keep the child process on the same fallback port during an upgrade.
	_ = os.Setenv("PORT", environment.Port)

	ln, fallbackErr := listen()
	if fallbackErr != nil {
		return nil, fallbackErr
	}
	return ln, nil
}

func shutdownApp(app *fiber.App) error {
	session.CloseAllConnections()
	session.CollabHub.CloseAll()
	session.WebRTCHub.CloseAll()

	shutdownErr := app.ShutdownWithTimeout(shutdownTimeout)
	if shutdownErr != nil {
		log.Warnf("Graceful shutdown timed out: %v", shutdownErr)
	}

	websocketsDone := make(chan struct{})
	go func() {
		session.WaitForWebSocketHandlers()
		close(websocketsDone)
	}()
	select {
	case <-websocketsDone:
	case <-time.After(websocketShutdownWait):
		log.Warnf("Timed out waiting for WebSocket handlers to stop.")
	}

	return shutdownErr
}
