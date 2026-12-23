package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var webhookServerID string

var webhookCmd = &cobra.Command{
	Use:   "webhook",
	Short: "Manage global and server webhooks",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var webhookListCmd = &cobra.Command{
	Use:   "list",
	Short: "List webhooks",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleWebhookList(strings.TrimSpace(webhookServerID))
	},
}

var webhookTestCmd = &cobra.Command{
	Use:   "test <webhook-id>",
	Short: "Send a test delivery to a webhook",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleWebhookTest(strings.TrimSpace(webhookServerID), args[0])
	},
}

var webhookDeleteCmd = &cobra.Command{
	Use:   "delete <webhook-id>",
	Short: "Delete a webhook",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleWebhookDelete(strings.TrimSpace(webhookServerID), args[0])
	},
}

func handleWebhookList(serverID string) error {
	hooks, err := Client.ListWebhooks(serverID)
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(hooks)
	}
	if len(hooks) == 0 {
		fmt.Println("No webhooks found.")
		return nil
	}
	rows := make([][]string, 0, len(hooks))
	for _, h := range hooks {
		rows = append(rows, []string{
			h.ID,
			h.Name,
			h.Format,
			strconv.FormatBool(h.Enabled),
			strings.Join(h.Events, ","),
		})
	}
	printTable([]string{"ID", "NAME", "FORMAT", "ENABLED", "EVENTS"}, rows)
	return nil
}

func handleWebhookTest(serverID, webhookID string) error {
	delivery, err := Client.TestWebhook(serverID, webhookID)
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(delivery)
	}
	fmt.Printf("Webhook %s test delivery: success=%t status=%d\n", webhookID, delivery.Success, delivery.StatusCode)
	return nil
}

func handleWebhookDelete(serverID, webhookID string) error {
	if err := Client.DeleteWebhook(serverID, webhookID); err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(map[string]any{"deleted": true, "webhook_id": webhookID})
	}
	fmt.Printf("Webhook %s deleted.\n", webhookID)
	return nil
}

func init() {
	webhookCmd.PersistentFlags().StringVar(&webhookServerID, "server", "", "Scope webhook command to a server ID")
	webhookCmd.AddCommand(webhookListCmd)
	webhookCmd.AddCommand(webhookTestCmd)
	webhookCmd.AddCommand(webhookDeleteCmd)
	RootCmd.AddCommand(webhookCmd)
}
