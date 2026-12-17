package main

import (
	"cude.ai/platform/internal/relay"
	"fmt"
	"os"
)

func main() {
	if err := relay.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
