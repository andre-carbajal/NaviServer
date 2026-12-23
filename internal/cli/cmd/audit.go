package cmd

import (
	"fmt"
	"naviserver/pkg/sdk"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var (
	auditServerID string
	auditAction   string
	auditLimit    int
)

var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Inspect activity audit logs",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var auditListCmd = &cobra.Command{
	Use:   "list",
	Short: "List audit log entries",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if auditLimit < 0 {
			return newValidationError("--limit must be >= 0")
		}
		return handleAuditList(strings.TrimSpace(auditServerID), strings.TrimSpace(auditAction), auditLimit)
	},
}

func handleAuditList(serverID, action string, limit int) error {
	filter := sdk.AuditLogFilter{
		Action: action,
		Limit:  limit,
	}
	var (
		resp *sdk.AuditLogListResponse
		err  error
	)
	if serverID != "" {
		resp, err = Client.ListServerAuditLogs(serverID, filter)
	} else {
		resp, err = Client.ListAuditLogs(filter)
	}
	if err != nil {
		return err
	}

	if isJSONOutput() {
		return printJSON(resp)
	}

	if len(resp.Logs) == 0 {
		fmt.Println("No audit logs found.")
		return nil
	}

	rows := make([][]string, 0, len(resp.Logs))
	for _, entry := range resp.Logs {
		rows = append(rows, []string{
			entry.Timestamp.UTC().Format(time.RFC3339),
			entry.ActorUsername,
			entry.Action,
			entry.ResourceType,
			entry.ResourceID,
			entry.ServerID,
		})
	}
	printTable([]string{"TIMESTAMP", "ACTOR", "ACTION", "RESOURCE", "RESOURCE ID", "SERVER ID"}, rows)
	fmt.Printf("Total: %s\n", strconv.FormatInt(resp.Total, 10))
	return nil
}

func init() {
	auditListCmd.Flags().StringVar(&auditServerID, "server", "", "Filter audit logs by server ID")
	auditListCmd.Flags().StringVar(&auditAction, "action", "", "Filter audit logs by action")
	auditListCmd.Flags().IntVar(&auditLimit, "limit", 50, "Maximum number of audit entries to return")

	auditCmd.AddCommand(auditListCmd)
	RootCmd.AddCommand(auditCmd)
}
