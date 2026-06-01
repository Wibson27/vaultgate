//go:build ignore

// Generates a JWT token for testing. Prints the token to stdout.
// Run: go run testdata/gentoken.go <secret> [subject]
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go run testdata/gentoken.go <secret> [subject]")
		os.Exit(1)
	}

	secret := os.Args[1]
	sub := "test-user"
	if len(os.Args) > 2 {
		sub = os.Args[2]
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": sub,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(1 * time.Hour).Unix(),
	})

	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Print(tokenString)
}
