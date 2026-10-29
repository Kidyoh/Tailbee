// Command tailbee-agent will ship logs from remote Docker hosts to a hub over gRPC/mTLS.
// It arrives in milestone 4; in single-host mode the hub embeds the agent.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "tailbee-agent: multi-host agents arrive in milestone 4. Run the hub (cmd/hub) for single-host mode.")
	os.Exit(2)
}
