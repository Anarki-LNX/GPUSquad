package motor

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSwitches(t *testing.T) {
	dir := t.TempDir()
	if list, err := switches(dir); err != nil || list != nil {
		t.Errorf("an engine without the file: %v %v", list, err)
	}
	put := func(text string) { os.WriteFile(filepath.Join(dir, SwitchesName), []byte(text), 0o600) }
	put("# alte Karten\nGGML_VK_LIGHT_BARRIER=1\n\nGGML_VK_VALIGHT=FOLDER/kerne\n")
	if list, err := switches(dir); err != nil || !slices.Equal(list, []string{"GGML_VK_LIGHT_BARRIER=1", "GGML_VK_VALIGHT=" + dir + "/kerne"}) {
		t.Errorf("%v %v", list, err)
	}
	for _, bad := range []string{"LD_PRELOAD=/tmp/x.so", "LLAMA_API_KEY=1", "LLAMA_ARG_HOST=0.0.0.0", "PATH=/tmp", "LLAMA_PLE_ROWSRV=1.2.3.4:80", "GGML_VK_X=$(id)"} {
		put(bad)
		if _, err := switches(dir); err == nil {
			t.Error("accepted", bad)
		}
	}
}
