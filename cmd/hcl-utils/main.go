// Command hcl-utils validates and synthesizes HCL, JSON, and YAML documents.
package main

import (
	"os"

	"github.com/0xHackerSpace/hcl-utils/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
