package main

import (
	"fmt"
	"os"

	"github.com/ClashGate/SingGate/internal/cli"
	"github.com/ClashGate/SingGate/web"
)

func main() {
	if err := cli.Run(os.Args[1:], web.DistFS()); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
