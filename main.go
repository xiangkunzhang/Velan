// Command Velan launches the pure-Go native Velan media hub with an
// in-process streaming gateway.
package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"os"
	"strings"

	"github.com/xiangkunzhang/Velan/internal/app/shell"
)

//go:embed mygo.json
var mygoManifest []byte

func resolveAppVersion() string {
	var cfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(mygoManifest, &cfg); err == nil {
		if v := strings.TrimSpace(cfg.Version); v != "" {
			return v
		}
	}
	return "dev"
}

func main() {
	if err := shell.Run(resolveAppVersion(), os.Args[1:]); err != nil {
		log.Printf("velan exit: %v", err)
		os.Exit(1)
	}
}
