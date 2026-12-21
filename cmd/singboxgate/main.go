package main

import (
	"fmt"
	"os"

	"github.com/SingboxGate/SingboxGate/internal/cli"
	"github.com/SingboxGate/SingboxGate/web"
)

func main() {
	if err := cli.Run(os.Args[1:], web.DistFS()); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
