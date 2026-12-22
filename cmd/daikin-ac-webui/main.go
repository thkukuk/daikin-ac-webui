// Command daikin-ac-webui serves an HTTPS, htmx-based dashboard to view and
// control Daikin air conditioners via github.com/thkukuk/daikin-gomod.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/thkukuk/daikin-ac-webui/internal/auth"
	"github.com/thkukuk/daikin-ac-webui/internal/certgen"
	"github.com/thkukuk/daikin-ac-webui/internal/config"
	"github.com/thkukuk/daikin-ac-webui/internal/devicepool"
	"github.com/thkukuk/daikin-ac-webui/internal/logging"
	"github.com/thkukuk/daikin-ac-webui/internal/server"
	"github.com/thkukuk/daikin-ac-webui/internal/version"
	"github.com/thkukuk/daikin-ac-webui/internal/web"
)

var (
	configFile = "/etc/daikin-ac-webui/config.yaml"
	quiet      bool
	verbose    bool

	rootCmd = &cobra.Command{
		Use:   "daikin-ac-webui",
		Short: "Web UI to control Daikin air conditioners",
		Long:  "Serves an HTTPS, password-protected dashboard to view status and control power, temperature, mode and fan speed of Daikin air conditioners.",
		Args:  cobra.ExactArgs(0),
		RunE:  runServe,
	}
)

func init() {
	rootCmd.Version = version.Version
	rootCmd.PersistentFlags().StringVarP(&configFile, "config", "c", configFile, "configuration file")
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "don't print any informative messages")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "become really verbose in printing messages")
	rootCmd.AddCommand(genPasswdCmd())
	rootCmd.AddCommand(genCertCmd())
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func setupLogging() {
	level := slog.LevelInfo
	switch {
	case verbose:
		level = slog.LevelDebug
	case quiet:
		level = slog.LevelWarn
	}
	logging.Setup(level)
}

func runServe(cmd *cobra.Command, args []string) error {
	setupLogging()

	cfg, err := config.Load(configFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	pool, err := devicepool.New(cfg)
	if err != nil {
		return fmt.Errorf("initializing devices: %w", err)
	}

	authn := auth.New(cfg.Auth.Username, cfg.Auth.PasswordHash)

	handlers, err := web.New(pool, authn, cfg.BasePath)
	if err != nil {
		return fmt.Errorf("initializing web handlers: %w", err)
	}

	srv, err := server.New(cfg, handlers.Handler())
	if err != nil {
		return fmt.Errorf("initializing server: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go pool.Run(ctx, time.Duration(cfg.PollIntervalSeconds)*time.Second)

	errCh := make(chan error, 1)
	go func() {
		slog.Info("daikin-ac-webui starting", "listen", cfg.Listen, "basePath", cfg.BasePath, "version", version.Version)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func genPasswdCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "genpasswd",
		Short: "Generate a bcrypt password hash for the config file's auth.passwordHash",
		Args:  cobra.ExactArgs(0),
		RunE:  runGenPasswd,
	}
}

func runGenPasswd(cmd *cobra.Command, args []string) error {
	fmt.Fprint(os.Stderr, "Password: ")
	pw1, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "Confirm password: ")
	pw2, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	if string(pw1) != string(pw2) {
		return errors.New("passwords do not match")
	}

	hash, err := auth.HashPassword(string(pw1))
	if err != nil {
		return err
	}
	fmt.Println(hash)
	return nil
}

func genCertCmd() *cobra.Command {
	var (
		hosts     []string
		validDays int
		force     bool
	)

	cmd := &cobra.Command{
		Use:   "gencert",
		Short: "Generate a self-signed TLS certificate for the config file's tls.cert/tls.key",
		Long: "Generates a self-signed certificate/key pair and writes them to the\n" +
			"tls.cert/tls.key paths from the config file. Useful to get daikin-ac-webui\n" +
			"running quickly; for anything reachable from outside the local network,\n" +
			"prefer a certificate from a real CA (e.g. Let's Encrypt) instead.",
		Args: cobra.ExactArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(configFile)
			if err != nil {
				return fmt.Errorf("loading config: %w", err)
			}
			if cfg.TLS.Cert == "" || cfg.TLS.Key == "" {
				return errors.New("tls.cert and tls.key must be set in the config file")
			}

			if err := certgen.SelfSigned(cfg.TLS.Cert, cfg.TLS.Key, hosts, validDays, force); err != nil {
				return err
			}
			fmt.Printf("Certificate: %s\n", cfg.TLS.Cert)
			fmt.Printf("Key:         %s\n", cfg.TLS.Key)
			return nil
		},
	}

	cmd.Flags().StringSliceVar(&hosts, "host", []string{"localhost"}, "hostname or IP address to include in the certificate (repeatable)")
	cmd.Flags().IntVar(&validDays, "days", 365, "validity period in days")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing certificate/key")
	return cmd
}
