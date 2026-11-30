package aiw

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type rulesConfig struct {
	dir, configPath                          string
	profile, placement, maxTokens, tokenizer string
	profiles                                 map[string][]string
}

func loadRulesConfig(source string) (rulesConfig, error) {
	dir := source
	if _, err := os.Stat(filepath.Join(source, "rules", "config.yaml")); err == nil {
		dir = filepath.Join(source, "rules")
	} else if !os.IsNotExist(err) {
		return rulesConfig{}, err
	}
	configPath, err := filepath.EvalSymlinks(filepath.Join(dir, "config.yaml"))
	if err != nil {
		return rulesConfig{}, err
	}
	info, err := readRulesInfo(configPath)
	if err != nil {
		return rulesConfig{}, err
	}
	data, err := readRulesText(configPath, info)
	if err != nil {
		return rulesConfig{}, err
	}
	cfg, err := parseRulesConfig(data)
	if err != nil {
		return rulesConfig{}, fmt.Errorf("invalid config.yaml: %w", err)
	}
	cfg.dir, cfg.configPath = dir, configPath
	return cfg, nil
}

func parseRulesConfig(data string) (rulesConfig, error) {
	cfg := rulesConfig{
		profile: "default", placement: "tail", maxTokens: "2000", tokenizer: "o200k_base",
	}
	decoder := yaml.NewDecoder(bytes.NewBufferString(data))
	var tree, extra yaml.Node
	if err := decoder.Decode(&tree); err != nil {
		return cfg, err
	}
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return cfg, err
		}
		return cfg, fmt.Errorf("expected a single YAML document")
	}
	if err := validateRulesYAML(&tree); err != nil {
		return cfg, err
	}
	fields, err := ruleMapping(tree.Content[0], "config", "version", "defaults", "profiles")
	if err != nil {
		return cfg, err
	}
	version := fields["version"]
	if version == nil || (version.Tag != "!!int" && version.Tag != "!!float") {
		return cfg, fmt.Errorf("version must be 1")
	}
	if value, err := parseRuleBudget(version.Value); err != nil || value != 1 {
		return cfg, fmt.Errorf("version must be 1")
	}
	if defaults := fields["defaults"]; defaults != nil && defaults.Tag != "!!null" {
		if err := cfg.readDefaults(defaults); err != nil {
			return cfg, err
		}
	}
	profiles, err := ruleMapping(fields["profiles"], "profiles")
	if err != nil {
		return cfg, err
	}
	cfg.profiles = make(map[string][]string, len(profiles))
	for i := 0; i < len(fields["profiles"].Content); i += 2 {
		key := fields["profiles"].Content[i].Value
		name := "profile " + key
		definition, err := ruleMapping(profiles[key], name, "sections")
		if err != nil {
			return cfg, err
		}
		cfg.profiles[key] = nil
		if sections := definition["sections"]; sections != nil {
			if sections.Kind != yaml.SequenceNode || sections.Tag != "!!seq" || len(sections.Content) == 0 {
				return cfg, fmt.Errorf("%s sections must be a nonempty array (or [\"*\"])", name)
			}
			order := make([]string, 0, len(sections.Content))
			for _, entry := range sections.Content {
				entry = ruleValue(entry)
				if entry.Kind != yaml.ScalarNode || entry.Tag != "!!str" {
					return cfg, fmt.Errorf("%s section names must be strings", name)
				}
				order = append(order, entry.Value)
			}
			cfg.profiles[key] = order
		}
	}
	return cfg, nil
}

