package main

import (
	"fmt"

	"github.com/spf13/cobra"

	apsusync "apsu/cli/internal/sync"
)

var (
	syncHistoryLimit int
	syncHistoryClear bool
)

var syncHistoryCmd = &cobra.Command{
	Use:   "history",
	Short: "Show recent sync sessions from the local sync history",
	RunE: func(cmd *cobra.Command, args []string) error {
		logPath, err := apsusync.GetLogPath()
		if err != nil {
			return failCommand("Failed to resolve sync history path: %v\n", err)
		}
		if syncHistoryClear {
			if err := apsusync.ClearHistory(logPath); err != nil {
				return failCommand("Failed to clear sync history: %v\n", err)
			}
			fmt.Println("Sync history cleared.")
			return nil
		}
		sessions, err := apsusync.ReadHistory(logPath, syncHistoryLimit)
		if err != nil {
			return failCommand("Failed to read sync history: %v\n", err)
		}
		if len(sessions) == 0 {
			fmt.Println("No sync sessions recorded yet.")
			return nil
		}
		for _, session := range sessions {
			fmt.Printf("\n=== %s ===\n", session.Header)
			for _, line := range session.Lines {
				fmt.Println(line)
			}
			if session.Status != "" {
				fmt.Printf("Status: %s", session.Status)
				if session.Summary != "" {
					fmt.Printf(" (%s)", session.Summary)
				}
				fmt.Println()
			}
		}
		return nil
	},
}

func init() {
	syncHistoryCmd.Flags().IntVar(&syncHistoryLimit, "limit", 5, "Number of recent sessions to show")
	syncHistoryCmd.Flags().BoolVar(&syncHistoryClear, "clear", false, "Clear the local sync history")
	syncCmd.AddCommand(syncHistoryCmd)
}
