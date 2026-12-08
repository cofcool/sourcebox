package desktop

import "testing"

func TestCLIArgumentDescriptionRecognizesFilePathPrefix(t *testing.T) {
	tests := []struct {
		description string
		filePath    bool
		helpText    string
	}{
		{description: "filepath: 选择输入文件", filePath: true, helpText: "选择输入文件"},
		{description: "filepath: ", filePath: true, helpText: ""},
		{description: "输入文件路径", filePath: false, helpText: "输入文件路径"},
		{description: "Filepath: input", filePath: false, helpText: "Filepath: input"},
	}

	for _, test := range tests {
		filePath, helpText := cliArgumentDescription(test.description)
		if filePath != test.filePath || helpText != test.helpText {
			t.Errorf("cliArgumentDescription(%q) = (%t, %q), want (%t, %q)",
				test.description, filePath, helpText, test.filePath, test.helpText)
		}
	}
}
