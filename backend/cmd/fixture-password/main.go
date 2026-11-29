// Command fixture-password hashes an ephemeral local Dex password received on stdin.
package main

import (
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"io"
	"os"
)

func main() {
	plain, err := io.ReadAll(io.LimitReader(os.Stdin, 73))
	if err != nil || len(plain) == 0 || len(plain) > 72 {
		os.Exit(1)
	}
	digest, err := bcrypt.GenerateFromPassword(plain, bcrypt.DefaultCost)
	if err != nil {
		os.Exit(1)
	}
	fmt.Print(string(digest))
}
