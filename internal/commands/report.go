package commands

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nicolasacchi/ga-cli/internal/output"
	"github.com/spf13/cobra"
	analyticsdata "google.golang.org/api/analyticsdata/v1beta"
)

var (
	reportStartDate  string
	reportEndDate    string
	reportDimensions string
	reportMetrics    string
	reportLimit      int64
	reportOffset     int64
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Run GA4 reports",
}

var reportRunCmd = &cobra.Command{
	Use:   "run <property-id>",
	Short: "Run a standard GA4 report",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := checkNotNegative("limit", reportLimit); err != nil {
			return err
		}
		if err := checkNotNegative("offset", reportOffset); err != nil {
			return err
		}
		ctx := context.Background()
		svc, err := newDataService(ctx)
		if err != nil {
			return err
		}

		propertyID := args[0]

		startDate := reportStartDate
		if startDate == "" {
			startDate = time.Now().AddDate(0, 0, -7).Format("2006-01-02")
		}
		endDate := reportEndDate
		if endDate == "" {
			endDate = time.Now().AddDate(0, 0, -1).Format("2006-01-02")
		}

		req := &analyticsdata.RunReportRequest{
			DateRanges: []*analyticsdata.DateRange{
				{StartDate: startDate, EndDate: endDate},
			},
		}

		if reportMetrics != "" {
			for _, m := range strings.Split(reportMetrics, ",") {
				req.Metrics = append(req.Metrics, &analyticsdata.Metric{Name: strings.TrimSpace(m)})
			}
		} else {
			req.Metrics = []*analyticsdata.Metric{
				{Name: "sessions"},
				{Name: "activeUsers"},
			}
		}

		if reportDimensions != "" {
			for _, d := range strings.Split(reportDimensions, ",") {
				req.Dimensions = append(req.Dimensions, &analyticsdata.Dimension{Name: strings.TrimSpace(d)})
			}
		}

		name := fmt.Sprintf("properties/%s", propertyID)
		resp, err := runReportPages(svc, name, req, reportLimit, reportOffset)
		if err != nil {
			return err
		}

		if n := int64(len(resp.Rows)); n > 0 && reportOffset+n < resp.RowCount {
			note("showing %d of %d rows; raise --limit (0: all) or continue with --offset %d", n, resp.RowCount, reportOffset+n)
		}
		out := flattenReport(resp)
		noteQuality(out)
		return output.PrintJSON(out)
	},
}

// runReportPages reads limit rows (0: all) from offset, with as many requests
// as the API needs, and returns the first response with the rows of all.
func runReportPages(svc *analyticsdata.Service, name string, req *analyticsdata.RunReportRequest, limit, offset int64) (*analyticsdata.RunReportResponse, error) {
	var first *analyticsdata.RunReportResponse
	for read := int64(0); ; {
		req.Offset = offset + read
		req.Limit = maxRowsPerRequest
		if limit > 0 {
			req.Limit = min(limit-read, maxRowsPerRequest)
		}
		resp, err := svc.Properties.RunReport(name, req).Do()
		if err != nil {
			return nil, err
		}
		if first == nil {
			first = resp
		} else {
			first.Rows = append(first.Rows, resp.Rows...)
		}
		read += int64(len(resp.Rows))
		if len(resp.Rows) == 0 || offset+read >= resp.RowCount || (limit > 0 && read >= limit) {
			return first, nil
		}
	}
}

// addQuality copies what the API says about the reliability of the numbers.
// Each key is present only when it applies.
func addQuality(out map[string]any, md *analyticsdata.ResponseMetaData) {
	if md == nil {
		return
	}
	if len(md.SamplingMetadatas) > 0 {
		out["sampled"] = true
		// The request has one date range, so there is one entry.
		if s := md.SamplingMetadatas[0]; s.SamplingSpaceSize > 0 {
			out["sampled_percent"] = math.Round(1000*float64(s.SamplesReadCount)/float64(s.SamplingSpaceSize)) / 10
		}
	}
	if md.SubjectToThresholding {
		out["thresholded"] = true
	}
	if md.DataLossFromOtherRow {
		out["data_loss_from_other_row"] = true
	}
	if md.CurrencyCode != "" {
		out["currency"] = md.CurrencyCode
	}
}

// noteQuality says on stderr when the numbers are not exact or not complete.
func noteQuality(out map[string]any) {
	if out["sampled"] == true {
		if p, ok := out["sampled_percent"]; ok {
			note("GA4 sampled this report: the numbers are estimates from %v%% of the events", p)
		} else {
			note("GA4 sampled this report: the numbers are estimates")
		}
	}
	if out["thresholded"] == true {
		note("GA4 applied data thresholds: rows with few users may be missing")
	}
	if out["data_loss_from_other_row"] == true {
		note("GA4 grouped some dimension values into an (other) row")
	}
}

func flattenReport(resp *analyticsdata.RunReportResponse) map[string]any {
	var dimHeaders []string
	for _, h := range resp.DimensionHeaders {
		dimHeaders = append(dimHeaders, h.Name)
	}
	var metricHeaders []string
	for _, h := range resp.MetricHeaders {
		metricHeaders = append(metricHeaders, h.Name)
	}

	var rows []map[string]string
	for _, row := range resp.Rows {
		r := make(map[string]string)
		for i, dv := range row.DimensionValues {
			if i < len(dimHeaders) {
				r[dimHeaders[i]] = dv.Value
			}
		}
		for i, mv := range row.MetricValues {
			if i < len(metricHeaders) {
				r[metricHeaders[i]] = mv.Value
			}
		}
		rows = append(rows, r)
	}

	out := map[string]any{
		"row_count": resp.RowCount,
		"rows":      rows,
	}
	addQuality(out, resp.Metadata)
	return out
}

func init() {
	reportRunCmd.Flags().StringVar(&reportStartDate, "start-date", "", "Start date (YYYY-MM-DD, default: 7 days ago)")
	reportRunCmd.Flags().StringVar(&reportEndDate, "end-date", "", "End date (YYYY-MM-DD, default: yesterday)")
	reportRunCmd.Flags().StringVar(&reportDimensions, "dimensions", "", "Comma-separated dimensions (e.g. date,country)")
	reportRunCmd.Flags().StringVar(&reportMetrics, "metrics", "", "Comma-separated metrics (e.g. sessions,activeUsers)")
	reportRunCmd.Flags().Int64Var(&reportLimit, "limit", 100, "Max rows to return (0: all)")
	reportRunCmd.Flags().Int64Var(&reportOffset, "offset", 0, "Row offset for pagination")
	reportCmd.AddCommand(reportRunCmd)
}
