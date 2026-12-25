package ui

import (
	"strings"
	"testing"
)

func TestPaletteAndLogo(t *testing.T) {
	if Choose(false, "xterm-256color", "truecolor", false).Enabled {
		t.Fatal("non-tty must disable palette")
	}
	tc := Choose(true, "xterm-ghostty", "truecolor", false)
	if !tc.Enabled || !strings.Contains(tc.Accent, "78;168;162") || !strings.Contains(tc.Seal, "212;167;106") {
		t.Fatalf("expected mineral teal + warm sand palette, got %+v", tc)
	}
	if !strings.Contains(tc.RenderLogo(), "\x1b[") {
		t.Fatal("expected ANSI sequences in logo")
	}
}
