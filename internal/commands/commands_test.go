package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	analyticsadmin "google.golang.org/api/analyticsadmin/v1beta"
	analyticsdata "google.golang.org/api/analyticsdata/v1beta"
	"google.golang.org/api/option"
)

// serve points both API clients at a local server for one test.
func serve(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	oldData, oldAdmin := newDataService, newAdminService
	opts := []option.ClientOption{option.WithEndpoint(srv.URL), option.WithoutAuthentication()}
	newDataService = func(ctx context.Context) (*analyticsdata.Service, error) {
		return analyticsdata.NewService(ctx, opts...)
	}
	newAdminService = func(ctx context.Context) (*analyticsadmin.Service, error) {
		return analyticsadmin.NewService(ctx, opts...)
	}
	t.Cleanup(func() {
		srv.Close()
		newDataService, newAdminService = oldData, oldAdmin
	})
}

// run executes the real command line and returns stdout and stderr.
func run(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	reset := func() {
		reportLimit, reportOffset, realtimeLimit = 100, 0, 100
		metadataSearch, metadataNames = "", false
	}
	reset()
	t.Cleanup(reset)
	oldOut, oldErr := os.Stdout, os.Stderr
	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	os.Stdout, os.Stderr = outW, errW
	outC, errC := make(chan string), make(chan string)
	read := func(r io.Reader, c chan string) { b, _ := io.ReadAll(r); c <- string(b) }
	go read(outR, outC)
	go read(errR, errC)
	rootCmd.SetArgs(args)
	err := rootCmd.Execute()
	_ = outW.Close()
	_ = errW.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	return <-outC, <-errC, err
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not JSON: %v\n%.300s", err, s)
	}
	return m
}

// reportServer has total rows and applies limits like the Data API: 10,000
// rows without a limit, 250,000 at most.
func reportServer(t *testing.T, total int64, metadata string) *int {
	t.Helper()
	calls := 0
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req struct {
			Limit  int64 `json:"limit,string"`
			Offset int64 `json:"offset,string"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Limit == 0 {
			req.Limit = 10000
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"dimensionHeaders":[{"name":"n"}],"rowCount":%d,"metadata":%s,"rows":[`, total, metadata)
		end := min(req.Offset+min(req.Limit, 250000), total)
		for i := req.Offset; i < end; i++ {
			if i > req.Offset {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, `{"dimensionValues":[{"value":"%d"}]}`, i)
		}
		fmt.Fprint(w, `]}`)
	})
	return &calls
}

func TestReportLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		total  int64
		args   []string
		rows   int
		first  string
		calls  int
		notice string
	}{
		{"zero reads past the default of the API", 12000, []string{"--limit", "0"}, 12000, "0", 1, ""},
		{"zero reads past one request", 250003, []string{"--limit", "0"}, 250003, "0", 2, ""},
		{"zero from an offset", 250, []string{"--limit", "0", "--offset", "200"}, 50, "200", 1, ""},
		{"cut", 250, []string{"--limit", "100"}, 100, "0", 1, "showing 100 of 250 rows"},
		{"cut from an offset", 250, []string{"--limit", "100", "--offset", "100"}, 100, "100", 1, "--offset 200"},
		{"last page", 250, []string{"--limit", "100", "--offset", "200"}, 50, "200", 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := reportServer(t, tc.total, "{}")
			out, notes, err := run(t, append([]string{"report", "run", "1", "--dimensions", "n"}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got := decode(t, out)
			rows := got["rows"].([]any)
			if len(rows) != tc.rows || got["row_count"] != float64(tc.total) || *calls != tc.calls {
				t.Fatalf("%d rows, row_count %v, %d calls", len(rows), got["row_count"], *calls)
			}
			last := fmt.Sprint(rows[len(rows)-1].(map[string]any)["n"])
			if rows[0].(map[string]any)["n"] != tc.first || last == tc.first {
				t.Errorf("first row %v, last row %s", rows[0], last)
			}
			if (notes != "") != (tc.notice != "") || !strings.Contains(notes, tc.notice) {
				t.Errorf("stderr = %q, want %q", notes, tc.notice)
			}
		})
	}
}

