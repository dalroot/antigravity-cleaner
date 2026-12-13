package main

import (
	"fmt"
	"time"

	"github.com/dalroot/antigravity-cleaner/pkg/finder"
)

func main() {
	fmt.Println("=================================================================")
	fmt.Println("🚀 Dynamic Zero-Hardcode Antigravity Finder (Prototype)")
	fmt.Println("=================================================================")

	start := time.Now()
	engine := finder.NewDynamicFinder()
	targets := engine.DiscoverAll()
	duration := time.Since(start)

	if len(targets) == 0 {
		fmt.Println("⚠️ No Antigravity components discovered.")
		return
	}

	fmt.Printf("\n✨ Discovery completed in %v! Discovered %d unique components:\n\n", duration, len(targets))

	for i, t := range targets {
		activeStr := ""
		if t.IsActive {
			activeStr = " [🔥 LIVE RUNNING PROCESS]"
		}
		fmt.Printf("[%d] 🎯 Category: %-22s %s\n", i+1, t.Category, activeStr)
		fmt.Printf("    📍 Path:   %s\n", t.Path)
		fmt.Printf("    🔍 Method: %s\n", t.Method)
		fmt.Printf("    📦 Size:   %.2f MB (%d bytes)\n", float64(t.Size)/(1024*1024), t.Size)
		fmt.Println("    -------------------------------------------------------------")
	}
}
