package main

import (
	"containerships/internal/api"
	"log"
	"os"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8082"
	}
	log.Fatal(api.NewPreviewServer().Run(addr))
}
