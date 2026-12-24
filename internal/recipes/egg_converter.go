package recipes

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"gopkg.in/yaml.v3"
)

// EggConversionResult is the structured output of ConvertEgg.
type EggConversionResult struct {
	Recipe          Document `json:"recipe"`
	Warnings        []string `json:"warnings"`
	ConvertedFields []string `json:"converted_fields"`
}

type eggDocument struct {
	Meta struct {
		Version string `json:"version" yaml:"version"`
	} `json:"meta" yaml:"meta"`
	Name          string        `json:"name" yaml:"name"`
	Author        string        `json:"author" yaml:"author"`
	Description   string        `json:"description" yaml:"description"`
	DockerImage     string            `json:"docker_image" yaml:"docker_image"`
	DockerImages    any               `json:"docker_images" yaml:"docker_images"`
	Startup         string            `json:"startup" yaml:"startup"`
	StartupCommands map[string]string `json:"startup_commands" yaml:"startup_commands"`
	ScriptInstall   string            `json:"script_install" yaml:"script_install"`
	Config        eggConfig     `json:"config" yaml:"config"`
	Scripts       eggScripts    `json:"scripts" yaml:"scripts"`
	Variables     []eggVariable `json:"variables" yaml:"variables"`
}

type eggConfig struct {
	Startup any    `json:"startup" yaml:"startup"`
	Stop    string `json:"stop" yaml:"stop"`
}

type eggScripts struct {
	Installation struct {
		Script     string `json:"script" yaml:"script"`
		Container  string `json:"container" yaml:"container"`
		Entrypoint string `json:"entrypoint" yaml:"entrypoint"`
	} `json:"installation" yaml:"installation"`
}

type eggVariable struct {
	Name         string `json:"name" yaml:"name"`
	Description  string `json:"description" yaml:"description"`
	EnvVariable  string `json:"env_variable" yaml:"env_variable"`
	DefaultValue any    `json:"default_value" yaml:"default_value"`
	UserViewable bool   `json:"user_viewable" yaml:"user_viewable"`
	UserEditable bool   `json:"user_editable" yaml:"user_editable"`
	Rules        any    `json:"rules" yaml:"rules"`
	FieldType    string `json:"field_type" yaml:"field_type"`
}

var (
	eggPlaceholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
	validVarNameRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	nonSlugRe        = regexp.MustCompile(`[^a-z0-9._-]+`)
)

