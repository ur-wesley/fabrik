package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func newConfigCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "config",
		Short: "Project settings in .fabrik/config.toml",
		Long: `Read and edit per-project Fabrik settings stored in .fabrik/config.toml.
Legacy .fabrik/config.yaml files are read as a non-destructive fallback.`,
	}
	root.PersistentFlags().Bool("json", false, "machine-readable JSON output")
	root.AddCommand(
		newConfigShowCmd(),
		newConfigGetCmd(),
		newConfigSetCmd(),
		newConfigPathCmd(),
		newConfigMigrateCmd(),
	)
	return root
}

func newConfigShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print the resolved project config",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := configRepoRoot()
			if err != nil {
				return err
			}
			cfg, err := store.LoadProjectConfig(root)
			if err != nil {
				return err
			}
			if configWantsJSON(cmd) {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(cfg)
			}
			return store.EncodeProjectConfig(cmd.OutOrStdout(), cfg)
		},
	}
}

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Print one config value (for example sync.issues or project.apps)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := configRepoRoot()
			if err != nil {
				return err
			}
			cfg, err := store.LoadProjectConfig(root)
			if err != nil {
				return err
			}
			value, err := configGetValue(cfg, args[0])
			if err != nil {
				return err
			}
			writeOutLn(cmd, value)
			return nil
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set one config value and write .fabrik/config.toml atomically",
		Long: `Set one config value. Booleans accept true/false, lists accept a JSON array
or comma-separated values, and maps accept a JSON object.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := configRepoRoot()
			if err != nil {
				return err
			}
			cfg, err := store.LoadProjectConfig(root)
			if err != nil {
				return err
			}
			if err := configSetValue(&cfg, args[0], args[1]); err != nil {
				return err
			}
			if err := store.SaveProjectConfig(root, cfg); err != nil {
				return err
			}
			value, gerr := configGetValue(cfg, args[0])
			if gerr != nil {
				value = args[1]
			}
			writeOutLn(cmd, args[0]+" = "+value)
			return nil
		},
	}
}

func newConfigPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Print the canonical .fabrik/config.toml path",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := configRepoRoot()
			if err != nil {
				return err
			}
			writeOutLn(cmd, store.ProjectConfigTOMLPath(root))
			return nil
		},
	}
}

func newConfigMigrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Write .fabrik/config.toml from the resolved YAML/TOML config",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := configRepoRoot()
			if err != nil {
				return err
			}
			cfg, err := store.LoadProjectConfig(root)
			if err != nil {
				return err
			}
			if err := store.SaveProjectConfig(root, cfg); err != nil {
				return err
			}
			writeOutLn(cmd, "wrote "+store.ProjectConfigTOMLPath(root))
			return nil
		},
	}
}

func configWantsJSON(cmd *cobra.Command) bool {
	value, err := cmd.Flags().GetBool("json")
	return err == nil && value
}

// configRepoRoot resolves the project root from --repo/-C, falling back to the
// absolute working directory when the repo has no Fabrik store yet.
func configRepoRoot() (string, error) {
	start := repoStartDir()
	if root, ok := store.RepoRoot(start); ok {
		return root, nil
	}
	return filepath.Abs(start)
}

// configGetValue resolves a dotted key such as sync.issues or project.tools.rtk.
func configGetValue(cfg store.ProjectConfig, key string) (string, error) {
	value, err := resolveConfigValue(cfg, key)
	if err != nil {
		return "", err
	}
	return formatConfigValue(value), nil
}

func resolveConfigValue(cfg store.ProjectConfig, key string) (reflect.Value, error) {
	parts := splitConfigKey(key)
	if len(parts) == 0 {
		return reflect.Value{}, fmt.Errorf("empty config key")
	}
	current := reflect.ValueOf(cfg)
	for _, part := range parts {
		current = derefValue(current)
		if !current.IsValid() {
			return reflect.Value{}, fmt.Errorf("unknown config key %q", key)
		}
		//nolint:exhaustive // reflect.Kind has many variants; default handles the rest.
		switch current.Kind() {
		case reflect.Struct:
			field, ok := configStructField(current, part)
			if !ok {
				return reflect.Value{}, fmt.Errorf("unknown config key %q", key)
			}
			current = field
		case reflect.Map:
			value, ok := configMapValue(current, part)
			if !ok {
				return reflect.Value{}, fmt.Errorf("unknown config key %q", key)
			}
			current = value
		default:
			return reflect.Value{}, fmt.Errorf("config key %q has no subkey %q", key, part)
		}
	}
	return current, nil
}

// configSetValue assigns raw to a dotted key, updating maps in place.
func configSetValue(cfg *store.ProjectConfig, key, raw string) error {
	parts := splitConfigKey(key)
	if len(parts) == 0 {
		return fmt.Errorf("empty config key")
	}

	current := reflect.ValueOf(cfg).Elem()
	for i, part := range parts {
		current = derefValue(current)
		if !current.IsValid() {
			return fmt.Errorf("unknown config key %q", key)
		}
		last := i == len(parts)-1
		//nolint:exhaustive // reflect.Kind has many variants; default handles the rest.
		switch current.Kind() {
		case reflect.Struct:
			field, ok := configStructField(current, part)
			if !ok {
				return fmt.Errorf("unknown config key %q", key)
			}
			if last {
				return assignConfigValue(field, raw)
			}
			current = field
		case reflect.Map:
			if !last {
				return fmt.Errorf("config key %q: nested map values are not supported", key)
			}
			return assignConfigMapEntry(current, part, raw)
		default:
			return fmt.Errorf("unknown config key %q", key)
		}
	}
	return fmt.Errorf("unknown config key %q", key)
}

func splitConfigKey(key string) []string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, ".")
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			return nil
		}
	}
	return parts
}

func derefValue(value reflect.Value) reflect.Value {
	for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
		if value.IsNil() {
			return reflect.Value{}
		}
		value = value.Elem()
	}
	return value
}

func configStructField(value reflect.Value, name string) (reflect.Value, bool) {
	typ := value.Type()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.PkgPath != "" {
			continue
		}
		tag := strings.Split(field.Tag.Get("toml"), ",")[0]
		if tag == "" {
			tag = strings.ToLower(field.Name)
		}
		if tag == name {
			return value.Field(i), true
		}
	}
	return reflect.Value{}, false
}

func configMapValue(value reflect.Value, key string) (reflect.Value, bool) {
	if value.Type().Key().Kind() != reflect.String || value.IsNil() {
		return reflect.Value{}, false
	}
	found := value.MapIndex(reflect.ValueOf(key).Convert(value.Type().Key()))
	if !found.IsValid() {
		return reflect.Value{}, false
	}
	return found, true
}

func assignConfigValue(field reflect.Value, raw string) error {
	if field.Kind() == reflect.Pointer {
		if field.Type().Elem().Kind() != reflect.Bool {
			return fmt.Errorf("unsupported pointer config value %s", field.Type())
		}
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return fmt.Errorf("expected true or false: %w", err)
		}
		ptr := reflect.New(field.Type().Elem())
		ptr.Elem().SetBool(parsed)
		field.Set(ptr)
		return nil
	}

	//nolint:exhaustive // reflect.Kind has many variants; default handles the rest.
	switch field.Kind() {
	case reflect.String:
		field.SetString(raw)
	case reflect.Bool:
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return fmt.Errorf("expected true or false: %w", err)
		}
		field.SetBool(parsed)
	case reflect.Slice:
		if field.Type().Elem().Kind() != reflect.String {
			return fmt.Errorf("unsupported slice config value %s", field.Type())
		}
		values, err := parseStringList(raw)
		if err != nil {
			return err
		}
		field.Set(reflect.ValueOf(values))
	case reflect.Map:
		return assignConfigMapLiteral(field, raw)
	default:
		return fmt.Errorf("unsupported config value type %s", field.Type())
	}
	return nil
}

func parseStringList(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var values []string
		if err := json.Unmarshal([]byte(trimmed), &values); err != nil {
			return nil, fmt.Errorf("parse list %q: %w", raw, err)
		}
		if values == nil {
			values = []string{}
		}
		return values, nil
	}
	parts := strings.Split(trimmed, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmedPart := strings.TrimSpace(part); trimmedPart != "" {
			values = append(values, trimmedPart)
		}
	}
	return values, nil
}

func assignConfigMapLiteral(field reflect.Value, raw string) error {
	//nolint:exhaustive // reflect.Kind has many variants; default handles the rest.
	switch field.Type().Elem().Kind() {
	case reflect.String:
		var values map[string]string
		if err := json.Unmarshal([]byte(raw), &values); err != nil {
			return fmt.Errorf("expected a JSON object of strings: %w", err)
		}
		field.Set(reflect.ValueOf(values))
	case reflect.Interface:
		var values map[string]any
		if err := json.Unmarshal([]byte(raw), &values); err != nil {
			return fmt.Errorf("expected a JSON object: %w", err)
		}
		field.Set(reflect.ValueOf(values))
	default:
		return fmt.Errorf("unsupported map config value %s", field.Type())
	}
	return nil
}

func assignConfigMapEntry(mapping reflect.Value, key, raw string) error {
	if mapping.Type().Key().Kind() != reflect.String {
		return fmt.Errorf("unsupported map key type %s", mapping.Type().Key())
	}
	if mapping.IsNil() {
		mapping.Set(reflect.MakeMap(mapping.Type()))
	}
	elemType := mapping.Type().Elem()
	var value reflect.Value
	//nolint:exhaustive // reflect.Kind has many variants; default handles the rest.
	switch elemType.Kind() {
	case reflect.String:
		value = reflect.ValueOf(raw)
	case reflect.Interface:
		value = reflect.ValueOf(parseScalar(raw))
	default:
		return fmt.Errorf("unsupported map value type %s", elemType)
	}
	mapping.SetMapIndex(reflect.ValueOf(key).Convert(mapping.Type().Key()), value)
	return nil
}

// parseScalar best-effort converts a CLI string into a TOML-friendly scalar.
func parseScalar(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if parsed, err := strconv.ParseBool(trimmed); err == nil {
		return parsed
	}
	if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return parsed
	}
	if parsed, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return parsed
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			return parsed
		}
	}
	return raw
}

func formatConfigValue(value reflect.Value) string {
	value = derefValue(value)
	if !value.IsValid() {
		return "null"
	}
	//nolint:exhaustive // reflect.Kind has many variants; default handles the rest.
	switch value.Kind() {
	case reflect.String:
		return value.String()
	case reflect.Bool:
		return strconv.FormatBool(value.Bool())
	case reflect.Slice, reflect.Map, reflect.Struct:
		raw, err := json.Marshal(value.Interface())
		if err != nil {
			return fmt.Sprint(value.Interface())
		}
		return string(raw)
	default:
		return fmt.Sprint(value.Interface())
	}
}
