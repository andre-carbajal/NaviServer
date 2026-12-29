package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var tunnelCmd = &cobra.Command{
	Use:   "tunnel",
	Short: "Manage Playit.gg tunnel agents and server bindings",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var tunnelListCmd = &cobra.Command{
	Use:   "list",
	Short: "List linked Playit.gg agents and their tunnels",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleTunnelList()
	},
}

var tunnelEnableCmd = &cobra.Command{
	Use:   "enable <server-id> <agent-id>",
	Short: "Bind a server to a Playit.gg agent",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleTunnelEnable(args[0], args[1])
	},
}

var tunnelDisableCmd = &cobra.Command{
	Use:   "disable <server-id>",
	Short: "Unbind Playit.gg from a server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleTunnelDisable(args[0])
	},
}

func handleTunnelList() error {
	agents, err := Client.ListPlayitAgents()
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(agents)
	}
	if len(agents) == 0 {
		fmt.Println("No Playit.gg agents linked.")
		return nil
	}
	rows := make([][]string, 0, len(agents))
	for _, a := range agents {
		rows = append(rows, []string{
			a.ID,
			a.Name,
			a.Status,
			strconv.Itoa(len(a.Tunnels)),
		})
	}
	printTable([]string{"ID", "NAME", "STATUS", "TUNNELS"}, rows)
	return nil
}

func handleTunnelEnable(serverID, agentID string) error {
	t, err := Client.EnableServerPlayit(serverID, agentID)
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(t)
	}
	fmt.Printf("Tunnel %s enabled for server %s (address: %s)\n", t.ID, serverID, t.PublicAddress)
	return nil
}

func handleTunnelDisable(serverID string) error {
	if err := Client.DisableServerPlayit(serverID); err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(map[string]any{"server_id": serverID, "disabled": true})
	}
	fmt.Printf("Tunnel disabled for server %s\n", serverID)
	return nil
}

func init() {
	tunnelCmd.AddCommand(tunnelListCmd)
	tunnelCmd.AddCommand(tunnelEnableCmd)
	tunnelCmd.AddCommand(tunnelDisableCmd)
	RootCmd.AddCommand(tunnelCmd)
}