// ConvertEgg converts a Pterodactyl (PTDL_v1/PTDL_v2 JSON) or Pelican (PLCN_v3 JSON/YAML)
// egg definition into a data-only NaviServer Game Recipe v2 draft.
//
// Security invariant: installation scripts are NEVER executed or embedded in the output recipe.
func ConvertEgg(content string, format string) (*EggConversionResult, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, errors.New("egg content is empty")
	}
	if len(trimmed) > MaxDocument*4 {
		return nil, errors.New("egg content exceeds maximum allowed size")
	}

	fmtNorm := strings.ToLower(strings.TrimSpace(format))
	if fmtNorm != "" && fmtNorm != "json" && fmtNorm != "yaml" && fmtNorm != "yml" {
		return nil, fmt.Errorf("unsupported egg format %q (expected json or yaml)", format)
	}

	var egg eggDocument
	var parseErr error
	switch fmtNorm {
	case "json":
		parseErr = json.Unmarshal([]byte(trimmed), &egg)
	case "yaml", "yml":
		parseErr = yaml.Unmarshal([]byte(trimmed), &egg)
	default:
		if strings.HasPrefix(trimmed, "{") {
			parseErr = json.Unmarshal([]byte(trimmed), &egg)
		} else {
			parseErr = yaml.Unmarshal([]byte(trimmed), &egg)
		}
	}
	if parseErr != nil {
		return nil, fmt.Errorf("failed to parse egg document: %w", parseErr)
	}

	metaVersion := strings.TrimSpace(egg.Meta.Version)
	if metaVersion != "" && metaVersion != "PTDL_v1" && metaVersion != "PTDL_v2" && metaVersion != "PLCN_v3" {
		return nil, fmt.Errorf("unsupported egg meta.version %q (supported: PTDL_v1, PTDL_v2, PLCN_v3)", metaVersion)
	}
	if strings.TrimSpace(egg.Name) == "" {
		return nil, errors.New("egg document is missing required 'name' field")
	}

	warnings := []string{}
	converted := []string{}

	name := strings.TrimSpace(egg.Name)
	id := slugifyRecipeID(name)
	converted = append(converted, "name")

	var descParts []string
	if d := strings.TrimSpace(egg.Description); d != "" {
		descParts = append(descParts, d)
		converted = append(converted, "description")
	}
	if a := strings.TrimSpace(egg.Author); a != "" {
		descParts = append(descParts, "Original egg author: "+a)
		converted = append(converted, "author")
	}

	// Data-only security invariant: never execute or embed installation scripts.
	if strings.TrimSpace(egg.Scripts.Installation.Script) != "" || strings.TrimSpace(egg.ScriptInstall) != "" {
		warnings = append(warnings, "Installation script (script_install / scripts.installation.script) was omitted for data-only security. Package installation files as a pinned HTTPS archive with a SHA-256 digest in artifact.")
	}

	// Docker images are not executed by NaviServer recipes.
	if hasDockerImages(egg.DockerImage, egg.DockerImages) {
		warnings = append(warnings, "Docker images (docker_images) were omitted. NaviServer recipes run pinned native or archive artifacts; verify execution.executable and artifact fields.")
	}

	// Map variables into Configuration schema properties.
	props := make(map[string]sdk.Schema)
	required := []string{}
	portVarName := "SERVER_PORT"
	defaultPort := 25565

	if len(egg.Variables) > 0 {
		converted = append(converted, "variables")
	}
	for _, v := range egg.Variables {
		key := sanitizeVarName(v.EnvVariable)
		if key == "" {
			key = sanitizeVarName(v.Name)
		}
		if key == "" {
			warnings = append(warnings, fmt.Sprintf("Skipped egg variable %q with unusable env_variable identifier.", v.Name))
			continue
		}

		rules := parseEggRules(v.Rules)
		propSchema := buildVariableSchema(v, rules)

		// Detect explicit port variable if present.
		upperKey := strings.ToUpper(key)
		if upperKey == "SERVER_PORT" || upperKey == "PORT" || upperKey == "GAME_PORT" {
			portVarName = key
			minPort := 1.0
			maxPort := 65535.0
			propSchema.Type = "integer"
			propSchema.Minimum = &minPort
			propSchema.Maximum = &maxPort
			if p, ok := toInt(propSchema.Default); ok && p >= 1 && p <= 65535 {
				defaultPort = p
				propSchema.Default = p
			} else {
				propSchema.Default = defaultPort
			}
		}

		props[key] = propSchema
		if hasRule(rules, "required") {
			required = append(required, key)
		}
	}

	// Ensure port variable exists and is a bounded integer 1..65535.
	if _, exists := props[portVarName]; !exists {
		minPort := 1.0
		maxPort := 65535.0
		props[portVarName] = sdk.Schema{
			Type:        "integer",
			Title:       "Server Port",
			Description: "Primary game server port",
			Minimum:     &minPort,
			Maximum:     &maxPort,
			Default:     defaultPort,
		}
		required = append(required, portVarName)
	}
	sort.Strings(required)
	required = dedupeStrings(required)
	converted = append(converted, "default_port")

	// Parse startup command into executable + args.
	executable := "bin/server"
	var args []string
	startup, startupCmdWarnings := resolveEggStartupCommand(egg.Startup, egg.StartupCommands)
	warnings = append(warnings, startupCmdWarnings...)
	if startup != "" {
		converted = append(converted, "startup")
		parsedExec, parsedArgs, startupWarnings := parseStartupCommand(startup, props)
		executable = parsedExec
		args = parsedArgs
		warnings = append(warnings, startupWarnings...)
	} else {
		warnings = append(warnings, "Egg had no startup command; defaulted execution.executable to 'bin/server'.")
	}

	// Readiness config.
	stdoutPattern := extractReadinessPattern(egg.Config.Startup)
	if stdoutPattern != "" {
		converted = append(converted, "readiness")
	} else {
		stdoutPattern = "^Server ready$"
		warnings = append(warnings, "Egg did not specify a startup readiness pattern; defaulted execution.readiness.stdoutPattern to '^Server ready$'.")
	}

	// Stop config.
	stopCmd := strings.TrimSpace(egg.Config.Stop)
	if stopCmd == "" || strings.HasPrefix(stopCmd, "^") || strings.ContainsAny(stopCmd, "\r\n\x00") {
		if stopCmd != "" {
			warnings = append(warnings, fmt.Sprintf("Egg stop command %q is a signal or multi-line value; defaulted execution.stop.command to 'stop'.", stopCmd))
		}
		stopCmd = "stop"
	} else {
		converted = append(converted, "stop")
	}

	warnings = append(warnings, "Placeholder artifact URL, SHA-256 digest, and upstream terms were generated; replace them with verified HTTPS values before importing this recipe.")

	doc := Document{
		SchemaVersion: ProviderSchemaVersion,
		ID:            id,
		Name:          name,
		Version:       "1.0.0",
		Platforms: []sdk.Platform{
			{OS: "linux", Arch: "amd64"},
		},
		Capabilities: sdk.Capabilities{
			Console: true,
			Files:   true,
			Backups: true,
		},
		Configuration: sdk.Schema{
			Type:        "object",
			Title:       name + " Configuration",
			Description: strings.Join(descParts, "\n"),
			Properties:  props,
			Required:    required,
		},
		Terms: []sdk.ConsentRequirement{
			{
				ID:      "upstream-terms",
				Title:   "Upstream Game Server Terms",
				URL:     "https://example.invalid/terms",
				Version: "1",
			},
		},
		Artifact: Artifact{
			URL:    "https://example.invalid/replace-with-artifact.tar.gz",
			SHA256: strings.Repeat("0", 64),
			Format: "tar.gz",
		},
		Execution: Execution{
			Executable: executable,
			Args:       args,
			Endpoints: []Endpoint{
				{
					Name:         "game",
					Protocol:     "tcp",
					PortVariable: portVarName,
				},
			},
			Readiness: Readiness{
				StdoutPattern:  stdoutPattern,
				TimeoutSeconds: 60,
			},
			Stop: Stop{
				Command:        stopCmd,
				TimeoutSeconds: 30,
			},
		},
	}

	if err := Validate(doc); err != nil {
		return nil, fmt.Errorf("converted recipe failed validation: %w", err)
	}

	return &EggConversionResult{
		Recipe:          doc,
		Warnings:        warnings,
		ConvertedFields: converted,
	}, nil
}

