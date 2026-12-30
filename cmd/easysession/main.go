package main

import (
	"github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/transport"
	"os"
	"syscall"
)

func main() {
	syscall.Umask(0077)
	home, err := os.UserHomeDir()
	if err != nil {
		os.Exit(1)
	}
	transport.Serve(core.New(home), os.Stdin, os.Stdout)
}
