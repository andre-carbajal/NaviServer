package server

import (
	"fmt"
	"path/filepath"
)

func UpdateServerProperties(serverDir string, port int) error {
	path := filepath.Join(serverDir, "server.properties")
	props, err := parsePropertiesFile(path)
	if err != nil {
		return err
	}
	updates := map[string]string{
		"server-port": fmt.Sprintf("%d", port),
	}
	if _, ok := props.Get("white-list"); !ok {
		updates["white-list"] = "false"
	}
	if _, ok := props.Get("enforce-whitelist"); !ok {
		updates["enforce-whitelist"] = "false"
	}
	props.SetMany(updates)
	return props.Write(path)
}
