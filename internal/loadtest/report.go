package loadtest

import (
	"fmt"
	"io"
	"sort"
)

// Write prints the load test report in Portuguese.
// Status codes other than 200 are listed in ascending numeric order.
func Write(w io.Writer, report Report) error {
	if _, err := fmt.Fprintf(w, "Tempo total: %s\n", report.Duration); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Requests realizados: %d\n", report.Total); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "HTTP 200: %d\n", report.Status200); err != nil {
		return err
	}
	if _, err := fmt.Fprint(w, "\nOutros status HTTP:\n"); err != nil {
		return err
	}
	if err := writeOtherStatuses(w, report.OtherStatuses); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "\nErros de rede: %d\n", report.NetworkErrors)
	return err
}

func writeOtherStatuses(w io.Writer, statuses map[int]int) error {
	if len(statuses) == 0 {
		_, err := fmt.Fprint(w, "  nenhum\n")
		return err
	}

	codes := make([]int, 0, len(statuses))
	for code := range statuses {
		codes = append(codes, code)
	}
	sort.Ints(codes)

	for _, code := range codes {
		if _, err := fmt.Fprintf(w, "  %d: %d\n", code, statuses[code]); err != nil {
			return err
		}
	}
	return nil
}
