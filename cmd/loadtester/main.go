package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/Hanzouphs/PosGoExpert-Desafio-6/internal/loadtest"
)

const requestTimeout = 30 * time.Second

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseArgs(args, stderr)
	if err != nil {
		var invalid *validationError
		if errors.As(err, &invalid) {
			fmt.Fprintln(stderr, "erro:", invalid.Error())
			fmt.Fprintln(stderr, "uso: loadtester --url=URL --requests=N --concurrency=N")
		}
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	report, err := loadtest.Run(ctx, newClient(cfg.concurrency), cfg.rawURL, cfg.requests, cfg.concurrency)
	if err != nil {
		fmt.Fprintln(stderr, "erro:", err)
		return 1
	}
	if err := loadtest.Write(stdout, report); err != nil {
		fmt.Fprintln(stderr, "erro:", err)
		return 1
	}
	return 0
}

type config struct {
	rawURL      string
	requests    int
	concurrency int
}

type validationError struct {
	msg string
}

func (e *validationError) Error() string { return e.msg }

func parseArgs(args []string, stderr io.Writer) (config, error) {
	fs := flag.NewFlagSet("loadtester", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "uso: loadtester --url=URL --requests=N --concurrency=N")
		fs.PrintDefaults()
	}

	rawURL := fs.String("url", "", "URL do serviço a ser testado")
	requests := fs.Int("requests", 0, "Número total de requisições")
	concurrency := fs.Int("concurrency", 0, "Número de chamadas simultâneas")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if fs.NArg() != 0 {
		return config{}, &validationError{msg: "argumento inesperado: " + fs.Arg(0)}
	}
	if err := validateConfig(*rawURL, *requests, *concurrency); err != nil {
		return config{}, err
	}
	return config{rawURL: *rawURL, requests: *requests, concurrency: *concurrency}, nil
}

func validateConfig(rawURL string, requests, concurrency int) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return &validationError{msg: "--url deve ser uma URL absoluta http ou https"}
	}
	if requests <= 0 {
		return &validationError{msg: "--requests deve ser maior que zero"}
	}
	if concurrency <= 0 {
		return &validationError{msg: "--concurrency deve ser maior que zero"}
	}
	return nil
}

func newClient(concurrency int) *http.Client {
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.MaxIdleConnsPerHost = concurrency
	if transport.MaxIdleConns < concurrency {
		transport.MaxIdleConns = concurrency
	}
	return &http.Client{
		Timeout:   requestTimeout,
		Transport: transport,
	}
}
