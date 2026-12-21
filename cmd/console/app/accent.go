package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"time"
)

// accentColor is the accent color the user chose in Windows, as CSS has it
// (#0078d4), here or in WSL; or "", for the console's own. A browser tells it
// only to installed web apps, so the app does, and its windows look the
// same in a browser as in a WebView2.
func accentColor() string {
	if runtime.GOOS != "windows" && os.Getenv("WSL_DISTRO_NAME") == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "reg.exe", "query", `HKCU\Software\Microsoft\Windows\DWM`, "/v", "AccentColor")
	quiet(cmd)
	out, _ := cmd.Output()
	return parseAccent(string(out))
}

var accentValue = regexp.MustCompile(`AccentColor\s+REG_DWORD\s+0x([0-9a-fA-F]+)`)

// parseAccent reads the color from what reg.exe says: a number, whose bytes
// are alpha, blue, green and red.
func parseAccent(out string) string {
	m := accentValue.FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	v, err := strconv.ParseUint(m[1], 16, 32)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", v&0xff, v>>8&0xff, v>>16&0xff)
}
