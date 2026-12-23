package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var tunnelCmd = &cobra.Command{
	Use:   "tunnel",
	Short: "Manage reverse tunnels",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var tunnelListCmd = &cobra.Command{
	Use:   "list",
	Short: "List configured tunnels",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleTunnelList()
	},
}

var tunnelStartCmd = &cobra.Command{
	Use:   "start <tunnel-id>",
	Short: "Start a reverse tunnel",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleTunnelStart(args[0])
	},
}

var tunnelStopCmd = &cobra.Command{
	Use:   "stop <tunnel-id>",
	Short: "Stop a reverse tunnel",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleTunnelStop(args[0])
	},
}

func handleTunnelList() error {
	tunnels, err := Client.ListTunnels()
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(tunnels)
	}
	if len(tunnels) == 0 {
		fmt.Println("No tunnels configured.")
		return nil
	}
	rows := make([][]string, 0, len(tunnels))
	for _, t := range tunnels {
		rows = append(rows, []string{
			t.ID,
			t.Name,
			t.Provider,
			t.Status,
			strconv.Itoa(t.LocalPort),
			t.PublicAddress,
		})
	}
	printTable([]string{"ID", "NAME", "PROVIDER", "STATUS", "PORT", "PUBLIC ADDRESS"}, rows)
	return nil
}

func handleTunnelStart(tunnelID string) error {
	t, err := Client.StartTunnel(tunnelID)
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(t)
	}
	fmt.Printf("Tunnel %s started (status: %s)\n", t.ID, t.Status)
	return nil
}

func handleTunnelStop(tunnelID string) error {
	t, err := Client.StopTunnel(tunnelID)
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(t)
	}
	fmt.Printf("Tunnel %s stopped (status: %s)\n", t.ID, t.Status)
	return nil
}

func init() {
	tunnelCmd.AddCommand(tunnelListCmd)
	tunnelCmd.AddCommand(tunnelStartCmd)
	tunnelCmd.AddCommand(tunnelStopCmd)
	RootCmd.AddCommand(tunnelCmd)
}
