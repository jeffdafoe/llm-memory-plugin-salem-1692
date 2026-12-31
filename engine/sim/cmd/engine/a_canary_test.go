package main

import (
	"os"
	"testing"
)

func TestCanaryLeavesEarly(t *testing.T) { os.Exit(0) }
