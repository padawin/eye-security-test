package version

import (
	"os"
	"strings"
)

func Get() string {
	version, _ := os.ReadFile("VERSION")
	return strings.TrimSpace(string(version))
}
