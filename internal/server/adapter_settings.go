package server

import (
	"fmt"
	"naviserver/internal/domain"
	"naviserver/internal/jvm"
	"path/filepath"
	"strconv"
	"strings"
)

// ReadAdapterSettings reads only the explicitly supplied installation and server metadata.
func ReadAdapterSettings(srv *domain.Server, root string) (*ServerSettings, error) {
	props, err := parsePropertiesFile(filepath.Join(root, "server.properties"))
	if err != nil {
		return nil, fmt.Errorf("failed to parse server.properties: %w", err)
	}

	settings := &ServerSettings{
		Name:                srv.Name,
		RAM:                 srv.RAM,
		CustomArgs:          srv.CustomArgs,
		Loader:              srv.Loader,
		Version:             srv.Version,
		JavaVersion:         srv.JavaVersion,
		RequiredJavaVersion: jvm.GetJavaVersionForMC(srv.Version),
		Gamemode:            "survival",
		Difficulty:          "easy",
		MOTD:                "A Minecraft Server",
		OnlineMode:          true,
		SpawnProtection:     16,
		PvP:                 true,
		AllowFlight:         false,
		EnableCommandBlock:  false,
		Hardcore:            false,
		MaxPlayers:          20,
		ViewDistance:        10,
		SimulationDistance:  10,
	}

	if val, ok := props.Get("gamemode"); ok && val != "" {
		settings.Gamemode = strings.ToLower(val)
	}
	if val, ok := props.Get("difficulty"); ok && val != "" {
		settings.Difficulty = strings.ToLower(val)
	}
	if val, ok := props.Get("motd"); ok {
		settings.MOTD = val
	}
	if val, ok := props.Get("online-mode"); ok {
		settings.OnlineMode = parseBoolOrDefault(val, settings.OnlineMode)
	}
	if val, ok := props.Get("spawn-protection"); ok {
		settings.SpawnProtection = parseIntOrDefault(val, settings.SpawnProtection)
	}
	if val, ok := props.Get("pvp"); ok {
		settings.PvP = parseBoolOrDefault(val, settings.PvP)
	}
	if val, ok := props.Get("allow-flight"); ok {
		settings.AllowFlight = parseBoolOrDefault(val, settings.AllowFlight)
	}
	if val, ok := props.Get("enable-command-block"); ok {
		settings.EnableCommandBlock = parseBoolOrDefault(
			val,
			settings.EnableCommandBlock,
		)
	}
	if val, ok := props.Get("hardcore"); ok {
		settings.Hardcore = parseBoolOrDefault(val, settings.Hardcore)
	}
	if val, ok := props.Get("white-list"); ok {
		settings.WhiteList = parseBoolOrDefault(val, settings.WhiteList)
	}
	if val, ok := props.Get("enforce-whitelist"); ok {
		settings.EnforceWhitelist = parseBoolOrDefault(val, settings.EnforceWhitelist)
	}
	if val, ok := props.Get("max-players"); ok {
		settings.MaxPlayers = parseIntOrDefault(val, settings.MaxPlayers)
	}
	if val, ok := props.Get("view-distance"); ok {
		settings.ViewDistance = parseIntOrDefault(val, settings.ViewDistance)
	}
	if val, ok := props.Get("simulation-distance"); ok {
		settings.SimulationDistance = parseIntOrDefault(
			val,
			settings.SimulationDistance,
		)
	}

	return settings, nil
}

// ApplyAdapterSettings writes game settings only; the daemon owns persistence and its stopped lease.
func ApplyAdapterSettings(root string, next ServerSettings) error {
	if err := validateSettings(next); err != nil {
		return err
	}

	path := filepath.Join(root, "server.properties")

	props, err := parsePropertiesFile(path)
	if err != nil {
		return fmt.Errorf("failed to parse server.properties: %w", err)
	}

	props.SetMany(map[string]string{
		"gamemode":             strings.ToLower(next.Gamemode),
		"difficulty":           strings.ToLower(next.Difficulty),
		"motd":                 next.MOTD,
		"online-mode":          formatBool(next.OnlineMode),
		"spawn-protection":     strconv.Itoa(next.SpawnProtection),
		"pvp":                  formatBool(next.PvP),
		"allow-flight":         formatBool(next.AllowFlight),
		"enable-command-block": formatBool(next.EnableCommandBlock),
		"hardcore":             formatBool(next.Hardcore),
		"white-list":           formatBool(next.WhiteList),
		"enforce-whitelist":    formatBool(next.EnforceWhitelist),
		"max-players":          strconv.Itoa(next.MaxPlayers),
		"view-distance":        strconv.Itoa(next.ViewDistance),
		"simulation-distance":  strconv.Itoa(next.SimulationDistance),
	})

	if err := props.Write(path); err != nil {
		return fmt.Errorf("failed to write server.properties: %w", err)
	}

	return nil
}
