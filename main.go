package main

import (
	laravel "go.laravel.com"

	"tradehall/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
