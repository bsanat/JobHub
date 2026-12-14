package main

import (
	"fmt"
	"os"

	"jobhub-ai/backend/internal/aggregate"
)

func main() {
	if err := aggregate.Run(os.Args[1:], os.Stdout, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "aggregate:", err)
		os.Exit(1)
	}
}
