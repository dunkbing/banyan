package main

import (
	"banyan/server/internal/platform/observability"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	web "banyan/apps/web"
	"banyan/server/internal/app"
	"banyan/server/internal/platform/config"
)

// runServerCommand runs serve, demo and healthcheck.
func runServerCommand(path string, c *cli) int {
	for flag := range c.flags {
		fmt.Fprintf(os.Stderr, "error: unexpected argument '%s' found\n", flag)
		return 2
	}
	if path != "serve" && path != "demo" && (c.listen != nil || c.origin != nil) {
		fmt.Fprintln(os.Stderr, "error: unexpected argument found")
		return 2
	}
	var (
		output string
		err    error
	)
	switch path {
	case "healthcheck":
		// The image's HEALTHCHECK always runs `banyan healthcheck`; in a container that runs `banyan push-relay`,
		// it must check the relay.
		if os.Getenv("BANYAN_PUSH_RELAY_SEAL_KEY") != "" {
			return runPushRelay("push-relay healthcheck", c)
		}
		var cfg config.Config
		if cfg, err = effectiveConfig(c); err == nil {
			output, err = healthcheck(healthcheckAddress(cfg))
		}
	case "serve":
		err = serve(c)
	case "demo":
		if err = prepareDemo(c); err == nil {
			err = serve(c)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, failureMessage(err.Error()))
		return 1
	}
	if output != "" {
		fmt.Println(output)
	}
	return 0
}

func serve(c *cli) error {
	cfg, err := config.FromEnvironment(config.Environ())
	if err != nil {
		return err
	}
	initLogging(cfg)
	if cfg, err = effectiveConfig(c); err != nil {
		return err
	}
	if c.listen != nil {
		listen, err := netip.ParseAddrPort(*c.listen)
		if err != nil {
			return fmt.Errorf("invalid --listen %q: %w", *c.listen, err)
		}
		cfg.HTTP.Bind, cfg.HTTP.Port = listen.Addr(), listen.Port()
	}
	if c.origin != nil {
		cfg.HTTP.PublicOrigin = *c.origin
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server, err := app.Build(ctx, cfg, app.Options{Version: version, Frontend: web.Dist})
	if err != nil {
		return err
	}
	defer server.Close()
	if url := server.SetupURL(); url != "" {
		fmt.Fprintf(os.Stderr, "Initial setup URL: %s\n", url)
	}
	slog.Info("banyan listening", "address", cfg.HTTP.ListenAddr().String())
	return server.Run(ctx)
}

// initLogging logs to stdout: compact text in development, JSON otherwise.
func initLogging(cfg config.Config) {
	format := observability.JSON
	if cfg.Environment == config.EnvironmentDevelopment {
		format = observability.Compact
	}
	observability.Init(format)
}

// healthcheckAddress is the listen address, with an unspecified bind address replaced by loopback.
func healthcheckAddress(cfg config.Config) netip.AddrPort {
	host := cfg.HTTP.Bind
	if host.IsUnspecified() {
		if host.Is4() {
			host = netip.AddrFrom4([4]byte{127, 0, 0, 1})
		} else {
			host = netip.IPv6Loopback()
		}
	}
	return netip.AddrPortFrom(host, cfg.HTTP.Port)
}

// healthcheck asks /health/ready over plain HTTP, as the container health check does.
func healthcheck(address netip.AddrPort) (string, error) {
	timeout := 2 * time.Second
	conn, err := net.DialTimeout("tcp", address.String(), timeout)
	if err != nil {
		return "", ioError(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write([]byte("GET /health/ready HTTP/1.1\r\nHost: localhost\r\nX-Forwarded-Proto: https\r\n" +
		"Connection: close\r\n\r\n")); err != nil {
		return "", ioError(err)
	}
	statusLine, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil && statusLine == "" && !errors.Is(err, io.EOF) {
		return "", ioError(err)
	}
	statusLine = strings.TrimRight(statusLine, "\r\n")
	fields := strings.Fields(statusLine)
	if len(fields) < 2 || !strings.HasPrefix(fields[1], "2") {
		return "", fmt.Errorf("readiness endpoint returned %s", statusLine)
	}
	return "Banyan is ready", nil
}

// ioError writes a network error as its text and errno: "Connection refused (os error 111)". A timeout while
// connecting reads "connection timed out", and a timeout while reading "Resource temporarily unavailable (os error 11)".
func ioError(err error) error {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return fmt.Errorf("%s (os error %d)", osErrorText(errno), int(errno))
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		var opError *net.OpError
		if errors.As(err, &opError) && opError.Op == "dial" {
			return errors.New("connection timed out")
		}
		return fmt.Errorf("%s (os error %d)", osErrorText(syscall.EAGAIN), int(syscall.EAGAIN))
	}
	return err
}
