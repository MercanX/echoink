// Command echoink-desktop Echoink'in Windows masaüstü uygulamasıdır.
package main

import (
	"os"
	"slices"

	"echoink/internal/desktop"
)

func main() {
	if err := desktop.Run(slices.Contains(os.Args[1:], "--tray")); err != nil {
		desktop.ShowError(err)
		os.Exit(1)
	}
}
