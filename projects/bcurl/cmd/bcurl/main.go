package main

import (
	"os"

	"github.com/vimalyad/computer-networks/projects/bcurl/internal/client"
)

func main() {
	os.Exit(client.Run(os.Args[1:], os.Stdout, os.Stderr))
}
