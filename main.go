package main

import (
	laravel "go.laravel.com"

	"tradehall/bootstrap"
)

func main() {
	bootstrap.HostedAppKey()
	laravel.Run(bootstrap.Options())
}
