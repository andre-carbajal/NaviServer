package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

var fileMu sync.Mutex
var operationMu sync.Mutex
var operationContexts = map[string]context.Context{}

func main() {
	manifestBytes, err := os.ReadFile("manifest.json")
	if err != nil {
		os.Exit(2)
	}
	var manifest sdk.Manifest
	if json.Unmarshal(manifestBytes, &manifest) != nil {
		os.Exit(2)
	}
	generation := nextGeneration()
	peer := sdk.NewClientWithHandler(os.Stdin, os.Stdout, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		switch method {
		case "handshake":
			return manifest, nil
		case "reconcile":
			appendLine("reconciliations", string(params))
			return nil, nil
		case "pid":
			return generation, nil
		case "echo":
			var input struct {
				Value string `json:"value"`
				Delay int    `json:"delayMs"`
			}
			if err := json.Unmarshal(params, &input); err != nil {
				return nil, err
			}
			appendLine("requests", input.Value)
			time.Sleep(time.Duration(input.Delay) * time.Millisecond)
			appendLine("responses", input.Value)
			return input.Value, nil
		case "provision.install", "provision.import", "provision.update":
			var input struct {
				OperationID string `json:"operationId"`
				Kind        string `json:"kind"`
			}
			if err := json.Unmarshal(params, &input); err != nil {
				return nil, err
			}
			operationMu.Lock()
			operationContexts[input.OperationID] = ctx
			operationMu.Unlock()
			if err := sdk.ReportProgress(ctx, sdk.Progress{OperationID: input.OperationID, Message: input.Kind, Percent: 37}); err != nil {
				return nil, err
			}
			<-ctx.Done()
			appendLine("operation-cancellations", input.OperationID)
			return nil, ctx.Err()
		case "operation.status":
			operationMu.Lock()
			defer operationMu.Unlock()
			states := make(map[string]bool, len(operationContexts))
			for id, operationContext := range operationContexts {
				states[id] = operationContext.Err() != nil
			}
			return states, nil
		case "crash":
			os.Exit(9)
		}
		return nil, nil
	}, nil)
	<-peer.Done()
}

func nextGeneration() int {
	b, _ := os.ReadFile("launches")
	generation := strings.Count(string(b), "\n") + 1
	appendLine("launches", "started")
	return generation
}

func appendLine(path, value string) {
	fileMu.Lock()
	defer fileMu.Unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		os.Exit(3)
	}
	defer f.Close()
	_, _ = f.WriteString(value + "\n")
}
