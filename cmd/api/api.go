package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/EMOBase/emobase-annotation/internal/pkg/app"
	configs "github.com/EMOBase/emobase-annotation/internal/pkg/config"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

func Action(ctx context.Context, cmd *cli.Command) error {
	cfg, err := configs.LoadConfig(cmd.String("config"))
	if err != nil {
		return err
	}
	gin.SetMode(cfg.HTTP.Mode)
	router, err := app.NewRouter(ctx, cfg)
	if err != nil {
		return err
	}
	return listenAndServe(&http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	})
}

func listenAndServe(srv *http.Server) error {
	stop := make(chan os.Signal, 1)
	errCh := make(chan error, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Info().Str("address", srv.Addr).Msg("starting api server")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case <-stop:
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}