func slugifyRecipeID(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, ".-_")
	if len(s) > 64 {
		s = strings.TrimRight(s[:64], ".-_")
	}
	if s == "" || !identifier.MatchString(s) {
		return "imported-egg"
	}
	return s
}

func sanitizeVarName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	res := b.String()
	if res == "" || !validVarNameRe.MatchString(res) {
		return ""
	}
	return res
}

func hasDockerImages(single string, multi any) bool {
	if strings.TrimSpace(single) != "" {
		return true
	}
	switch v := multi.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(v) != ""
	case map[string]any:
		return len(v) > 0
	case map[any]any:
		return len(v) > 0
	case []any:
		return len(v) > 0
	default:
		return true
	}
}

func parseEggRules(raw any) []string {
	var out []string
	switch v := raw.(type) {
	case string:
		for part := range strings.SplitSeq(v, "|") {
			p := strings.ToLower(strings.TrimSpace(part))
			if p != "" {
				out = append(out, p)
			}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				for part := range strings.SplitSeq(s, "|") {
					p := strings.ToLower(strings.TrimSpace(part))
					if p != "" {
						out = append(out, p)
					}
				}
			}
		}
	case []string:
		for _, s := range v {
			for part := range strings.SplitSeq(s, "|") {
				p := strings.ToLower(strings.TrimSpace(part))
				if p != "" {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func hasRule(rules []string, target string) bool {
	return slices.Contains(rules, target)
}

func buildVariableSchema(v eggVariable, rules []string) sdk.Schema {
	schemaType := "string"
	if hasRule(rules, "integer") || hasRule(rules, "int") {
		schemaType = "integer"
	} else if hasRule(rules, "numeric") || hasRule(rules, "float") {
		schemaType = "number"
	} else if hasRule(rules, "boolean") || hasRule(rules, "bool") {
		schemaType = "boolean"
	}

	s := sdk.Schema{
		Type:        schemaType,
		Title:       strings.TrimSpace(v.Name),
		Description: strings.TrimSpace(v.Description),
	}

	if v.DefaultValue != nil {
		switch schemaType {
		case "integer":
			if n, ok := toInt(v.DefaultValue); ok {
				s.Default = n
			}
		case "number":
			if f, ok := toFloat(v.DefaultValue); ok {
				s.Default = f
			}
		case "boolean":
			if b, ok := toBool(v.DefaultValue); ok {
				s.Default = b
			}
		default:
			strVal := fmt.Sprint(v.DefaultValue)
			if strVal != "" {
				s.Default = strVal
			}
		}
	}
	return s
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case json.Number:
		n, err := x.Int64()
		return int(n), err == nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return n, err == nil
	default:
		return 0, false
	}
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func toBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case int:
		return x != 0, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(x))
		return b, err == nil
	default:
		return false, false
	}
}

func parseStartupCommand(startup string, props map[string]sdk.Schema) (string, []string, []string) {
	tokens := splitCommandTokens(startup)
	if len(tokens) == 0 {
		return "bin/server", nil, []string{"Could not parse startup command; defaulted execution.executable to 'bin/server'."}
	}

	var warnings []string
	rawExec := strings.TrimPrefix(tokens[0], "./")
	executable := rawExec
	if !safeRelativePath(executable) || strings.Contains(executable, "{{") {
		warnings = append(warnings, fmt.Sprintf("Startup executable %q is not a safe relative path; defaulted execution.executable to 'bin/server'. Review and adjust manually.", tokens[0]))
		executable = "bin/server"
	}

	var args []string
	unknownVars := map[string]bool{}
	for _, tok := range tokens[1:] {
		var validRefs []string
		converted := eggPlaceholderRe.ReplaceAllStringFunc(tok, func(match string) string {
			sub := eggPlaceholderRe.FindStringSubmatch(match)
			if len(sub) < 2 {
				return ""
			}
			varName := sub[1]
			if _, ok := props[varName]; ok {
				sentinel := fmt.Sprintf("\x01VAR_%d\x02", len(validRefs))
				validRefs = append(validRefs, "{{var:"+varName+"}}")
				return sentinel
			}
			unknownVars[varName] = true
			return varName
		})
		// Strip any stray braces so template validation cannot fail.
		converted = strings.ReplaceAll(converted, "{{", "")
		converted = strings.ReplaceAll(converted, "}}", "")
		converted = strings.ReplaceAll(converted, "\x00", "")
		for i, ref := range validRefs {
			converted = strings.ReplaceAll(converted, fmt.Sprintf("\x01VAR_%d\x02", i), ref)
		}
		if converted != "" {
			args = append(args, converted)
		}
	}

	if len(unknownVars) > 0 {
		names := make([]string, 0, len(unknownVars))
		for k := range unknownVars {
			names = append(names, k)
		}
		sort.Strings(names)
		warnings = append(warnings, fmt.Sprintf("Startup command referenced undeclared egg variables (%s); replaced with literal placeholders for manual review.", strings.Join(names, ", ")))
	}

	return executable, args, warnings
}

func splitCommandTokens(cmd string) []string {
	var tokens []string
	var cur strings.Builder
	var quote rune
	for _, r := range cmd {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func extractReadinessPattern(raw any) string {
	var done string
	switch v := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return ""
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			if d, ok := obj["done"].(string); ok {
				done = strings.TrimSpace(d)
			}
		}
	case map[string]any:
		if d, ok := v["done"].(string); ok {
			done = strings.TrimSpace(d)
		}
	case map[any]any:
		if d, ok := v["done"].(string); ok {
			done = strings.TrimSpace(d)
		}
	}
	if done == "" {
		return ""
	}
	pattern := regexp.QuoteMeta(done)
	if len(pattern) > 256 {
		pattern = pattern[:256]
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return ""
	}
	return pattern
}

func resolveEggStartupCommand(startup string, commands map[string]string) (string, []string) {
	if trimmed := strings.TrimSpace(startup); trimmed != "" {
		return trimmed, nil
	}
	if len(commands) == 0 {
		return "", nil
	}

	keys := make([]string, 0, len(commands))
	for k, v := range commands {
		if strings.TrimSpace(v) != "" {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", nil
	}
	sort.Strings(keys)

	selectedKey := keys[0]
	for _, k := range keys {
		if strings.EqualFold(strings.TrimSpace(k), "default") {
			selectedKey = k
			break
		}
	}

	var warnings []string
	if len(keys) > 1 {
		warnings = append(warnings, fmt.Sprintf("Pelican startup_commands defined %d entries; imported %q and omitted other variants.", len(keys), selectedKey))
	}
	return strings.TrimSpace(commands[selectedKey]), warnings
}

func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}
