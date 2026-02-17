package config

import (
	_ "embed"
	"encoding/json"
)

//go:embed manifest.json
var manifestBytes []byte

type Manifest struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	ConfigRoot  string `json:"config_root"`
	ManifestDir string `json:"manifest_dir"`
	DBType      string `json:"db_type"`
	DBPath      string `json:"db_path"`
	Port        string `json:"port"`
}

func GetDefaultManifest() Manifest {
	return Manifest{
		Name:        "FaaS-Operator",
		Version:     "???",
		ConfigRoot:  "/",
		ManifestDir: "manifests",
		DBType:      "sqlite3",
		DBPath:      "faas.db",
		Port:        "8080",
	}
}

func GetManifest() Manifest {
	var result Manifest
	if err := json.Unmarshal(manifestBytes, &result); err != nil {
		return GetDefaultManifest()
	}
	// result.ManifestDir = filepath.Join(result.MountDir, result.ManifestDir)
	// result.DBPath = filepath.Join(result.MountDir, result.DBPath)
	return result
}
