// Command harness runs Velan's headless UI fixtures as an MCP Streamable HTTP
// server (via github.com/auron-labs/mygo-mcp) for automated UI inspection,
// interaction, and screenshot verification.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	mygomcp "github.com/auron-labs/mygo-mcp"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/shell"
	"github.com/xiangkunzhang/Velan/internal/infra/logx"
)

func main() {
	addr := os.Getenv("VELAN_MCP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fixture := mygomcp.Fixture{
		Name:   "VelanShell",
		Width:  1180,
		Height: 740,
		Factory: func() (func(*ui.Context), func(), error) {
			tmpDir, err := os.MkdirTemp("", "velan-mcp-*")
			if err != nil {
				return nil, nil, err
			}
			logger := logx.Open(tmpDir + "/harness.log")
			app := shell.NewApp("0.1.0-harness", tmpDir, tmpDir+"/cache", logger)
			cleanup := func() {
				logger.Close()
				_ = os.RemoveAll(tmpDir)
			}
			return app.View, cleanup, nil
		},
	}

	log.Printf("Starting Velan mygo-mcp harness at http://%s/mcp", addr)
	if err := mygomcp.Run(ctx, addr, []mygomcp.Fixture{fixture}); err != nil {
		log.Fatal(err)
	}
}
