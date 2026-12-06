// Command griot is a CLI for learning a new stack in short daily sessions.
package main

import (
	"os"

	"github.com/zewolfe/griot/cmd"
)

func main() {
	if err := cmd.NewRoot().Execute(); err != nil {
		os.Exit(1)
	}
}
