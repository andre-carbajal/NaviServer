package recipes

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

func (d Document) BuildPlan(instanceDir string, values map[string]any) (sdk.ExecutionPlan, int, error) {
	if err := Validate(d); err != nil {
		return sdk.ExecutionPlan{}, 0, err
	}
	host := HostPlatform()
	if !d.SupportsHost(host.OS, host.Arch, host.Distribution) {
		return sdk.ExecutionPlan{}, 0, errors.New("recipe does not support this host platform")
	}
	configuration := sdk.ApplyDefaults(d.Configuration, values)
	if err := sdk.ValidateConfiguration(d.Configuration, configuration); err != nil {
		return sdk.ExecutionPlan{}, 0, err
	}
	root, err := filepath.Abs(instanceDir)
	if err != nil {
		return sdk.ExecutionPlan{}, 0, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return sdk.ExecutionPlan{}, 0, errors.New("recipe instance directory is unavailable")
	}
	executable, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(d.Execution.Executable)))
	if err != nil {
		return sdk.ExecutionPlan{}, 0, errors.New("recipe executable is unavailable")
	}
	relative, err := filepath.Rel(root, executable)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return sdk.ExecutionPlan{}, 0, errors.New("recipe executable escapes its instance directory")
	}
	info, err := os.Stat(executable)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0) {
		return sdk.ExecutionPlan{}, 0, errors.New("recipe executable must be a regular executable file")
	}
	args := make([]string, len(d.Execution.Args))
	for i, value := range d.Execution.Args {
		args[i], err = renderExecutionValue(value, configuration)
		if err != nil {
			return sdk.ExecutionPlan{}, 0, err
		}
	}
	environment := make(map[string]string, len(d.Execution.Env))
	for key, value := range d.Execution.Env {
		environment[key], err = renderExecutionValue(value, configuration)
		if err != nil {
			return sdk.ExecutionPlan{}, 0, err
		}
	}
	endpoints := make([]sdk.Endpoint, 0, len(d.Execution.Endpoints))
	for _, endpoint := range d.Execution.Endpoints {
		port := endpoint.Port
		if endpoint.PortVariable != "" {
			value, ok := configuration[endpoint.PortVariable]
			if !ok {
				return sdk.ExecutionPlan{}, 0, errors.New("recipe endpoint variable is unavailable")
			}
			port, err = strconv.Atoi(fmt.Sprint(value))
			if err != nil {
				return sdk.ExecutionPlan{}, 0, errors.New("recipe endpoint variable is not an integer")
			}
		}
		endpoints = append(endpoints, sdk.Endpoint{Name: endpoint.Name, Protocol: endpoint.Protocol, Port: port})
	}
	return sdk.ExecutionPlan{
		Executable:   executable,
		Args:         args,
		Directory:    root,
		Env:          environment,
		Endpoints:    endpoints,
		Stop:         sdk.StopPlan{Command: d.Execution.Stop.Command, TimeoutSeconds: d.Execution.Stop.TimeoutSeconds},
		ReadyPattern: d.Execution.Readiness.StdoutPattern,
	}, d.Execution.Readiness.TimeoutSeconds, nil
}

func renderExecutionValue(value string, configuration map[string]any) (string, error) {
	var invalid bool
	rendered := variableRef.ReplaceAllStringFunc(value, func(reference string) string {
		match := variableRef.FindStringSubmatch(reference)
		value, ok := configuration[match[1]]
		if !ok {
			invalid = true
			return ""
		}
		switch value.(type) {
		case string, bool, float64, float32, int, int32, int64, uint, uint32, uint64:
			return fmt.Sprint(value)
		default:
			invalid = true
			return ""
		}
	})
	if invalid {
		return "", errors.New("recipe execution value has a missing or unsupported variable")
	}
	return rendered, nil
}
