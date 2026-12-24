package main

import (
	"context"
	"encoding/json"
	"fmt"
	adapter "naviserver/internal/gameplugins/bedrock"
	"naviserver/internal/gameplugins/iconassets"
	"os"
	"path/filepath"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--write-assets" {
		if err := iconassets.WriteBedrock(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--write-ui" {
		if err := os.MkdirAll(os.Args[2], 0755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(os.Args[2], "create.html"), adapter.CreationHTML, 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) == 2 && os.Args[1] == "--manifest" {
		m := adapter.Manifest()
		if err := json.NewEncoder(os.Stdout).Encode(m); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// Existing provider libraries print diagnostics; keep the protocol stream private.
	protocol := os.Stdout
	os.Stdout = os.Stderr
	if err := sdk.Serve(context.Background(), os.Stdin, protocol, adapter.Handle); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
