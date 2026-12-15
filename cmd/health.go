package cmd

import (
	"fmt"
	"sort"
	"time"

	"github.com/nexspence/nxs/internal/client"
	"github.com/spf13/cobra"
)

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Show server health and version",
	Long: "Show server health and version.\n\n" +
		"Exits with status 1 when the server cannot be reached or is not healthy,\n" +
		"so a script can rely on it.",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireClient(); err != nil {
			return err
		}
		// From here on a failure is about the server, not about how the
		// command was typed.
		cmd.SilenceUsage = true

		watch, _ := cmd.Flags().GetBool("watch")
		for {
			err := showHealth()
			if !watch {
				return err
			}
			if err != nil {
				printer.Error(err.Error())
			}
			fmt.Println("\n(refreshing every 5s — Ctrl+C to stop)")
			time.Sleep(5 * time.Second)
		}
	},
}

// showHealth prints one health report and returns an error when the server
// cannot be asked or says it is not healthy.
func showHealth() error {
	info, err := nxsClient.SystemInfo()
	if err != nil {
		return err
	}
	if flagJSON {
		printer.JSON(info)
	} else {
		printer.Table([]string{"FIELD", "VALUE"}, healthRows(info))
	}
	if !info.Healthy() {
		return fmt.Errorf("server is not healthy: %s", info.Status)
	}
	return nil
}

func healthRows(info *client.SystemInfo) [][]string {
	rows := [][]string{{"Status", info.Status}}
	names := make([]string, 0, len(info.Checks))
	for name := range info.Checks {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		rows = append(rows, []string{"Check " + name, info.Checks[name]})
	}
	return append(rows,
		[]string{"Version", orUnknown(info.Version)},
		[]string{"App", orUnknown(info.AppName)},
	)
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func init() {
	healthCmd.Flags().Bool("watch", false, "Refresh every 5 seconds")
	rootCmd.AddCommand(healthCmd)
}
