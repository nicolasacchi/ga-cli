package commands

import (
	"fmt"
	"os"

	"github.com/nicolasacchi/clicore/cobrahelp"
	"github.com/nicolasacchi/ga-cli/internal/auth"
	"github.com/spf13/cobra"
)

// Service constructors; tests point them at a local server.
var (
	newDataService  = auth.NewAnalyticsDataService
	newAdminService = auth.NewAnalyticsAdminService
)

// maxRowsPerRequest is the most rows the Data API returns to one request.
const maxRowsPerRequest = 250000

// usageError reports a refused flag value. It exits 3 (validation).
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }
func (e *usageError) ExitCode() int { return 3 }

func checkNotNegative(flag string, n int64) error {
	if n < 0 {
		return &usageError{fmt.Sprintf("--%s must be 0 or more, got %d", flag, n)}
	}
	return nil
}

func note(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "note: "+format+"\n", a...)
}

var rootCmd = &cobra.Command{
	Use:   "ga-cli",
	Short: "Google Analytics 4 CLI",
	Long:  "Command-line tool for Google Analytics 4 Data API and Admin API.\nUses service account or Application Default Credentials.",
}

func SetVersion(v string) {
	rootCmd.Version = v
}

func Execute() error {
	return cobrahelp.Execute(rootCmd)
}

func init() {
	rootCmd.AddCommand(accountsCmd)
	rootCmd.AddCommand(propertiesCmd)
	rootCmd.AddCommand(reportCmd)
	rootCmd.AddCommand(realtimeCmd)
	rootCmd.AddCommand(metadataCmd)
}
