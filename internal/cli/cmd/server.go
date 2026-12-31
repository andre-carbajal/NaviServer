package cmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Manage servers",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var serverDeleteCmd = &cobra.Command{
	Use:   "delete [id]",
	Short: "Delete a server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleDeleteServer(args[0])
	},
}

var serverListCmd = &cobra.Command{
	Use:   "list",
	Short: "List servers",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleListServers()
	},
}

var (
	createName             string
	createLoader           string
	createRAM              int
	createAsync            bool
	createMCVersion        string
	createIncludeSnapshots bool
	createIncludeUnstable  bool
	createBuildVersion     string
	createLoaderVersion    string
)

var serverCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a server",
	Long:  "Create a server with loader-specific options using structured loader fields.",
	Example: "  naviserver-cli server create --name MyServer --loader vanilla --mc-version 1.21.6 --ram 4096\n" +
		"  naviserver-cli server create --name MyPaper --loader paper --mc-version 1.21.6 --build-version 224 --ram 4096",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(createName) == "" {
			return newValidationError("you must specify --name")
		}
		if createRAM <= 0 {
			return newValidationError("--ram must be greater than 0")
		}
		if err := validateCreateLoaderFlags(); err != nil {
			return err
		}
		return handleCreateServer(createName, createLoader, createRAM, createAsync)
	},
}

var serverStartCmd = &cobra.Command{
	Use:   "start [id]",
	Short: "Start a server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleStartServer(args[0])
	},
}

var serverStopCmd = &cobra.Command{
	Use:   "stop [id]",
	Short: "Stop a server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleStopServer(args[0])
	},
}

func init() {
	serverCreateCmd.Flags().StringVar(&createName, "name", "", "Server name")
	serverCreateCmd.Flags().StringVar(&createLoader, "loader", "vanilla", "Server loader")
	serverCreateCmd.Flags().IntVar(&createRAM, "ram", 2048, "Server RAM in MB")
	serverCreateCmd.Flags().BoolVar(&createAsync, "async", false, "Run create request asynchronously")
	serverCreateCmd.Flags().StringVar(&createMCVersion, "mc-version", "", "Minecraft version (default: latest stable)")
	serverCreateCmd.Flags().BoolVar(&createIncludeSnapshots, "include-snapshots", false, "Include snapshots (vanilla)")
	serverCreateCmd.Flags().BoolVar(&createIncludeUnstable, "include-unstable", false, "Include unstable versions (fabric/neoforge)")
	serverCreateCmd.Flags().StringVar(&createBuildVersion, "build-version", "", "Build version (paper)")
	serverCreateCmd.Flags().StringVar(&createLoaderVersion, "loader-version", "", "Loader version (fabric/forge/neoforge)")

	serverCmd.AddCommand(serverListCmd, serverCreateCmd, serverDeleteCmd, serverStartCmd, serverStopCmd)
	RootCmd.AddCommand(serverCmd)
}

func validateCreateLoaderFlags() error {
	is := func(value string, allowed ...string) bool {
		return slices.Contains(allowed, value)
	}
	if createBuildVersion != "" && createLoader != "paper" {
		return newValidationError("--build-version only applies to --loader paper")
	}
	if createIncludeSnapshots && createLoader != "vanilla" {
		return newValidationError("--include-snapshots only applies to --loader vanilla")
	}
	if createIncludeUnstable && !is(createLoader, "fabric", "neoforge") {
		return newValidationError("--include-unstable only applies to --loader fabric|neoforge")
	}
	if createLoaderVersion != "" && !is(createLoader, "fabric", "forge", "neoforge") {
		return newValidationError("--loader-version only applies to --loader fabric|forge|neoforge")
	}
	return nil
}

func handleListServers() error {
	servers, err := Client.ListServers()
	if err != nil {
		return fmt.Errorf("list servers: %w", err)
	}

	if isJSONOutput() {
		return printJSON(map[string]any{
			"action":  "list_servers",
			"status":  "ok",
			"servers": servers,
		})
	}

	rows := make([][]string, 0, len(servers))
	for _, s := range servers {
		rows = append(rows, []string{
			s.ID,
			s.Name,
			s.Status,
			fmt.Sprintf("%d", s.Port),
			s.Version,
			s.TypeID,
		})
	}

	printTable([]string{"ID", "NAME", "STATUS", "PORT", "VERSION", "TYPE"}, rows)
	return nil
}

func handleCreateServer(name, loader string, ram int, async bool) error {
	cfg := map[string]any{
		"loader":           loader,
		"version":          createMCVersion,
		"ram":              ram,
		"includeSnapshots": createIncludeSnapshots,
		"includeUnstable":  createIncludeUnstable,
	}
	if createBuildVersion != "" {
		cfg["buildVersion"] = createBuildVersion
	}
	if createLoaderVersion != "" {
		cfg["loaderVersion"] = createLoaderVersion
	}
	req := map[string]any{
		"name":          name,
		"pluginId":      "minecraft-java",
		"typeId":        "minecraft-java",
		"version":       createMCVersion,
		"configuration": cfg,
	}

	op, err := Client.CreatePluginServer(req)
	if err != nil {
		return fmt.Errorf("create server %s: %w", name, err)
	}

	if isJSONOutput() {
		return printJSON(map[string]any{
			"action":       "create_server",
			"status":       "accepted",
			"server_name":  name,
			"operation_id": op.ID,
			"async":        async,
		})
	}

	fmt.Printf("OK  create command accepted: %s (operation: %s)\n", name, op.ID)
	return nil
}

func handleDeleteServer(id string) error {
	if err := Client.DeleteServer(id); err != nil {
		return fmt.Errorf("delete server %s: %w", id, err)
	}

	if isJSONOutput() {
		return printJSON(map[string]string{
			"action":    "delete_server",
			"server_id": id,
			"status":    "ok",
		})
	}

	fmt.Printf("OK  server deleted: %s\n", id)
	return nil
}

func handleStartServer(id string) error {
	if err := Client.StartServer(id); err != nil {
		return fmt.Errorf("start server %s: %w", id, err)
	}

	if isJSONOutput() {
		return printJSON(map[string]string{
			"action":    "start_server",
			"server_id": id,
			"status":    "ok",
		})
	}

	fmt.Printf("OK  start command sent: %s\n", id)
	return nil
}

func handleStopServer(id string) error {
	if err := Client.StopServer(id); err != nil {
		return fmt.Errorf("stop server %s: %w", id, err)
	}

	if isJSONOutput() {
		return printJSON(map[string]string{
			"action":    "stop_server",
			"server_id": id,
			"status":    "ok",
		})
	}

	fmt.Printf("OK  stop command sent: %s\n", id)
	return nil
}
