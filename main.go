// Command griot is a CLI for learning a new stack in short daily sessions.
package main

import (
	_ "embed"
	"os"

	"github.com/zewolfe/griot/cmd"
)

// skillsJSON is the official taxonomy, built in so griot runs from any folder.
// A string, unlike []byte, cannot be modified at run time.
//
//go:embed skills.json
var skillsJSON string

func main() {
	if err := cmd.NewRoot(skillsJSON).Execute(); err != nil {
		os.Exit(1)
	}
}
