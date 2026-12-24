package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicolasacchi/ga-cli/internal/output"
	"github.com/spf13/cobra"
)

var (
	metadataSearch string
	metadataNames  bool
)

// metadataMatches reports whether term is in one of the texts, in any case.
func metadataMatches(term string, texts ...string) bool {
	return strings.Contains(strings.ToLower(strings.Join(texts, "\n")), strings.ToLower(term))
}

var metadataCmd = &cobra.Command{
	Use:   "metadata <property-id>",
	Short: "List available dimensions and metrics for a property",
	Long: "List available dimensions and metrics for a property.\n" +
		"The full answer is long: --search keeps the entries that contain a text in their\n" +
		"names, description or category, and --names prints only the API names.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		svc, err := newDataService(ctx)
		if err != nil {
			return err
		}

		name := fmt.Sprintf("properties/%s/metadata", args[0])
		resp, err := svc.Properties.GetMetadata(name).Do()
		if err != nil {
			return err
		}

		type dimInfo struct {
			APIName     string `json:"apiName"`
			UIName      string `json:"uiName"`
			Description string `json:"description"`
			Category    string `json:"category"`
		}
		type metricInfo struct {
			APIName     string `json:"apiName"`
			UIName      string `json:"uiName"`
			Description string `json:"description"`
			Category    string `json:"category"`
			Type        string `json:"type"`
		}

		dims, dimNames := []dimInfo{}, []string{}
		for _, d := range resp.Dimensions {
			if !metadataMatches(metadataSearch, d.ApiName, d.UiName, d.Description, d.Category) {
				continue
			}
			dimNames = append(dimNames, d.ApiName)
			dims = append(dims, dimInfo{
				APIName:     d.ApiName,
				UIName:      d.UiName,
				Description: d.Description,
				Category:    d.Category,
			})
		}

		metrics, metricNames := []metricInfo{}, []string{}
		for _, m := range resp.Metrics {
			if !metadataMatches(metadataSearch, m.ApiName, m.UiName, m.Description, m.Category) {
				continue
			}
			metricNames = append(metricNames, m.ApiName)
			metrics = append(metrics, metricInfo{
				APIName:     m.ApiName,
				UIName:      m.UiName,
				Description: m.Description,
				Category:    m.Category,
				Type:        m.Type,
			})
		}

		if metadataNames {
			return output.PrintJSON(map[string]any{
				"dimensions": dimNames,
				"metrics":    metricNames,
			})
		}
		return output.PrintJSON(map[string]any{
			"dimensions": dims,
			"metrics":    metrics,
		})
	},
}

func init() {
	metadataCmd.Flags().StringVar(&metadataSearch, "search", "", "Only entries that contain this text (API name, UI name, description, category; any case)")
	metadataCmd.Flags().BoolVar(&metadataNames, "names", false, "Print only the API names")
}
