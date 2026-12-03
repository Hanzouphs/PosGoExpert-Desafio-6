package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseArgsAcceptsBothFlagForms(t *testing.T) {
	withEquals, err := parseArgs([]string{
		"--url=https://example.com/v1",
		"--requests=10",
		"--concurrency=4",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	withSpaces, err := parseArgs([]string{
		"--url", "https://example.com/v1",
		"--requests", "10",
		"--concurrency", "4",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if withEquals != withSpaces {
		t.Fatalf("formas divergentes: %+v e %+v", withEquals, withSpaces)
	}
}

func TestParseArgsRejectsInvalidParameters(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "ausente", args: nil, want: "--url"},
		{name: "sem esquema", args: []string{"--url=example.com", "--requests=1", "--concurrency=1"}, want: "http ou https"},
		{name: "ftp", args: []string{"--url=ftp://example.com", "--requests=1", "--concurrency=1"}, want: "http ou https"},
		{name: "requests zero", args: []string{"--url=http://example.com", "--requests=0", "--concurrency=1"}, want: "--requests"},
		{name: "concurrency negativa", args: []string{"--url=http://example.com", "--requests=1", "--concurrency=-3"}, want: "--concurrency"},
		{name: "argumento extra", args: []string{"--url=http://example.com", "--requests=1", "--concurrency=1", "sobra"}, want: "inesperado"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseArgs(tc.args, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("erro = %v, queria trecho %q", err, tc.want)
			}
		})
	}
}

func TestRunPrintsReport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("método %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--url=" + server.URL,
		"--requests=5",
		"--concurrency=2",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("código %d, stderr: %s", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr: %s", stderr.String())
	}

	got := stdout.String()
	for _, line := range []string{
		"Requests realizados: 5",
		"HTTP 200: 5",
		"  nenhum",
		"Erros de rede: 0",
	} {
		if !strings.Contains(got, line) {
			t.Fatalf("falta %q em:\n%s", line, got)
		}
	}
}

func TestRunInvalidParametersExit2(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("código %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout deveria ficar vazia: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "uso: loadtester --url=URL --requests=N --concurrency=N") {
		t.Fatalf("stderr: %s", stderr.String())
	}
}

func TestRunUnknownFlagExit2(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--missing=1"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("código %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "flag provided but not defined") {
		t.Fatalf("stderr: %s", stderr.String())
	}
}