func TestRealtimeLimits(t *testing.T) {
	reportServer(t, 12000, "{}")
	out, notes, err := run(t, "realtime", "1", "--limit", "0")
	if err != nil || len(decode(t, out)["rows"].([]any)) != 12000 || notes != "" {
		t.Errorf("limit 0: err=%v notes=%q", err, notes)
	}
	out, notes, err = run(t, "realtime", "1", "--limit", "5")
	if err != nil || len(decode(t, out)["rows"].([]any)) != 5 || !strings.Contains(notes, "showing 5 of 12000 rows") {
		t.Errorf("limit 5: err=%v notes=%q", err, notes)
	}
}

func TestNegativeLimitsAreRefused(t *testing.T) {
	calls := reportServer(t, 1, "{}")
	for _, args := range [][]string{
		{"report", "run", "1", "--limit", "-1"},
		{"report", "run", "1", "--offset", "-1"},
		{"realtime", "1", "--limit", "-1"},
	} {
		_, _, err := run(t, args...)
		var coded interface{ ExitCode() int }
		if !errors.As(err, &coded) || coded.ExitCode() != 3 || *calls != 0 {
			t.Errorf("%v: err=%v, %d calls", args, err, *calls)
		}
	}
}

func TestReportQualityWarnings(t *testing.T) {
	reportServer(t, 1, `{"currencyCode":"USD","dataLossFromOtherRow":true,"subjectToThresholding":true,
		"samplingMetadatas":[{"samplesReadCount":"250","samplingSpaceSize":"1000"}]}`)
	out, notes, err := run(t, "report", "run", "1")
	if err != nil {
		t.Fatal(err)
	}
	got := decode(t, out)
	for k, want := range map[string]any{"sampled": true, "sampled_percent": 25.0, "thresholded": true, "data_loss_from_other_row": true, "currency": "USD"} {
		if got[k] != want {
			t.Errorf("%s = %v, want %v", k, got[k], want)
		}
	}
	for _, want := range []string{"25% of the events", "thresholds", "(other)"} {
		if !strings.Contains(notes, want) {
			t.Errorf("stderr lacks %q: %q", want, notes)
		}
	}

	reportServer(t, 1, `{"timeZone":"Etc/UTC"}`)
	out, notes, err = run(t, "report", "run", "1")
	if got = decode(t, out); err != nil || len(got) != 2 || notes != "" {
		t.Errorf("a plain report must stay plain: err=%v out=%v notes=%q", err, got, notes)
	}
}

func TestAccountsListReadsEveryPage(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("pageToken") == "" {
			fmt.Fprint(w, `{"accountSummaries":[{"account":"accounts/1"}],"nextPageToken":"p2"}`)
			return
		}
		fmt.Fprint(w, `{"accountSummaries":[{"account":"accounts/2","propertySummaries":[{"property":"properties/3"}]}]}`)
	})
	out, _, err := run(t, "accounts", "list")
	if err != nil || !strings.Contains(out, "accounts/1") || !strings.Contains(out, "accounts/2") || !strings.Contains(out, "properties/3") {
		t.Fatalf("err=%v out=%s", err, out)
	}
}

func TestMetadataSearchAndNames(t *testing.T) {
	serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"dimensions":[
			{"apiName":"itemName","uiName":"Item name","description":"The name of the item.","category":"Ecommerce"},
			{"apiName":"country","uiName":"Country","description":"Where the user is.","category":"Geography"}],
			"metrics":[{"apiName":"purchaseRevenue","uiName":"Purchase revenue","description":"Sum of revenue.","category":"Ecommerce","type":"TYPE_CURRENCY"}]}`)
	})
	names := func(args ...string) string {
		out, _, err := run(t, append([]string{"metadata", "1"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(decode(t, out))
		return string(b)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--names"}, `{"dimensions":["itemName","country"],"metrics":["purchaseRevenue"]}`},
		{[]string{"--names", "--search", "ECOMMERCE"}, `{"dimensions":["itemName"],"metrics":["purchaseRevenue"]}`},
		{[]string{"--search", "where the user"}, `{"dimensions":[{"apiName":"country","category":"Geography","description":"Where the user is.","uiName":"Country"}],"metrics":[]}`},
		{[]string{"--search", "nothing"}, `{"dimensions":[],"metrics":[]}`},
	} {
		if got := names(tc.args...); got != tc.want {
			t.Errorf("%v\n got %s\nwant %s", tc.args, got, tc.want)
		}
	}
	if got := names(); strings.Count(got, "description") != 3 {
		t.Errorf("without flags everything is printed: %s", got)
	}
}
