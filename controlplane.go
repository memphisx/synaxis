//go:build controlplane

package main

import "flag"

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "server address")
	flag.Parse()
	serve(*listen)
}
