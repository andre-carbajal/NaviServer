package main

import (
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	adapter "naviserver/internal/gameplugins/bedrock"
	"os"
)

func main() {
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
