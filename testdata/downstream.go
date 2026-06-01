//go:build ignore

// Tiny test server that echoes request details as JSON.
// Run: go run testdata/downstream.go [port] [name]
// Example: go run testdata/downstream.go 9091 user-service
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
)

func main() {
	port := "9090"
	name := "default"

	if len(os.Args) > 1 {
		port = os.Args[1]
	}
	if len(os.Args) > 2 {
		name = os.Args[2]
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"service":         name,
			"method":          r.Method,
			"path":            r.URL.Path,
			"host":            r.Host,
			"x_forwarded_for": r.Header.Get("X-Forwarded-For"),
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	addr := ":" + port
	fmt.Fprintf(os.Stderr, "%s listening on %s\n", name, addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