func (cfg *rulesConfig) readDefaults(node *yaml.Node) error {
	fields, err := ruleMapping(node, "defaults", "profile", "placement", "max_tokens", "tokenizer")
	if err != nil {
		return err
	}
	for _, field := range []struct {
		name string
		dest *string
	}{
		{"profile", &cfg.profile}, {"placement", &cfg.placement},
		{"max_tokens", &cfg.maxTokens}, {"tokenizer", &cfg.tokenizer},
	} {
		value := fields[field.name]
		if value == nil || value.Tag == "!!null" {
			continue
		}
		if field.name == "max_tokens" {
			switch value.Tag {
			case "!!str", "!!int", "!!float":
				*field.dest = value.Value
			case "!!bool":
				// The source command applies numeric conversion to YAML scalars.
				*field.dest = "0"
				if strings.EqualFold(value.Value, "true") {
					*field.dest = "1"
				}
			default:
				return fmt.Errorf("defaults.max_tokens must be a positive integer")
			}
			continue
		}
		if value.Tag != "!!str" {
			return fmt.Errorf("defaults.%s must be a string", field.name)
		}
		*field.dest = value.Value
	}
	return nil
}

func validateRulesYAML(node *yaml.Node) error {
	if node.Kind == yaml.MappingNode {
		keys := make(map[string]bool, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
				return fmt.Errorf("expected a string mapping key on line %d", key.Line)
			}
			if keys[key.Value] {
				return fmt.Errorf("duplicate YAML key %q on line %d", key.Value, key.Line)
			}
			keys[key.Value] = true
		}
	}
	for _, child := range node.Content {
		if err := validateRulesYAML(child); err != nil {
			return err
		}
	}
	return nil
}

func ruleValue(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

func ruleMapping(node *yaml.Node, label string, allowed ...string) (map[string]*yaml.Node, error) {
	if node == nil || node.Kind != yaml.MappingNode || node.Tag != "!!map" {
		return nil, fmt.Errorf("%s must be a mapping", label)
	}
	fields := make(map[string]*yaml.Node, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if len(allowed) > 0 && !slices.Contains(allowed, key) {
			return nil, fmt.Errorf("unknown %s field: %s", label, key)
		}
		fields[key] = ruleValue(node.Content[i+1])
	}
	return fields, nil
}

func (cfg rulesConfig) sectionOrder(profile string) ([]string, error) {
	order, ok := cfg.profiles[profile]
	if !ok {
		return nil, fmt.Errorf("unknown or invalid profile: %q", profile)
	}
	dir := filepath.Join(cfg.dir, "sections")
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("sections must be a directory without a symlink: %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var available []string
	for _, entry := range entries {
		if id, ok := strings.CutSuffix(entry.Name(), ".md"); ok {
			if !ruleID.MatchString(id) {
				return nil, fmt.Errorf("invalid section filename: %s", entry.Name())
			}
			available = append(available, id)
		}
	}
	if len(available) == 0 {
		return nil, fmt.Errorf("no rule sections found")
	}
	if order == nil || (len(order) == 1 && order[0] == "*") {
		return available, nil
	}
	seen := make(map[string]bool, len(order))
	for _, id := range order {
		if !slices.Contains(available, id) {
			return nil, fmt.Errorf("unknown section %q in profile %q", id, profile)
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate section %q in profile %q", id, profile)
		}
		seen[id] = true
	}
	return order, nil
}

func parseRuleBudget(raw string) (int64, error) {
	value := trimRuleSpace(raw)
	const maxSafeInteger = (1 << 53) - 1
	// Match the reference's numeric text conversion, including base prefixes.
	if len(value) > 2 && value[0] == '0' && strings.ContainsRune("xXbBoO", rune(value[1])) {
		base := map[byte]int{'x': 16, 'b': 2, 'o': 8}[value[1]|0x20]
		n, err := strconv.ParseUint(value[2:], base, 53)
		if err == nil && n > 0 {
			return int64(n), nil
		}
	} else if !strings.ContainsAny(value, "_xX") {
		n, err := strconv.ParseFloat(value, 64)
		if err == nil && n > 0 && n <= maxSafeInteger && n == math.Trunc(n) {
			return int64(n), nil
		}
	}
	return 0, fmt.Errorf("max-tokens must be a positive integer")
}
