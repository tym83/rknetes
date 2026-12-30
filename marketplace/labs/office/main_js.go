//go:build js

package main

import (
	"context"
	"syscall/js"
)

// main offers rknetesOffice(request) to the page: JSON in, JSON out, or an
// Error.
func main() {
	js.Global().Set("rknetesOffice", js.FuncOf(func(_ js.Value, args []js.Value) any {
		out, err := respond(context.Background(), args[0].String())
		if err != nil {
			return js.Global().Get("Error").New(err.Error())
		}
		return out
	}))
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("rknetes-office-ready"))
	select {}
}
