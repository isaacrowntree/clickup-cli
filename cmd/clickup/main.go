package main

import (
	"os"

	"github.com/isaacrowntree/clickup-cli/internal/app"
)

func main() {
	code := app.Run()
	os.Exit(code)
}
