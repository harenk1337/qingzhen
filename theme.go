package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
)

var lightTheme, darkTheme = makeTheme(false), makeTheme(true)

func makeTheme(dark bool) *ui.Theme {
	t := ui.LightTheme().WithAccent(ui.Hex("#5852DC"))
	if dark {
		t = ui.DarkTheme().WithAccent(ui.Hex("#ADA7FF"))
		t.Text = ui.Hex("#F0F1FA")
		t.TextMuted = ui.Hex("#ABB1CD")
		t.Background = ui.Hex("#131520")
		t.Surface = ui.Hex("#1E2130")
		t.SurfaceHover = ui.Hex("#343454")
		t.Border = ui.Hex("#373C52")
		t.Success = ui.Hex("#65DCB6")
	} else {
		t.Text = ui.Hex("#20233B")
		t.TextMuted = ui.Hex("#69728A")
		t.Background = ui.Hex("#F5F6FB")
		t.Surface = ui.Hex("#FFFFFF")
		t.SurfaceHover = ui.Hex("#EFEEFF")
		t.Border = ui.Hex("#E1E4EF")
		t.Success = ui.Hex("#128260")
	}
	t.InactiveAccent = t.Accent
	return t
}

func (a *app) appearance() mygo.ThemeSource {
	if a.dark {
		return mygo.ThemeDark
	}
	return mygo.ThemeLight
}

func (a *app) readTheme() {
	b, _ := os.ReadFile(a.themeFile)
	a.dark = string(b) == string(mygo.ThemeDark)
}

func (a *app) toggleTheme() {
	a.dark = !a.dark
	if a.win != nil {
		mygo.Theme.SetSource(a.appearance())
	}
	if a.themeFile == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(a.themeFile), 0700) != nil || os.WriteFile(a.themeFile, []byte(a.appearance()), 0600) != nil {
		a.notice = "主题已切换，但无法保存偏好"
	}
}
