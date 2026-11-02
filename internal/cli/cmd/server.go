package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"naviserver/pkg/sdk"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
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
	createRecipeID         string
	createRecipeVersion    string
	createRecipeDigest     string
	createRecipeName       string
	createRecipeConfig     string
	createRecipeAccept     []string
	createRecipeRequestID  string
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

var serverCreateRecipeCmd = &cobra.Command{
	Use:   "create-recipe",
	Short: "Create a server from a reviewed recipe revision",
	Long:  "Create a server from an immutable recipe pin. Review every publisher term and pass its ID with --accept-terms.",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if strings.TrimSpace(createRecipeName) == "" || createRecipeID == "" || createRecipeVersion == "" || createRecipeDigest == "" {
			return newValidationError("--name, --recipe-id, --recipe-version and --recipe-digest are required")
		}
		configuration := map[string]any{}
		if err := json.Unmarshal([]byte(createRecipeConfig), &configuration); err != nil || configuration == nil {
			return newValidationError("--configuration must be a JSON object")
		}
		ref := sdk.RecipeRef{ID: createRecipeID, Version: createRecipeVersion, Digest: createRecipeDigest}
		terms, err := Client.GetRecipeTerms(ref)
		if err != nil {
			return fmt.Errorf("load pinned recipe terms: %w", err)
		}
		for _, term := range terms {
			fmt.Fprintf(cmd.ErrOrStderr(), "Review %s (%s): %s\n", term.Title, term.Version, term.URL)
		}
		consent, err := acceptedRecipeTerms(terms, createRecipeAccept)
		if err != nil {
			return err
		}
		requestID := strings.TrimSpace(createRecipeRequestID)
		if requestID == "" {
			requestID = uuid.NewString()
		}
		operation, err := Client.CreateRecipeServer(sdk.RecipeProvisionRequest{
			RequestID: requestID, Name: strings.TrimSpace(createRecipeName), PluginID: "game-recipes", TypeID: "recipe." + createRecipeID,
			Recipe: ref, Configuration: configuration, Consent: consent,
		})
		if err != nil {
			return fmt.Errorf("create recipe server: %w", err)
		}
		if operation.ID == "" || operation.Status != "running" {
			return errors.New("server returned an invalid recipe operation response")
		}
		if isJSONOutput() {
			return printJSON(map[string]any{"action": "create_recipe_server", "status": "accepted", "operation_id": operation.ID, "request_id": requestID, "recipe": ref})
		}
		fmt.Fprintf(cmd.OutOrStdout(), "OK  recipe operation accepted: %s (request %s)\n", operation.ID, requestID)
		return nil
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
	serverCreateRecipeCmd.Flags().StringVar(&createRecipeName, "name", "", "Server name")
	serverCreateRecipeCmd.Flags().StringVar(&createRecipeID, "recipe-id", "", "Recipe ID")
	serverCreateRecipeCmd.Flags().StringVar(&createRecipeVersion, "recipe-version", "", "Immutable recipe version")
	serverCreateRecipeCmd.Flags().StringVar(&createRecipeDigest, "recipe-digest", "", "Immutable recipe SHA-256")
	serverCreateRecipeCmd.Flags().StringVar(&createRecipeConfig, "configuration", "{}", "Recipe configuration as a JSON object")
	serverCreateRecipeCmd.Flags().StringArrayVar(&createRecipeAccept, "accept-terms", nil, "Explicitly accept a reviewed terms ID (repeat once per requirement)")
	serverCreateRecipeCmd.Flags().StringVar(&createRecipeRequestID, "request-id", "", "Idempotency key (reuse with the exact same payload to safely retry)")

	serverCmd.AddCommand(serverListCmd, serverCreateCmd, serverCreateRecipeCmd, serverDeleteCmd, serverStartCmd, serverStopCmd)
	RootCmd.AddCommand(serverCmd)
}

