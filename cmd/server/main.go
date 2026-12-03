// Package main is the entry point for the metrics server application.
package main

import (
	"cmp"
	"context"
	"crypto/hpke"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mersikovs/korob.git/internal/audit"
	"github.com/mersikovs/korob.git/internal/cache"
	"github.com/mersikovs/korob.git/internal/config"
	"github.com/mersikovs/korob.git/internal/crypt"
	"github.com/mersikovs/korob.git/internal/database"
	"github.com/mersikovs/korob.git/internal/logger"
	"github.com/mersikovs/korob.git/internal/repository"
	"github.com/mersikovs/korob.git/internal/router"
	"github.com/mersikovs/korob.git/internal/server/grpcserver"
	"github.com/mersikovs/korob.git/internal/service"
	"google.golang.org/grpc"

	pb "github.com/mersikovs/korob.git/internal/proto"
)

var (
	BuildVersion, BuildDate, BuildCommit string
)

func main() {
	fmt.Printf(
		"Build version: %s\nBuild date: %s\nBuild commit: %s\n",
		cmp.Or(BuildVersion, "N/A"),
		cmp.Or(BuildDate, "N/A"),
		cmp.Or(BuildCommit, "N/A"),
	)
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "Application failed:", err)
		//nolint:exitinmain // все defer выполнились в run, игнорируем
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)

	cnf, err := config.ServerParseConfig(fs, os.Args[1:], config.OSenv{})
	if err != nil {
		return fmt.Errorf("failed to parse command-line and environment parameters: %w", err)
	}

	appLog, err := logger.NewZap("info")
	if err != nil {
		return fmt.Errorf("failed to create logger: %w", err)
	}

	appCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	if cnf.DatabaseDSN != nil {
		if migrationErr := database.MigrateUp(*cnf.DatabaseDSN, "file://migrations"); migrationErr != nil {
			return fmt.Errorf("database migration failed: %w", migrationErr)
		}
	}

	var privateKey *hpke.PrivateKey
	if cnf.CryptoKey != nil {
		pk, privateKeyErr := crypt.LoadPrivateKey(*cnf.CryptoKey)
		if privateKeyErr != nil {
			return fmt.Errorf("config error: load private key: %w", privateKeyErr)
		}
		privateKey = &pk
	}

	var trustedSubnet *net.IPNet
	if cnf.TrustedSubnet != nil {
		_, trustedSubnet, err = net.ParseCIDR(*cnf.TrustedSubnet)
		if err != nil {
			return fmt.Errorf("parse trusted subnet: %w", err)
		}

	}

	storage, err := repository.NewStorage(appCtx, cnf, appLog)
	if err != nil {
		return fmt.Errorf("failed to initialize storage: %w", err)
	}

	cleanupStorage := true
	defer func() {
		if cleanupStorage {
			if closer, ok := storage.(io.Closer); ok {
				appLog.Info("Cleaning up storage due to initialization error", "error", closer.Close())
			}
		}
	}()

	var dispatcher *audit.Dispatcher
	if cnf.AuditFile != nil || cnf.AuditURL != nil {
		dispatcher = audit.NewDispatcher(500, 8, appLog)

		if cnf.AuditFile != nil {
			fileObs, err := audit.NewFileObserver(*cnf.AuditFile, *cnf.AuditFile, appLog)
			if err != nil {
				return fmt.Errorf("file audit failed: %w", err)
			}
			dispatcher.Register(fileObs)
		}

		if cnf.AuditURL != nil {
			remoteObs := audit.NewRemoteObserver(
				*cnf.AuditURL,
				*cnf.AuditURL,
				appLog,
			)
			dispatcher.Register(remoteObs)
		}
	}

	cacher := cache.NewNoopCache()
	if cnf.CacheTTLSec > 0 {
		ttl := time.Duration(cnf.CacheTTLSec) * time.Second
		cacher = cache.NewGoCache(ttl, 2*ttl)
	}

	service := service.NewMetricService(storage, cacher, appLog)
	router := router.NewRouter(service, dispatcher, appLog, cnf.Key, privateKey, trustedSubnet)

	var lc net.ListenConfig
	httpLn, httpLnError := lc.Listen(appCtx, "tcp", cnf.Address)
	if httpLnError != nil {
		return fmt.Errorf("http listen: %w", httpLnError)
	}
	srv := &http.Server{Handler: router}

	errCh := make(chan error, 2)
	go func() {
		if serverErr := srv.Serve(httpLn); serverErr != nil && !errors.Is(serverErr, http.ErrServerClosed) {
			errCh <- serverErr
		}
	}()

	var grpcServer *grpc.Server
	if cnf.GRPCAddress != nil {
		var opts []grpc.ServerOption
		if trustedSubnet != nil {
			opts = append(opts, grpc.UnaryInterceptor(grpcserver.NewIPInterceptor(trustedSubnet)))
		}

		lis, err := lc.Listen(appCtx, "tcp", *cnf.GRPCAddress)
		if err != nil {
			if closeErr := httpLn.Close(); closeErr != nil {
				appLog.Info("failed to close http listener after grpc bind failure", "error", closeErr)
			}
			return fmt.Errorf("grpc listen: %w", err)
		}
		grpcServer = grpc.NewServer(opts...)
		pb.RegisterMetricsServer(grpcServer, grpcserver.GrpcNew(service, appLog))
		go func() {
			if err := grpcServer.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
				errCh <- fmt.Errorf("grpc server: %w", err)
			}
		}()
	}

	cleanupStorage = false

	if dispatcher != nil {
		dispatcher.Start()
	}

	var errs []error
	var serverErr error
	select {
	case <-appCtx.Done():
		appLog.Info("Graceful shutdown...")
	case serverErr = <-errCh:
		appLog.Info("Server error detected, initiating shutdown", "error", serverErr)
		errs = append(errs, serverErr)
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	shutdownErr := srv.Shutdown(shutdownCtx)

	if shutdownErr != nil {
		appLog.Info("Graceful shutdown of HTTP server failed", "error", shutdownErr)
		errs = append(errs, shutdownErr)
	} else {
		appLog.Info("HTTP server shut down successfully")
	}

	if grpcServer != nil {
		done := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
			appLog.Info("gRPC server shut down successfully")
		case <-shutdownCtx.Done():
			grpcServer.Stop()
			appLog.Info("gRPC server forced to stop by timeout")
			errs = append(errs, shutdownCtx.Err())
		}
	}

	if dispatcher != nil {
		dispatcherCtx, dispatcherCancel := context.WithTimeout(context.Background(), 30*time.Second)
		dispatcherErr := dispatcher.Shutdown(dispatcherCtx)
		dispatcherCancel()
		if dispatcherErr != nil {
			appLog.Info("dispatcher shutdown completed with errors", "error", dispatcherErr)
			errs = append(errs, dispatcherErr)
		} else {
			appLog.Info("dispatcher shut down successfully")
		}
	}

	if closer, ok := storage.(io.Closer); ok {
		if closerErr := closer.Close(); closerErr != nil {
			appLog.Info("Failed to close storage", "error", closerErr)
			errs = append(errs, closerErr)
		} else {
			appLog.Info("Storage closed successfully")
		}
	}

	return errors.Join(errs...)
}
