package motor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SwitchesName is a file beside llama-server with switches for this engine, one
// NAME=value per line. FOLDER stands for the folder itself. An engine that was
// changed for certain cards brings its switches along this way.
const SwitchesName = "schalter.txt"

// Only names that change how the cards compute and who chooses the next token,
// never paths of libraries.
var switchLine = regexp.MustCompile(`^(GGML_VK_[A-Z0-9_]+|LLAMA_SCHED2|LLAMA_MTP_[A-Z0-9_]+|LLAMA_TOOLS_FREE|RADV_PERFTEST)=([A-Za-z0-9_./,-]*)$`)

// switches reads that file. Without one the engine has none.
func switches(folder string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(folder, SwitchesName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []string
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := switchLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("%s: this switch is not allowed: %q", SwitchesName, line)
		}
		list = append(list, m[1]+"="+strings.ReplaceAll(m[2], "FOLDER", folder))
	}
	return list, nil
}
