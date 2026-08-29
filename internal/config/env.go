package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config is deliberately small. Model behaviour is configured here; application
// addresses and data locations are fixed defaults or explicit command-line flags.
type Config struct {
	DataDir              string
	ModelDir             string
	ModelDownloadEnabled bool
}

// Load reads .trackd.env when present, then lets process environment values win.
// Only TRACKD_MODEL_DIR and TRACKD_MODEL_DOWNLOAD are accepted from the environment.
func Load() (Config, error) {
	fileValues, err := readEnvFile(".trackd.env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}

	workingDir, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("find working directory: %w", err)
	}
	// Resources belong beside the project by default. This keeps separate
	// repositories isolated without requiring project IDs or shared state.
	dataDir := filepath.Join(workingDir, ".trackd")

	modelDir := value("TRACKD_MODEL_DIR", fileValues)
	if modelDir == "" {
		modelDir = filepath.Join(dataDir, "models")
	}

	downloadEnabled, err := boolValue("TRACKD_MODEL_DOWNLOAD", fileValues, true)
	if err != nil {
		return Config{}, err
	}

	return Config{
		DataDir:              dataDir,
		ModelDir:             modelDir,
		ModelDownloadEnabled: downloadEnabled,
	}, nil
}

func value(key string, fileValues map[string]string) string {
	if envValue, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(envValue)
	}
	return strings.TrimSpace(fileValues[key])
}

func boolValue(key string, fileValues map[string]string, fallback bool) (bool, error) {
	raw := value(key, fileValues)
	if raw == "" {
		return fallback, nil
	}
	switch strings.ToLower(raw) {
	case "1", "true", "yes":
		return true, nil
	case "0", "false", "no":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", key)
	}
}

func readEnvFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, rawValue, found := strings.Cut(line, "=")
		if !found {
			return nil, fmt.Errorf("%s:%d: expected KEY=VALUE", path, lineNumber)
		}
		key = strings.TrimSpace(key)
		if key != "TRACKD_MODEL_DIR" && key != "TRACKD_MODEL_DOWNLOAD" {
			return nil, fmt.Errorf("%s:%d: unsupported setting %q", path, lineNumber, key)
		}
		values[key] = strings.Trim(strings.TrimSpace(rawValue), "\"")
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return values, nil
}