func acceptedRecipeTerms(terms []sdk.ConsentRequirement, accepted []string) ([]sdk.ConsentReceipt, error) {
	if len(terms) == 0 || len(accepted) != len(terms) {
		return nil, newValidationError("review and explicitly accept every listed terms ID with --accept-terms")
	}
	acceptedIDs := make(map[string]bool, len(accepted))
	for _, id := range accepted {
		if acceptedIDs[id] {
			return nil, newValidationError("duplicate --accept-terms ID")
		}
		acceptedIDs[id] = true
	}
	receipts := make([]sdk.ConsentReceipt, 0, len(terms))
	for _, term := range terms {
		if !acceptedIDs[term.ID] {
			return nil, newValidationError("accept all required terms IDs; review the URLs printed above")
		}
		receipts = append(receipts, sdk.ConsentReceipt{ID: term.ID, Version: term.Version})
		delete(acceptedIDs, term.ID)
	}
	if len(acceptedIDs) != 0 {
		return nil, newValidationError("an unknown --accept-terms ID was supplied")
	}
	return receipts, nil
}

func validateCreateLoaderFlags() error {
	is := func(value string, allowed ...string) bool {
		for _, a := range allowed {
			if value == a {
				return true
			}
		}
		return false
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
			s.Loader,
			fmt.Sprintf("%d", s.RAM),
		})
	}

	printTable([]string{"ID", "NAME", "STATUS", "PORT", "VERSION", "LOADER", "RAM_MB"}, rows)
	return nil
}

func handleCreateServer(name, loader string, ram int, async bool) error {
	req := sdk.CreateServerRequest{
		Name:   name,
		Loader: loader,
		LoaderOptions: sdk.LoaderOptions{
			MCVersion:        createMCVersion,
			IncludeSnapshots: createIncludeSnapshots,
			IncludeUnstable:  createIncludeUnstable,
			BuildVersion:     createBuildVersion,
			LoaderVersion:    createLoaderVersion,
		},
		Ram:       ram,
		RequestID: uuid.New().String(),
	}

	if async {
		if err := Client.CreateServer(req); err != nil {
			return fmt.Errorf("create server %s: %w", name, err)
		}

		if isJSONOutput() {
			return printJSON(map[string]any{
				"action":      "create_server",
				"status":      "accepted",
				"server_name": name,
				"request_id":  req.RequestID,
				"mode":        "async",
			})
		}

		fmt.Printf("OK  create command accepted: %s\n", name)
		fmt.Printf("Request ID: %s\n", req.RequestID)
		return nil
	}

	conn, err := connectProgressWS(req.RequestID)
	if err != nil {
		return fmt.Errorf("connect create progress stream: %w", err)
	}
	defer conn.Close()

	if err := Client.CreateServer(req); err != nil {
		return fmt.Errorf("create server %s: %w", name, err)
	}

	lastMsg, err := waitCreateCompletion(conn)
	if err != nil {
		return fmt.Errorf("create server %s: %w", name, err)
	}

	if isJSONOutput() {
		return printJSON(map[string]any{
			"action":      "create_server",
			"status":      "ok",
			"server_name": name,
			"request_id":  req.RequestID,
			"mode":        "sync",
			"message":     lastMsg,
		})
	}

	fmt.Printf("OK  server created: %s\n", name)
	return nil
}

func connectProgressWS(requestID string) (*websocket.Conn, error) {
	wsURL, err := Client.GetWebSocketURL(fmt.Sprintf("/ws/progress/%s", requestID))
	if err != nil {
		return nil, err
	}

	header := http.Header{}
	Client.AddCLIHeaders(header)

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err == nil {
		return conn, nil
	}

	time.Sleep(500 * time.Millisecond)
	conn, _, err = websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		return nil, err
	}

	return conn, nil
}

func waitCreateCompletion(conn *websocket.Conn) (string, error) {
	lastMessage := ""

	for {
		var event sdk.ProgressEvent
		if err := conn.ReadJSON(&event); err != nil {
			if lastMessage == "Server created successfully" {
				return lastMessage, nil
			}
			return "", fmt.Errorf("progress stream closed before completion: %w", err)
		}

		message := strings.TrimSpace(event.Message)
		if message != "" {
			lastMessage = message
		}

		if !isJSONOutput() {
			if event.Progress > 0 {
				fmt.Printf("[%.0f%%] %s\n", event.Progress, message)
			} else {
				fmt.Printf("[....] %s\n", message)
			}
		}

		if event.Progress < 0 || strings.HasPrefix(strings.ToLower(message), "error:") {
			if message == "" {
				message = "server creation failed"
			}
			return "", errors.New(message)
		}

		if message == "Server created successfully" {
			return message, nil
		}
	}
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
