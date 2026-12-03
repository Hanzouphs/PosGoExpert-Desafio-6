package loadtest_test

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Hanzouphs/PosGoExpert-Desafio-6/internal/loadtest"
)

func TestWriteFormatsReport(t *testing.T) {
	report := loadtest.Report{
		Duration:  1234 * time.Millisecond,
		Total:     10,
		Status200: 6,
		OtherStatuses: map[int]int{
			http.StatusInternalServerError: 1,
			http.StatusNotFound:            3,
		},
	}

	var buf bytes.Buffer
	if err := loadtest.Write(&buf, report); err != nil {
		t.Fatal(err)
	}

	want := strings.Join([]string{
		"Tempo total: 1.234s",
		"Requests realizados: 10",
		"HTTP 200: 6",
		"",
		"Outros status HTTP:",
		"  404: 3",
		"  500: 1",
		"",
		"Erros de rede: 0",
		"",
	}, "\n")
	if buf.String() != want {
		t.Fatalf("relatório:\n%s\nqueria:\n%s", buf.String(), want)
	}
}

func TestWriteWithoutOtherStatuses(t *testing.T) {
	report := loadtest.Report{
		Duration:      200 * time.Millisecond,
		Total:         4,
		Status200:     4,
		NetworkErrors: 0,
	}

	var buf bytes.Buffer
	if err := loadtest.Write(&buf, report); err != nil {
		t.Fatal(err)
	}

	want := strings.Join([]string{
		"Tempo total: 200ms",
		"Requests realizados: 4",
		"HTTP 200: 4",
		"",
		"Outros status HTTP:",
		"  nenhum",
		"",
		"Erros de rede: 0",
		"",
	}, "\n")
	if buf.String() != want {
		t.Fatalf("relatório:\n%s\nqueria:\n%s", buf.String(), want)
	}
}

func TestWriteReturnsWriterError(t *testing.T) {
	err := loadtest.Write(failWriter{}, loadtest.Report{Duration: time.Second})
	if !errors.Is(err, errWrite) {
		t.Fatalf("erro = %v", err)
	}
}

type failWriter struct{}

var errWrite = errors.New("falha de escrita")

func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}
