//go:build !windows

package main

import "log"

func main() { log.Fatal("this is for Windows: see run.sh") }
