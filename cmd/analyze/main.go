// Modified 2026 by W117C for Aera: delegates CLI entry to pkg/analyzecore (GPL-3.0).

//go:build darwin

package main

import "github.com/tw93/mole/pkg/analyzecore"

func main() {
	analyzecore.RunCLI()
}
