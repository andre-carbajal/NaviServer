// A provider-free Go adapter skeleton. Build from the SDK module with go build ./examples/go.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

func main() {
	err := sdk.Serve(context.Background(), os.Stdin, os.Stdout, func(ctx context.Context, method string, p json.RawMessage) (any, error) {
		switch method {
		case "handshake":
			return sdk.Manifest{SchemaVersion: 1, ID: "example", Name: "Example", Version: "1.0.0", NaviServerRange: ">=0.0.0", ProtocolMajor: 1, EntryPoint: "example", Platforms: []sdk.Platform{{OS: "linux", Arch: "amd64"}}, Types: []sdk.ServerType{{ID: "example", Name: "Example", Configuration: sdk.Schema{Type: "object"}}}}, nil
		case "reconcile":
			return map[string]bool{"ack": true}, nil
		default:
			return nil, fmt.Errorf("unsupported operation %s", method)
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
