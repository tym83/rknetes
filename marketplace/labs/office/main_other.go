//go:build !js

package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
)

// main answers one request from the standard input, for trying a lab without
// a browser.
func main() {
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	out, err := respond(context.Background(), string(in))
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fmt.Fprintln(os.Stdout, out); err != nil {
		log.Fatal(err)
	}
}
