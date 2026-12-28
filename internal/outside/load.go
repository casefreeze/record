package outside

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/casefreeze/kit/history"
)

// limit is far more than a real report needs.
const limit = 10 << 20

var (
	txHash  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	address = regexp.MustCompile(`^[A-Z2-7]{56,69}$`)
)

// Load reads the report published last time for this contract, from a web address or a file. It has to
// be there and be one, so that what was found is not quietly forgotten.
func Load(ctx context.Context, from, contract string) (*Report, error) {
	raw, err := fetch(ctx, from)
	if err != nil {
		return nil, fmt.Errorf("the earlier report: %w", err)
	}
	var report Report
	if err := json.Unmarshal(raw, &report); err != nil {
		return nil, fmt.Errorf("the earlier report is not one: %w", err)
	}
	if report.Contract != contract {
		return nil, fmt.Errorf("the earlier report is for the contract %q, not %s", report.Contract, contract)
	}
	if report.Since == 0 || report.Until < report.Since || report.Found == nil {
		return nil, errors.New("the earlier report does not say what time it covers and what it found")
	}
	for _, f := range report.Found {
		known := f.Kind == history.Stopped || f.Kind == history.Allowed || f.Kind == history.Taken
		if !known || !address.MatchString(f.Account) || !txHash.MatchString(f.Tx) {
			return nil, errors.New("the earlier report has an entry that cannot be right")
		}
	}
	return &report, nil
}

func fetch(ctx context.Context, from string) ([]byte, error) {
	if !strings.HasPrefix(from, "https://") && !strings.HasPrefix(from, "http://") {
		return os.ReadFile(from)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", from, response.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err == nil && len(raw) > limit {
		err = errors.New("it is too big to be a report")
	}
	return raw, err
}
