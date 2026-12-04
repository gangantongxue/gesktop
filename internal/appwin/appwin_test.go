package appwin

import "testing"

// DisplayName 用可执行文件名而不是窗口标题，标题会随打开的文件变化。
func TestDisplayName(t *testing.T) {
	cases := []struct {
		path, aumid, want string
	}{
		{`C:\Users\me\AppData\Local\Programs\@opencode-aidesktop\OpenCode.exe`, "", "OpenCode"},
		{`C:\Program Files\Google\Chrome\Application\chrome.exe`, "", "Chrome"},
		{"", "Microsoft.WindowsTerminal_8wekyb3d8bbwe!App", "App"},
		{`C:\APPs\Clash\clash-verge.exe`, "", "Clash-verge"},
		{"", "", ""},
	}
	for _, c := range cases {
		if got := DisplayName(c.path, c.aumid); got != c.want {
			t.Errorf("DisplayName(%q, %q) = %q, want %q", c.path, c.aumid, got, c.want)
		}
	}
}
