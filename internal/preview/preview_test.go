package preview

import (
	"errors"
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/settings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const tallTranslationTestHeight = 580

func installPreferenceCommand(model *Model) {
	model.SettingsCommands.SavePreferences = func(cfg settings.Config) (settings.Config, error) {
		return cfg, nil
	}
}

func installServiceCommands(model *Model) {
	model.SettingsCommands.SaveService = func(
		service domain.ServiceInstance,
		_ domain.CredentialValues,
	) (settings.Config, error) {
		cfg := settings.CloneConfig(model.Config)
		for index := range cfg.Services {
			if cfg.Services[index].ID == service.ID {
				cfg.Services[index] = service
				return cfg, nil
			}
		}
		cfg.Services = append(cfg.Services, service)
		return cfg, nil
	}
	model.SettingsCommands.DeleteService = func(id string) (settings.Config, error) {
		cfg := settings.CloneConfig(model.Config)
		services := make([]domain.ServiceInstance, 0, len(cfg.Services))
		for _, service := range cfg.Services {
			if service.ID != id {
				services = append(services, service)
			}
		}
		cfg.Services = services
		if cfg.PreferredTranslationServiceID == id {
			cfg.PreferredTranslationServiceID = ""
		}
		if cfg.OCRServiceID == id {
			cfg.OCRServiceID = ""
		}
		return cfg, nil
	}
}

func TestSettingsNavigation(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if _, ok := tester.AccessByRole(ui.RoleHeading, "通用"); !ok {
		t.Fatal("settings should open on the general page")
	}
	for _, section := range []string{"服务", "OCR", "收藏夹", "关于", "通用"} {
		if err := tester.Click(section); err != nil {
			t.Fatal(err)
		}
		if _, ok := tester.AccessByRole(ui.RoleHeading, section); !ok {
			t.Fatalf("clicking %q did not open its settings page", section)
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "快捷键"); ok {
		t.Fatal("dedicated shortcuts navigation should be removed")
	}
}

func TestSettingsTitleBarIsDraggable(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.SetTitleBar(ui.TitleBar{Height: 28, Left: 72, Right: 14, Bottom: 28})

	region, ok := tester.Find("settings-drag-region")
	if !ok {
		t.Fatal("settings window is missing its drag region")
	}
	if region.X != 0 || region.Y != 0 || region.W != SettingsWidth || region.H < 28 {
		t.Fatalf("settings drag region = %+v", region)
	}
	general, ok := tester.AccessByRole(ui.RoleButton, "通用")
	if !ok {
		t.Fatal("general navigation item is missing")
	}
	if general.Bounds.Y < region.Y+region.H {
		t.Fatalf("drag region %+v overlaps navigation item %+v", region, general.Bounds)
	}
}

func TestSettingsWindowsHiddenTitleBarClearsCaptionControls(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.SetTitleBar(ui.TitleBar{Height: 32, Right: 138, Bottom: 32})

	region, ok := tester.Find("settings-drag-region")
	if !ok {
		t.Fatal("settings window is missing its drag region")
	}
	if region.H < 32 {
		t.Fatalf("settings drag region height = %.1f, want at least 32", region.H)
	}
	general, ok := tester.AccessByRole(ui.RoleButton, "通用")
	if !ok {
		t.Fatal("general navigation item is missing")
	}
	if general.Bounds.Y < region.Y+region.H {
		t.Fatalf("drag region %+v overlaps navigation item %+v", region, general.Bounds)
	}
	heading, ok := tester.AccessByRole(ui.RoleHeading, "通用")
	if !ok {
		t.Fatal("general heading is missing")
	}
	if heading.Bounds.Y < 32 {
		t.Fatalf("general heading y = %.1f, should clear the 32px Windows caption bar", heading.Bounds.Y)
	}
}

func TestOCRPageOmitsProviderLanguageSetting(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	if tester.HasText("识别语言") {
		t.Fatal("OCR page should not expose a setting the provider does not use")
	}
}

func TestSettingsPagesOmitPreferredServiceSelectors(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true, Options: domain.ServiceOptions{}},
		{
			ID: "volcengine-ocr", ProviderID: domain.ProviderVolcengineOCR, Name: "火山 OCR", Enabled: true,
			Options: domain.ServiceOptions{},
		},
	}
	cfg.PreferredTranslationServiceID = "deepl"
	cfg.OCRServiceID = "volcengine-ocr"
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if tester.HasText("首选服务") {
		t.Fatal("general settings should not expose a preferred translation service")
	}
	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	if tester.HasText("首选识别服务") || tester.HasText("首选服务") {
		t.Fatal("OCR settings should not expose a preferred OCR service")
	}
}

func TestSettingsSwitchesUseCompactServiceStyle(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	assertCompactSwitch := func(label string) {
		t.Helper()
		toggle, ok := tester.AccessByRole(ui.RoleSwitch, label)
		if !ok {
			t.Fatalf("%q switch is missing", label)
		}
		if toggle.Bounds.W > 32 || toggle.Bounds.H > 18 {
			t.Fatalf("%q switch = %+v, want at most 32x18", label, toggle.Bounds)
		}
	}

	assertCompactSwitch("保留原文分段")
	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	assertCompactSwitch("保留段落结构")
	assertCompactSwitch("自动复制结果")
}

func TestSettingsNavigationSelectionSlides(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	selector, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("settings navigation is missing its selection indicator")
	}
	general, ok := tester.AccessByRole(ui.RoleButton, "通用")
	if !ok {
		t.Fatal("general navigation item is missing")
	}
	if absFloat(selector.Y-general.Bounds.Y) > 0.5 || absFloat(selector.H-general.Bounds.H) > 0.5 {
		t.Fatalf("selection indicator = %+v, general item = %+v", selector, general.Bounds)
	}
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	services, ok := tester.AccessByRole(ui.RoleButton, "服务")
	if !ok {
		t.Fatal("services navigation item is missing")
	}
	tester.Advance(80 * time.Millisecond)
	middle, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator disappeared while moving")
	}
	if middle.Y <= selector.Y || middle.Y >= services.Bounds.Y {
		t.Fatalf("selection indicator at 80ms = %.1f, start = %.1f, end = %.1f",
			middle.Y, selector.Y, services.Bounds.Y)
	}
	tester.Advance(200 * time.Millisecond)
	settled, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator did not settle")
	}
	if absFloat(settled.Y-services.Bounds.Y) > 0.5 {
		t.Fatalf("selection indicator settled at %.1f, services item at %.1f", settled.Y, services.Bounds.Y)
	}
	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	ocr, ok := tester.AccessByRole(ui.RoleButton, "OCR")
	if !ok {
		t.Fatal("OCR navigation item is missing")
	}
	tester.Advance(80 * time.Millisecond)
	moving, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator disappeared on the next move")
	}
	if moving.Y <= settled.Y || moving.Y >= ocr.Bounds.Y {
		t.Fatalf("selection indicator at 80ms = %.1f, start = %.1f, end = %.1f",
			moving.Y, settled.Y, ocr.Bounds.Y)
	}
}

func TestSettingsNavigationSelectionSlidesToAbout(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	start, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("settings navigation is missing its selection indicator")
	}
	if err := tester.Click("关于"); err != nil {
		t.Fatal(err)
	}
	about, ok := tester.AccessByRole(ui.RoleButton, "关于")
	if !ok {
		t.Fatal("about navigation item is missing")
	}
	tester.Advance(80 * time.Millisecond)
	middle, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator disappeared while moving to about")
	}
	if middle.Y <= start.Y || middle.Y >= about.Bounds.Y {
		t.Fatalf("selection indicator at 80ms = %.1f, start = %.1f, end = %.1f",
			middle.Y, start.Y, about.Bounds.Y)
	}
	tester.Advance(200 * time.Millisecond)
	settled, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator did not settle on about")
	}
	if absFloat(settled.Y-about.Bounds.Y) > 0.5 {
		t.Fatalf("selection indicator settled at %.1f, about item at %.1f", settled.Y, about.Bounds.Y)
	}
}

func TestLightThemeUsesAppleMonochromeChromeAndBlueAccents(t *testing.T) {
	d := lightDesign()
	for name, color := range map[string]s.Color{
		"background": d.background,
		"rail":       d.rail,
		"surface":    d.surface,
		"hover":      d.surfaceHover,
		"control":    d.controlBg,
		"border":     d.border,
		"text":       d.text,
		"primary":    d.primary,
	} {
		if absInt(int(color.R)-int(color.G)) > 6 || absInt(int(color.G)-int(color.B)) > 8 {
			t.Fatalf("light %s color = rgb(%d,%d,%d), want monochrome chrome", name, color.R, color.G, color.B)
		}
	}
	for name, color := range map[string]s.Color{
		"accent":       d.accent,
		"switchAccent": d.switchAccent,
	} {
		if !(color.B > color.G && color.G > color.R) {
			t.Fatalf("light %s = rgb(%d,%d,%d), want Apple blue", name, color.R, color.G, color.B)
		}
	}
	if d.caret != d.primary {
		t.Fatalf("light caret = %+v, want monochrome primary %+v", d.caret, d.primary)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestLightSettingsNavigationHoverUsesSubtleTint(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Theme = "light"
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	tester.Frame()

	services, ok := tester.AccessByRole(ui.RoleButton, "服务")
	if !ok {
		t.Fatal("services navigation item is missing")
	}
	point := ui.Point{
		X: services.Bounds.X + services.Bounds.W - 10,
		Y: services.Bounds.Y + services.Bounds.H/2,
	}
	before := tester.Image().RGBAAt(int(point.X), int(point.Y))
	tester.MoveTo(point)
	tester.Advance(200 * time.Millisecond)
	after := tester.Image().RGBAAt(int(point.X), int(point.Y))
	if before == after {
		t.Fatalf("light navigation hover did not tint background from %v", before)
	}
	if after.R < 235 || after.G < 235 || after.B < 238 {
		t.Fatalf("light navigation hover background = %v, want subtle tint", after)
	}
}

func TestThemeDropdownAndGeneralSelectWidths(t *testing.T) {
	model := NewModel()
	installPreferenceCommand(model)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	for _, label := range []string{"语言", "默认目标语言", "主题"} {
		selectBox, ok := tester.AccessByRole(ui.RolePopUpButton, label)
		if !ok {
			t.Fatalf("%q dropdown is missing", label)
		}
		if absFloat(selectBox.Bounds.W-settingsSelectWidth) > 0.5 {
			t.Fatalf("%q dropdown width = %.1f, want %d", label, selectBox.Bounds.W, settingsSelectWidth)
		}
	}

	themeSelect, ok := tester.AccessByRole(ui.RolePopUpButton, "主题")
	if !ok || themeSelect.Value != "深色" {
		t.Fatalf("theme dropdown = %+v (ok=%v), want 深色", themeSelect, ok)
	}
	tester.ClickAt(ui.Point{X: themeSelect.Bounds.X + themeSelect.Bounds.W/2, Y: themeSelect.Bounds.Y + themeSelect.Bounds.H/2})
	tester.Key(0, ui.KeyHome)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if model.Config.Theme != "light" || model.Dark {
		t.Fatalf("theme after selecting light = %q, dark = %v", model.Config.Theme, model.Dark)
	}
	themeSelect, ok = tester.AccessByRole(ui.RolePopUpButton, "主题")
	if !ok || themeSelect.Value != "浅色" {
		t.Fatalf("theme dropdown after selecting light = %+v (ok=%v), want 浅色", themeSelect, ok)
	}

	tester.ClickAt(ui.Point{X: themeSelect.Bounds.X + themeSelect.Bounds.W/2, Y: themeSelect.Bounds.Y + themeSelect.Bounds.H/2})
	tester.Key(0, ui.KeyEnd)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if model.Config.Theme != "system" {
		t.Fatalf("theme after selecting system = %q, want system", model.Config.Theme)
	}
}

func TestLightThemeMenuSelectionUsesBlueAccent(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Theme = "light"
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	themeSelect, ok := tester.AccessByRole(ui.RolePopUpButton, "主题")
	if !ok {
		t.Fatal("theme dropdown is missing")
	}
	tester.ClickAt(ui.Point{
		X: themeSelect.Bounds.X + themeSelect.Bounds.W/2,
		Y: themeSelect.Bounds.Y + themeSelect.Bounds.H/2,
	})
	tester.Advance(200 * time.Millisecond)

	var itemBounds ui.Rect
	found := false
	for _, node := range tester.Access().Nodes {
		if node.Label != "浅色" || node.Role == ui.RolePopUpButton {
			continue
		}
		if !found || float32(node.Bounds.W) > itemBounds.W {
			itemBounds = ui.Rect{
				X: float32(node.Bounds.X),
				Y: float32(node.Bounds.Y),
				W: float32(node.Bounds.W),
				H: float32(node.Bounds.H),
			}
			found = true
		}
	}
	if !found {
		t.Fatal("selected theme menu item is missing")
	}
	pixel := tester.Image().RGBAAt(int(itemBounds.X+itemBounds.W-8), int(itemBounds.Y+itemBounds.H/2))
	if !(pixel.B > pixel.R && pixel.B > pixel.G) {
		t.Fatalf("selected menu background = %v, want blue", pixel)
	}
}

func TestAboutEmblemUsesOriginalAppIcon(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			model := NewModel()
			cfg := model.Config
			cfg.Theme = theme
			model.SetConfig(cfg)
			tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
			tester.Frame()
			if err := tester.Click("关于"); err != nil {
				t.Fatal(err)
			}
			tester.Advance(300 * time.Millisecond)
			emblem, ok := tester.Find("about-glint-emblem")
			if !ok {
				t.Fatal("about Glint emblem is missing")
			}
			frame := tester.Image()
			corner := frame.RGBAAt(int(emblem.X+6), int(emblem.Y+6))
			if corner.R < 235 || corner.G < 235 || corner.B < 235 {
				t.Fatalf("about emblem corner = %v, want white app icon background", corner)
			}
			for y := int(emblem.Y + 10); y < int(emblem.Y+emblem.H-10); y++ {
				for x := int(emblem.X + 10); x < int(emblem.X+emblem.W-10); x++ {
					pixel := frame.RGBAAt(x, y)
					if pixel.R < 40 && pixel.G < 40 && pixel.B < 40 {
						return
					}
				}
			}
			t.Fatal("about emblem should contain the black Glint artwork")
		})
	}
}

func TestAboutGitHubLinkOpensRepository(t *testing.T) {
	model := NewModel()
	model.SetSection(SectionAbout)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	if err := tester.Click("GitHub"); err != nil {
		t.Fatal(err)
	}
	if urls := tester.OpenedURLs(); len(urls) != 1 || urls[0] != aboutGitHubURL {
		t.Fatalf("opened URLs = %v, want [%q]", urls, aboutGitHubURL)
	}
}

func TestThemeTextInputsUseMonochromeCaret(t *testing.T) {
	for _, tc := range []struct {
		theme string
		want  func(c uint8) bool
	}{
		{theme: "light", want: func(v uint8) bool { return v < 60 }},
		{theme: "dark", want: func(v uint8) bool { return v > 220 }},
	} {
		t.Run(tc.theme, func(t *testing.T) {
			model := NewModel()
			cfg := model.Config
			cfg.Theme = tc.theme
			model.SetConfig(cfg)
			tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
			tester.Frame()
			input, ok := tester.AccessByRole(ui.RoleTextField, "原文")
			if !ok {
				t.Fatal("translation draft input is missing")
			}
			frame := tester.Image()
			for y := int(input.Bounds.Y); y < int(input.Bounds.Y+input.Bounds.H); y++ {
				for x := int(input.Bounds.X); x < int(input.Bounds.X+input.Bounds.W); x++ {
					pixel := frame.RGBAAt(x, y)
					if absInt(int(pixel.R)-int(pixel.G)) <= 6 &&
						absInt(int(pixel.G)-int(pixel.B)) <= 6 &&
						tc.want(pixel.R) {
						return
					}
				}
			}
			t.Fatalf("%s theme text inputs should use a monochrome caret", tc.theme)
		})
	}
}

func TestShortcutCaptureUsesBlueBorderAndText(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			model := NewModel()
			cfg := model.Config
			cfg.Theme = theme
			model.SetConfig(cfg)
			tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
			tester.Frame()

			if err := tester.Click("设置划词翻译快捷键"); err != nil {
				t.Fatal(err)
			}
			tester.Advance(200 * time.Millisecond)
			button, ok := tester.AccessByRole(ui.RoleButton, "设置划词翻译快捷键")
			if !ok {
				t.Fatal("shortcut capture button is missing")
			}
			frame := tester.Image()
			hasBlue := func(left, top, right, bottom int) bool {
				for y := top; y < bottom; y++ {
					for x := left; x < right; x++ {
						pixel := frame.RGBAAt(x, y)
						if int(pixel.B) > 180 &&
							int(pixel.B) > int(pixel.R)+80 &&
							int(pixel.B) > int(pixel.G)+40 {
							return true
						}
					}
				}
				return false
			}
			left := int(button.Bounds.X)
			top := int(button.Bounds.Y)
			right := int(button.Bounds.X + button.Bounds.W)
			bottom := int(button.Bounds.Y + button.Bounds.H)
			if !hasBlue(left, top, right, bottom) {
				t.Fatal("active shortcut capture border should be blue")
			}
			if !hasBlue(left+4, top+4, right-4, bottom-4) {
				t.Fatal("active shortcut capture text should be blue")
			}
		})
	}
}

func TestFailedPreferenceSaveRestoresPersistedConfig(t *testing.T) {
	model := NewModel()
	model.SettingsCommands.SavePreferences = func(settings.Config) (settings.Config, error) {
		return settings.Config{}, errors.New("保存失败")
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	themeSelect, ok := tester.AccessByRole(ui.RolePopUpButton, "主题")
	if !ok {
		t.Fatal("theme dropdown is missing")
	}
	tester.ClickAt(ui.Point{X: themeSelect.Bounds.X + themeSelect.Bounds.W/2, Y: themeSelect.Bounds.Y + themeSelect.Bounds.H/2})
	tester.Key(0, ui.KeyEnd)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if model.Config.Theme != "dark" || !model.Dark {
		t.Fatalf("theme after failed save = %q, dark = %v", model.Config.Theme, model.Dark)
	}
	themeSelect, ok = tester.AccessByRole(ui.RolePopUpButton, "主题")
	if !ok || themeSelect.Value != "深色" {
		t.Fatalf("theme dropdown after failed save = %+v (ok=%v), want 深色", themeSelect, ok)
	}
	if model.SettingsNotice != "保存失败" {
		t.Fatal("failed preference save should show its error")
	}
}

func TestSettingsHeadingsAlignAcrossAllSections(t *testing.T) {
	titleBars := []struct {
		name string
		bar  ui.TitleBar
	}{
		{name: "macos", bar: ui.TitleBar{Height: 28, Left: 72, Right: 14, Bottom: 28}},
		{name: "windows", bar: ui.TitleBar{Height: 32, Right: 138, Bottom: 32}},
	}
	for _, tb := range titleBars {
		t.Run(tb.name, func(t *testing.T) {
			model := NewModel()
			cfg := model.Config
			cfg.Services = []domain.ServiceInstance{{
				ID:         "deepl",
				ProviderID: domain.ProviderDeepL,
				Name:       "DeepL",
				Enabled:    true,
				Options:    domain.ServiceOptions{},
			}}
			model.SetConfig(cfg)
			tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
			tester.SetTitleBar(tb.bar)
			tester.Frame()

			general, ok := tester.AccessByRole(ui.RoleHeading, "通用")
			if !ok {
				t.Fatal("general heading is missing")
			}

			for _, tab := range []string{"服务", "OCR", "关于"} {
				if err := tester.Click(tab); err != nil {
					t.Fatal(err)
				}
				tester.Advance(260 * time.Millisecond)
				heading, ok := tester.AccessByRole(ui.RoleHeading, tab)
				if !ok {
					t.Fatalf("%q heading is missing", tab)
				}
				if absFloat(heading.Bounds.X-general.Bounds.X) > 0.5 ||
					absFloat(heading.Bounds.Y-general.Bounds.Y) > 0.5 ||
					absFloat(heading.Bounds.H-general.Bounds.H) > 0.5 {
					t.Fatalf("%q heading = %+v, want aligned with general %+v", tab, heading.Bounds, general.Bounds)
				}
				if tab == "服务" {
					list, ok := tester.Find("service-list-pane")
					if !ok {
						t.Fatal("service list pane is missing")
					}
					if absFloat(heading.Bounds.X-list.X) > 0.5 {
						t.Fatalf("services heading x = %.1f, list x = %.1f", heading.Bounds.X, list.X)
					}
				}
			}
		})
	}
}

func TestTranslationComposerUsesTallerInput(t *testing.T) {
	model := NewModel()
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()
	composer, ok := tester.Find("translation-input-shell")
	if !ok {
		t.Fatal("translation composer is missing its stable identity")
	}
	if composer.H <= 68 {
		t.Fatalf("translation composer height = %.1f, want more than 68", composer.H)
	}
}

func TestTranslationComposerShowsTextActionsNearBottomLeft(t *testing.T) {
	const draft = "Bonjour, comment allez-vous ?"
	model := NewModel()
	model.SetDraft(draft)
	model.languages.Source = "fr"
	model.Task = &domain.TaskSnapshot{Results: []domain.ServiceResult{{
		ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
		Output: &domain.Translation{Text: "你好，最近怎么样？"},
	}}}
	var spokenText, spokenLanguage string
	model.OnSpeak = func(text, language string, started func(), _ func(error)) {
		spokenText, spokenLanguage = text, language
		started()
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, tallTranslationTestHeight)
	defer tester.Close()
	composer, ok := tester.Find("translation-input-shell")
	if !ok {
		t.Fatal("translation composer is missing")
	}
	assertSourceActions := func(visible bool) {
		t.Helper()
		for _, label := range []string{"朗读原文", "复制原文"} {
			if _, ok := tester.Find(label); ok != visible {
				t.Fatalf("source action %q visible = %t, want %t", label, ok, visible)
			}
		}
	}
	assertSourceActions(false)
	tester.MoveTo(ui.Point{X: composer.X + 24, Y: composer.Y + composer.H - 14})
	assertSourceActions(true)
	if box, _ := tester.Find("translation-input-shell"); box != composer {
		t.Fatalf("hover moved the composer from %+v to %+v", composer, box)
	}
	if err := tester.Click("复制原文"); err != nil {
		t.Fatal(err)
	}
	if got := tester.Clipboard(); got != draft {
		t.Fatalf("clipboard = %q, want the source text", got)
	}
	if err := tester.Click("朗读原文"); err != nil {
		t.Fatal(err)
	}
	if spokenText != draft || spokenLanguage != "fr" {
		t.Fatalf("spoken text/language = %q/%q, want the source text and language", spokenText, spokenLanguage)
	}
	if _, ok := tester.Find("正在朗读原文"); !ok {
		t.Fatal("the source action did not show its playback state")
	}
	tester.MoveTo(ui.Point{X: 2, Y: 2})
	assertSourceActions(false)
}

func TestTranslationComposerGrowsWithDraftAndStopsAtScrollLimit(t *testing.T) {
	emptyModel := NewModel()
	emptyTester := newTimedTester(emptyModel.TranslationView, TranslationWidth, TranslationHeight)
	emptyTester.Frame()
	emptyTester.Frame()
	empty, ok := emptyTester.Find("translation-input-shell")
	if !ok {
		t.Fatal("translation composer is missing")
	}

	grownModel := NewModel()
	// Keep this draft between the minimum and maximum line counts on every platform.
	grownModel.Draft = "Line one\nLine two\nLine three\nLine four\nLine five"
	grownTester := newTimedTester(grownModel.TranslationView, TranslationWidth, TranslationHeight)
	grownTester.Frame()
	grownTester.Frame()
	grown, ok := grownTester.Find("translation-input-shell")
	if !ok {
		t.Fatal("grown translation composer is missing")
	}
	if grown.H <= empty.H {
		t.Fatalf("five-line draft composer height = %.1f, empty height = %.1f", grown.H, empty.H)
	}

	cappedModel := NewModel()
	cappedModel.Draft = strings.Repeat("Another line\n", 99) + "Last line"
	cappedTester := ui.NewTester(cappedModel.TranslationView, TranslationWidth, TranslationHeight)
	cappedTester.Frame()
	cappedTester.Frame()
	capped, ok := cappedTester.Find("translation-input-shell")
	if !ok {
		t.Fatal("capped translation composer is missing")
	}
	if capped.H <= grown.H {
		t.Fatalf("long draft composer height = %.1f, five-line height = %.1f", capped.H, grown.H)
	}
	if capped.H > 192 {
		t.Fatalf("composer height = %.1f, want scrolling after the input height cap", capped.H)
	}
}

func TestTranslationWindowHeightFollowsEnabledServiceCount(t *testing.T) {
	heightFor := func(services []domain.ServiceInstance) (int, ui.Rect) {
		t.Helper()
		model := NewModel()
		cfg := model.Config
		cfg.Services = services
		model.SetConfig(cfg)
		tester := newTimedTester(model.TranslationView, TranslationWidth, tallTranslationTestHeight)
		tester.Frame()
		last, ok := tester.Find("translation-service-preview-" + services[len(services)-1].ID)
		if !ok {
			t.Fatalf("last service preview is missing for %d services", len(services))
		}
		return model.TranslationWindowHeight(tester.Now()), last
	}

	oneHeight, oneLast := heightFor([]domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
	})
	twoHeight, twoLast := heightFor([]domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
		{ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: true},
	})

	if twoHeight <= oneHeight {
		t.Fatalf("two-service window height = %d, one-service = %d", twoHeight, oneHeight)
	}
	for _, item := range []struct {
		height int
		last   ui.Rect
	}{
		{oneHeight, oneLast},
		{twoHeight, twoLast},
	} {
		if inset := float32(item.height) - (item.last.Y + item.last.H); inset < 0 || inset > 12.5 {
			t.Fatalf("window height = %d, last service bottom = %.1f, inset = %.1f",
				item.height, item.last.Y+item.last.H, inset)
		}
	}
}

func TestExternalLongDraftFitsQueuedResultsBeforeFirstFrameAndResizesOnMismatch(t *testing.T) {
	model := NewModel()
	now := time.Unix(10, 0)
	longText := strings.Repeat("协议与标准：控制收发行为的规则，核心为 TCP/IP 协议族；终端系统位于互联网边缘，运行网络应用。\n", 6)
	queuedTask := &domain.TaskSnapshot{
		Ref:        domain.NewTaskRef("external-long"),
		Action:     domain.SelectionTranslate,
		State:      "running",
		Phase:      "translate",
		SourceText: longText,
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "queued"},
			{ServiceID: "zhipu", ServiceName: "智谱翻译", State: "queued"},
		},
	}

	model.PrepareExternalTranslation()
	model.SetTask(queuedTask, now)
	model.SetDraft(longText)

	height := model.TranslationWindowHeight(now)
	tester := newTimedTester(model.TranslationView, TranslationWidth, float32(height))
	defer tester.Close()
	tester.Frame()
	tester.Frame()

	last, ok := tester.Find("translation-result-zhipu")
	if !ok {
		t.Fatal("second queued result card is missing")
	}
	if inset := float32(height) - (last.Y + last.H); inset < 0 || inset > 16 {
		t.Fatalf("initial window height = %d, last result bottom = %.1f, inset = %.1f",
			height, last.Y+last.H, inset)
	}

	// Reusing the same translation view for a second consecutive long draft must re-record composer height.
	secondLongText := strings.Repeat("客户端通常是个人或移动设备，服务器多集中在大型数据中心中。\n", 6)
	model.PrepareExternalTranslation()
	model.SetTask(&domain.TaskSnapshot{
		Ref:        domain.NewTaskRef("external-long-2"),
		Action:     domain.ScreenshotTranslate,
		State:      "running",
		Phase:      "translate",
		SourceText: secondLongText,
		Results:    queuedTask.Results,
	}, now.Add(time.Second))
	model.SetDraft(secondLongText)
	tester.Frame()
	tester.Frame()
	if model.composerHeight <= composerBaseHeight {
		t.Fatalf("reused long-draft composerHeight = %.1f, want measured height > %d",
			model.composerHeight, composerBaseHeight)
	}

	// First measured height differing from the estimate must still trigger OnLayoutResize.
	resizes := 0
	model.OnLayoutResize = func() { resizes++ }
	model.SetDraft("short")
	model.observeComposerHeight(composerBaseHeight + 2*composerLineHeight)
	if resizes != 1 {
		t.Fatalf("OnLayoutResize calls on first mismatched composer measurement = %d, want 1", resizes)
	}
}

func TestPrepareInputTranslationClearsStaleDraftAndPreservesLanguages(t *testing.T) {
	model := NewModel()
	model.Draft = strings.Repeat("输入框也应该随着内容自然增长。", 16)
	model.languages = domain.LanguageChoice{Source: "ja", Target: "de"}
	model.PrepareInputTranslation()

	if model.Draft != "" {
		t.Fatalf("draft = %q, want empty", model.Draft)
	}
	if languages := model.TranslationLanguages(); languages.Source != "ja" || languages.Target != "de" {
		t.Fatalf("languages after input reset = %+v, want the previous choices", languages)
	}
}

func TestPrepareSelectionTranslationClearsStaleDraftAndPreservesLanguages(t *testing.T) {
	model := NewModel()
	model.Draft = "上一次划词留下的旧文本"
	model.languages = domain.LanguageChoice{Source: "en", Target: "ja"}
	model.SetTask(&domain.TaskSnapshot{
		Ref:    domain.NewTaskRef("previous"),
		Action: domain.SelectionTranslate,
		State:  "failed",
	}, time.Unix(1, 0))

	model.PrepareExternalTranslation()

	if model.Draft != "" || model.Task != nil {
		t.Fatalf("draft = %q, task = %+v; want a fresh selection translation", model.Draft, model.Task)
	}
	if languages := model.TranslationLanguages(); languages.Source != "en" || languages.Target != "ja" {
		t.Fatalf("languages after selection reset = %+v, want the previous choices", languages)
	}
}

func TestTranslationLanguageSwapConvertsAutoToEnglishRetranslatesAndIgnoresEnter(t *testing.T) {
	model := NewModel()
	model.Draft = "你好"
	var submitted []string
	model.OnSubmit = func(text string) {
		submitted = append(submitted, text)
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	if err := tester.Click("交换语言"); err != nil {
		t.Fatal(err)
	}
	if languages := model.TranslationLanguages(); languages.Source != "zh-Hans" || languages.Target != "en" {
		t.Fatalf("languages after first swap = %+v, want Chinese to English", languages)
	}
	if len(submitted) != 1 || submitted[0] != "你好" {
		t.Fatalf("submitted after first swap = %q, want auto re-translation", submitted)
	}

	// Pressing Enter after clicking swap must not trigger another swap.
	tester.Key(0, ui.KeyEnter)
	if languages := model.TranslationLanguages(); languages.Source != "zh-Hans" || languages.Target != "en" {
		t.Fatalf("languages after Enter = %+v, want unchanged Chinese to English", languages)
	}

	// Even when the swap button explicitly has focus, Enter must not trigger it.
	if err := tester.Focus("交换语言"); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	if languages := model.TranslationLanguages(); languages.Source != "zh-Hans" || languages.Target != "en" {
		t.Fatalf("languages after focused Enter = %+v, want unchanged Chinese to English", languages)
	}

	if err := tester.Click("交换语言"); err != nil {
		t.Fatal(err)
	}
	if languages := model.TranslationLanguages(); languages.Source != "en" || languages.Target != "zh-Hans" {
		t.Fatalf("languages after second swap = %+v, want English to Chinese", languages)
	}
	if got := swappedLanguages(domain.LanguageChoice{Source: automaticLanguage, Target: "en"}, "zh-Hans"); got.Source != "en" || got.Target != "zh-Hans" {
		t.Fatalf("swapping auto -> en = %+v, want en -> zh-Hans", got)
	}
}

func TestSettingsNavigationSelectionTracksAboutWhenWindowResizes(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight+80)
	tester.Frame()
	if err := tester.Click("关于"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(250 * time.Millisecond)
	selector, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator is missing on the about page")
	}
	about, ok := tester.AccessByRole(ui.RoleButton, "关于")
	if !ok {
		t.Fatal("about navigation item is missing")
	}
	if absFloat(selector.Y-about.Bounds.Y) > 0.5 {
		t.Fatalf("selection indicator settled at %.1f, about item at %.1f", selector.Y, about.Bounds.Y)
	}
}

func TestServicesPageKeepsListAndEditorSideBySide(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{
			ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
			Options: domain.ServiceOptions{},
		},
		{
			ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: false,
			Options: domain.ServiceOptions{},
		},
		{
			ID: "volcengine-ocr", ProviderID: domain.ProviderVolcengineOCR, Name: "火山 OCR", Enabled: true,
			Options: domain.ServiceOptions{domain.FieldMode: "text_block"},
		},
	}
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}

	if _, ok := tester.Find("service-list-pane"); !ok {
		t.Fatal("service list pane is missing")
	}
	if _, ok := tester.Find("service-editor-pane"); ok {
		t.Fatal("service list should not render the editor side-by-side before selection")
	}
	for _, name := range []string{"DeepL", "智谱翻译", "火山 OCR"} {
		if _, ok := tester.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("configured service %q is missing from the list", name)
		}
	}
	if tester.HasText("内置") || tester.HasText("密钥") {
		t.Fatal("service list should not expose built-in or credential badges")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "添加服务"); !ok {
		t.Fatal("add service control is missing from the header")
	}

	if err := tester.Click("DeepL"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.Find("service-editor-pane"); !ok {
		t.Fatal("clicking a service should drill into its editor")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "删除服务"); !ok {
		t.Fatal("delete service control is missing from the editor header")
	}
	if model.ServiceDraft == nil || model.ServiceDraft.ID != "deepl" {
		t.Fatalf("selected service = %+v, want the selected service", model.ServiceDraft)
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "返回"); !ok {
		t.Fatal("the drill-in editor should expose a back button")
	}
	if _, ok := tester.AccessByRole(ui.RoleSwitch, "启用"); ok {
		t.Fatal("the editor header should not repeat the enabled switch")
	}
}

func TestServiceListUsesNavigationSizeAndCompactSwitch(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{{
		ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
		Options: domain.ServiceOptions{},
	}}
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if serviceLabelSize != 13 {
		t.Fatalf("service label size = %d, want 13", serviceLabelSize)
	}
	enabled, ok := tester.AccessByRole(ui.RoleSwitch, "启用 DeepL")
	if !ok {
		t.Fatal("service list enabled switch is missing")
	}
	if enabled.Bounds.W > 32.5 || enabled.Bounds.H > 18.5 {
		t.Fatalf("enabled switch = %+v, want compact 32x18", enabled.Bounds)
	}
}

func TestServiceListActionsHaveNoHoverTooltip(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{{
		ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
		Options: domain.ServiceOptions{},
	}}
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	add, ok := tester.AccessByRole(ui.RoleButton, "添加服务")
	if !ok {
		t.Fatal("add service button is missing")
	}
	tester.MoveTo(ui.Point{X: add.Bounds.X + add.Bounds.W/2, Y: add.Bounds.Y + add.Bounds.H/2})
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	if countExactText(tester.Texts(), "添加服务") > 1 {
		t.Fatal("add service button should not show a hover tooltip")
	}
}

func TestAddServiceDialogGroupsProvidersWithoutCredentialBadges(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if tester.HasText("尚未添加服务") || tester.HasText("使用下方") {
		t.Fatalf("empty service list should remain blank, texts=%q", tester.Texts())
	}
	if err := tester.Click("添加服务"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.AccessByRole(ui.RoleDialog, "添加服务"); !ok {
		t.Fatal("add service dialog is missing")
	}
	if _, ok := tester.AccessByRole(ui.RoleHeading, "添加服务"); ok {
		t.Fatal("add service dialog should not show a visible title")
	}
	for _, text := range []string{"翻译", "OCR", "DeepL", "OpenAI", "硅基流动", "智谱翻译", "火山 OCR"} {
		if !tester.HasText(text) {
			t.Errorf("add service dialog is missing %q", text)
		}
	}
	for _, name := range []string{"DeepL", "OpenAI", "硅基流动", "智谱翻译", "火山 OCR"} {
		button, ok := tester.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("provider button %q is missing", name)
		}
		if button.Bounds.H > 44 {
			t.Fatalf("provider button %q height = %.1f, want at most 44", name, button.Bounds.H)
		}
	}
	if tester.HasText("内置") || tester.HasText("密钥") || tester.HasText("自带密钥") {
		t.Fatal("add service dialog should not split providers by built-in or credential type")
	}
	if err := tester.Click("火山 OCR"); err != nil {
		t.Fatal(err)
	}
	if model.addingService.Peek() {
		t.Fatal("choosing a provider should close the dialog")
	}
	if model.ServiceDraft == nil || model.ServiceDraft.ProviderID != "volcengine-ocr" {
		t.Fatalf("selected provider draft = %+v", model.ServiceDraft)
	}
	if !tester.HasText("Access Key") || !tester.HasText("Secret Key") {
		t.Fatal("the selected OCR provider should open its existing configuration form")
	}
}

func TestOpenAIProviderFormUsesProtocolAndModelControls(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, ok := catalog.Definition(domain.ProviderOpenAI)
	if !ok {
		t.Fatal("missing OpenAI definition")
	}
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	baseURL, ok := tester.AccessByRole(ui.RoleTextField, "Base URL")
	if !ok {
		t.Fatal("Base URL field is missing")
	}
	apiKey, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok {
		t.Fatal("API key field is missing")
	}
	protocol, ok := tester.AccessByRole(ui.RolePopUpButton, "协议")
	if !ok {
		t.Fatal("protocol select control is missing")
	}
	modelField, ok := tester.AccessByRole(ui.RoleComboBox, "模型")
	if !ok {
		t.Fatal("model field is missing")
	}
	if !(baseURL.Bounds.Y < apiKey.Bounds.Y && apiKey.Bounds.Y < protocol.Bounds.Y &&
		protocol.Bounds.Y < modelField.Bounds.Y) {
		t.Fatalf("field order y positions = %.1f, %.1f, %.1f, %.1f",
			baseURL.Bounds.Y, apiKey.Bounds.Y, protocol.Bounds.Y, modelField.Bounds.Y)
	}
	if got := model.ServiceOptions[domain.FieldBaseURL]; got != "https://api.openai.com/v1" {
		t.Fatalf("default Base URL = %q", got)
	}
	if got := model.ServiceOptions[domain.FieldProtocol]; got != domain.ProtocolCompletions {
		t.Fatalf("default protocol = %q", got)
	}
	if protocol.Value != "Completions" {
		t.Fatalf("protocol select value = %q, want Completions", protocol.Value)
	}
	if previewProviderIcon(domain.ProviderOpenAI, "OpenAI") == nil {
		t.Fatal("OpenAI provider icon is missing")
	}
}

func TestSiliconFlowProviderFormUsesOnlyAPIKeyAndModelDiscovery(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, ok := catalog.Definition(domain.ProviderSiliconFlow)
	if !ok {
		t.Fatal("missing SiliconFlow definition")
	}
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	if _, ok := tester.AccessByRole(ui.RoleTextField, "API Key"); !ok {
		t.Fatal("API key field is missing")
	}
	if _, ok := tester.AccessByRole(ui.RoleComboBox, "模型"); !ok {
		t.Fatal("model field is missing")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "获取模型"); !ok {
		t.Fatal("fetch models button is missing")
	}
	if _, ok := tester.AccessByRole(ui.RoleTextField, "Base URL"); ok {
		t.Fatal("SiliconFlow should not expose Base URL")
	}
	if _, ok := tester.AccessByRole(ui.RoleRadioGroup, "协议"); ok {
		t.Fatal("SiliconFlow should not expose a protocol switch")
	}
	if previewProviderIcon(domain.ProviderSiliconFlow, "硅基流动") == nil {
		t.Fatal("SiliconFlow provider icon is missing")
	}
}

func TestServiceTextInputsScrollHorizontally(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	longValue := strings.Repeat("long-provider-value-", 12)
	model.ServiceOptions[domain.FieldBaseURL] = longValue
	model.SecretValues[domain.FieldAPIKey] = longValue
	model.SecretChanged[domain.FieldAPIKey] = true
	model.ServiceOptions[domain.FieldModel] = longValue
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	tests := []struct {
		name      string
		key       domain.ProviderFieldKey
		role      ui.AccessRole
		label     string
		modifiers ui.Modifiers
	}{
		{
			name:  "Base URL trackpad",
			key:   domain.FieldBaseURL,
			role:  ui.RoleTextField,
			label: "Base URL",
		},
		{
			name:      "API Key Shift wheel",
			key:       domain.FieldAPIKey,
			role:      ui.RoleTextField,
			label:     "API Key",
			modifiers: ui.Shift,
		},
		{
			name:  "model trackpad",
			key:   domain.FieldModel,
			role:  ui.RoleComboBox,
			label: "模型",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			field, ok := tester.AccessByRole(test.role, test.label)
			if !ok {
				t.Fatalf("%s is missing", test.label)
			}
			if test.modifiers != 0 {
				tester.HoldModifiers(test.modifiers)
			}
			if test.modifiers == ui.Shift {
				tester.Scroll(field.Bounds.Center(), 0, 72)
			} else {
				tester.Scroll(field.Bounds.Center(), 72, 0)
			}
			if test.modifiers != 0 {
				tester.HoldModifiers(0)
			}
			state := model.serviceInputScrollState(test.key)
			if state.MaxX() <= 0 {
				t.Fatalf("%s has no horizontal overflow", test.label)
			}
			if state.X() <= 0 {
				t.Fatalf("%s did not scroll horizontally", test.label)
			}
		})
	}
}

func TestServiceSecretInputScrollBoundaryUsesMaskedWidth(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	longSecret := strings.Repeat("secret-value-", 20)
	model.SecretValues[domain.FieldAPIKey] = longSecret
	model.SecretChanged[domain.FieldAPIKey] = true
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	field, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok {
		t.Fatal("API Key field is missing")
	}
	tester.Scroll(field.Bounds.Center(), 5000, 0)
	tester.Frame()

	masked := strings.Repeat("•", len([]rune(longSecret)))
	expectedMaxX := ui.ShapeText(masked, s.Of(s.FontSize(serviceLabelSize)), 0).Width +
		2*serviceInputPadding + 1 - field.Bounds.W
	state := model.serviceInputScrollState(domain.FieldAPIKey)
	if state.MaxX() > expectedMaxX+2 {
		t.Fatalf("masked API Key scrolls %.1f DIPs past its visible text boundary, want at most %.1f",
			state.MaxX(), expectedMaxX)
	}
}

func TestServiceModelPopupStaysAnchoredAfterHorizontalScroll(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	longModel := "workbuddy-ai/" + strings.Repeat("long-model-name-", 12)
	model.ServiceOptions[domain.FieldModel] = longModel
	model.ServiceModels = []string{longModel, "gpt-5.2", "gpt-5.2-mini"}
	model.ServiceModelsLoaded = true
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	field, ok := tester.AccessByRole(ui.RoleComboBox, "模型")
	if !ok {
		t.Fatal("model field is missing")
	}
	tester.Scroll(field.Bounds.Center(), 72, 0)
	tester.ClickAt(field.Bounds.Center())
	tester.Frame()

	option, ok := tester.Find("gpt-5.2")
	if !ok {
		t.Fatal("model option is missing")
	}
	if option.X < field.Bounds.X-1 || option.X+option.W > field.Bounds.X+field.Bounds.W+1 {
		t.Fatalf("model option = %+v, field = %+v", option, field.Bounds)
	}
}

func TestServiceModelPickerSupportsKeyboardSelection(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	model.ServiceModels = []string{"gpt-a", "gpt-b"}
	model.ServiceModelsLoaded = true
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	field, ok := tester.AccessByRole(ui.RoleComboBox, "模型")
	if !ok {
		t.Fatal("model field is missing")
	}
	tester.ClickAt(field.Bounds.Center())
	tester.Frame()
	tester.Key(0, ui.KeyDown)
	tester.Key(0, ui.KeyEnter)

	if got := model.ServiceOptions[domain.FieldModel]; got != "gpt-a" {
		t.Fatalf("keyboard-selected model = %q, want gpt-a", got)
	}
}

func TestServiceModelPickerStaysClosedWithoutModels(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	field, ok := tester.AccessByRole(ui.RoleComboBox, "模型")
	if !ok {
		t.Fatal("model field is missing")
	}
	tester.ClickAt(field.Bounds.Center())
	tester.Frame()
	tester.Key(0, ui.KeyDown)
	tester.Frame()

	if model.serviceModelOpen.Peek() {
		t.Fatal("an empty model picker must stay closed")
	}
}

func TestServiceEditorShowsProviderHeaderInDetailView(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{{
		ID:         "openai",
		ProviderID: domain.ProviderOpenAI,
		Name:       "OpenAI",
		Enabled:    true,
		Options: domain.ServiceOptions{
			domain.FieldBaseURL: "https://api.openai.com/v1",
		},
	}}
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("OpenAI"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.Find("service-editor-pane"); !ok {
		t.Fatal("service editor pane is missing")
	}
	if _, ok := tester.AccessByRole(ui.RoleHeading, "OpenAI"); !ok {
		t.Fatal("service editor detail view should show the provider heading")
	}
}

func TestOpenAIProtocolSwitchUpdatesTheDraft(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	protocol, ok := tester.AccessByRole(ui.RolePopUpButton, "协议")
	if !ok || protocol.Value != "Completions" {
		t.Fatalf("protocol select = %+v (ok=%v), want Completions", protocol, ok)
	}
	tester.ClickAt(ui.Point{X: protocol.Bounds.X + protocol.Bounds.W/2, Y: protocol.Bounds.Y + protocol.Bounds.H/2})
	tester.Key(0, ui.KeyEnd)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := model.ServiceOptions[domain.FieldProtocol]; got != domain.ProtocolResponses {
		t.Fatalf("protocol = %q, want responses", got)
	}
	protocol, ok = tester.AccessByRole(ui.RolePopUpButton, "协议")
	if !ok || protocol.Value != "Responses" {
		t.Fatalf("protocol select after change = %+v (ok=%v), want Responses", protocol, ok)
	}
}

func TestOpenAIFetchModelsPopulatesTheModelChoices(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	var token int
	var gotService domain.ServiceInstance
	var gotSecrets domain.CredentialValues
	model.SettingsCommands.FetchModels = func(
		service domain.ServiceInstance,
		secrets domain.CredentialValues,
		startedToken int,
	) {
		gotService = service
		gotSecrets = secrets
		token = startedToken
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("获取模型"); err != nil {
		t.Fatal(err)
	}
	if gotService.ProviderID != domain.ProviderOpenAI || gotSecrets[domain.FieldAPIKey] != "secret" {
		t.Fatalf("fetch request = %+v, secrets = %#v", gotService, gotSecrets)
	}
	if !model.ServiceModelsLoading {
		t.Fatal("model fetch should be pending")
	}
	button, ok := tester.AccessByRole(ui.RoleButton, "获取中…")
	if !ok || !button.Disabled {
		t.Fatalf("fetch button = %+v (ok=%v), want a disabled loading state", button, ok)
	}

	model.FinishServiceModels(token, []string{"gpt-a", "gpt-b"}, nil)
	tester.Frame()
	if model.ServiceModelsLoading || !model.ServiceModelsLoaded {
		t.Fatalf("model fetch state loading=%t loaded=%t", model.ServiceModelsLoading, model.ServiceModelsLoaded)
	}
	field, ok := tester.AccessByRole(ui.RoleComboBox, "模型")
	if !ok {
		t.Fatal("model combobox is missing after fetching models")
	}
	tester.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
	tester.Frame()
	if !tester.HasText("gpt-b") {
		t.Fatalf("fetched model choices are missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("gpt-b"); err != nil {
		t.Fatal(err)
	}
	if got := model.ServiceOptions[domain.FieldModel]; got != "gpt-b" {
		t.Fatalf("selected model = %q, want gpt-b", got)
	}
}

func TestOpenAIFetchModelsButtonSitsRightOfTheModelField(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	field, ok := tester.AccessByRole(ui.RoleComboBox, "模型")
	if !ok {
		t.Fatal("model combobox is missing")
	}
	button, ok := tester.AccessByRole(ui.RoleButton, "获取模型")
	if !ok {
		t.Fatal("fetch models button is missing")
	}
	if button.Bounds.X < field.Bounds.X+field.Bounds.W {
		t.Fatalf("fetch button x = %.1f, model field ends at %.1f", button.Bounds.X, field.Bounds.X+field.Bounds.W)
	}
	fieldMiddle := field.Bounds.Y + field.Bounds.H/2
	buttonMiddle := button.Bounds.Y + button.Bounds.H/2
	if absFloat(fieldMiddle-buttonMiddle) > 1 {
		t.Fatalf("fetch button and model field are not vertically aligned: %.1f vs %.1f", fieldMiddle, buttonMiddle)
	}
}

func TestOpenAIFetchModelsReportsTheAvailableModelCount(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	var token int
	model.SettingsCommands.FetchModels = func(
		_ domain.ServiceInstance,
		_ domain.CredentialValues,
		startedToken int,
	) {
		token = startedToken
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("获取模型"); err != nil {
		t.Fatal(err)
	}
	model.FinishServiceModels(token, []string{"gpt-a", "gpt-b", "gpt-c"}, nil)
	tester.Frame()

	if _, ok := tester.AccessByRole(ui.RoleStatus, "获取到 3 个可用模型"); !ok {
		t.Fatalf("successful fetch feedback is missing, texts=%q", tester.Texts())
	}
}

func TestOpenAIFetchModelsReportsFailure(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	var token int
	model.SettingsCommands.FetchModels = func(
		_ domain.ServiceInstance,
		_ domain.CredentialValues,
		startedToken int,
	) {
		token = startedToken
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("获取模型"); err != nil {
		t.Fatal(err)
	}
	model.FinishServiceModels(token, nil, errors.New("request failed"))
	tester.Frame()

	if _, ok := tester.AccessByRole(ui.RoleStatus, "获取失败"); !ok {
		t.Fatalf("failed fetch feedback is missing, texts=%q", tester.Texts())
	}
}

func TestSiliconFlowFetchModelsUsesTheSharedModelPicker(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderSiliconFlow)
	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	var gotProvider domain.ProviderID
	var token int
	model.SettingsCommands.FetchModels = func(
		service domain.ServiceInstance,
		secrets domain.CredentialValues,
		startedToken int,
	) {
		gotProvider = service.ProviderID
		if secrets[domain.FieldAPIKey] != "secret" {
			t.Fatalf("API key = %q", secrets[domain.FieldAPIKey])
		}
		token = startedToken
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("获取模型"); err != nil {
		t.Fatal(err)
	}
	if gotProvider != domain.ProviderSiliconFlow || !model.ServiceModelsLoading {
		t.Fatalf("provider = %q, loading = %t", gotProvider, model.ServiceModelsLoading)
	}
	model.FinishServiceModels(token, []string{"Qwen/Qwen3-8B"}, nil)
	if !model.ServiceModelsLoaded || !slices.Equal(model.ServiceModels, []string{"Qwen/Qwen3-8B"}) {
		t.Fatalf("models = %#v, loaded = %t", model.ServiceModels, model.ServiceModelsLoaded)
	}
}

func TestModelFetchIsOnlyShownForModelDiscoveryProviders(t *testing.T) {
	for _, providerID := range []domain.ProviderID{domain.ProviderDeepL, domain.ProviderZhipu} {
		t.Run(string(providerID), func(t *testing.T) {
			model := NewModel()
			model.Section = SectionServices
			definition, ok := catalog.Definition(providerID)
			if !ok {
				t.Fatalf("missing provider %q", providerID)
			}
			model.beginNewService(definition)
			tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
			if _, ok := tester.AccessByRole(ui.RoleButton, "获取模型"); ok {
				t.Fatalf("%s should not expose model fetching", providerID)
			}
			if _, ok := tester.AccessByRole(ui.RoleRadioGroup, "协议"); ok {
				t.Fatalf("%s should not expose protocol selection", providerID)
			}
		})
	}
}

func TestOpenAISaveRejectsUnknownModelAfterFetchingTheList(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	model.ServiceOptions[domain.FieldModel] = "missing-model"
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	saveCount := 0
	model.SettingsCommands.SaveService = func(service domain.ServiceInstance, secrets domain.CredentialValues) (settings.Config, error) {
		saveCount++
		cfg := model.Config
		cfg.Services = append(cfg.Services, service)
		return cfg, nil
	}
	var token int
	fetchCount := 0
	model.SettingsCommands.FetchModels = func(
		_ domain.ServiceInstance,
		_ domain.CredentialValues,
		startedToken int,
	) {
		fetchCount++
		token = startedToken
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if fetchCount != 1 || !model.ServiceModelsLoading {
		t.Fatalf("fetch count = %d, loading = %t", fetchCount, model.ServiceModelsLoading)
	}
	if saveCount != 0 {
		t.Fatal("saving should wait for the model list")
	}

	model.FinishServiceModels(token, []string{"known-model"}, nil)
	tester.Frame()
	if saveCount != 0 {
		t.Fatal("an unknown model must not be saved")
	}
	if model.ServiceModelError != "该模型不存在" || !tester.HasText("该模型不存在") {
		t.Fatalf("model error = %q, text present = %t", model.ServiceModelError, tester.HasText("该模型不存在"))
	}
	if _, ok := tester.AccessByRole(ui.RoleStatus, "该模型不存在"); !ok {
		t.Fatal("unknown model notice should float above the service actions")
	}
}

func TestOpenAISaveUsesKnownFetchedModel(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	model.ServiceOptions[domain.FieldModel] = "known-model"
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	model.ServiceModels = []string{"known-model", "other-model"}
	model.ServiceModelsLoaded = true
	saveCount := 0
	model.SettingsCommands.SaveService = func(service domain.ServiceInstance, secrets domain.CredentialValues) (settings.Config, error) {
		saveCount++
		cfg := model.Config
		cfg.Services = append(cfg.Services, service)
		return cfg, nil
	}

	model.saveService()
	if saveCount != 1 {
		t.Fatalf("save count = %d, want 1", saveCount)
	}
	if model.ServiceModelError != "" {
		t.Fatalf("model error = %q", model.ServiceModelError)
	}
}

func TestSiliconFlowSaveRejectsUnknownModel(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderSiliconFlow)
	model.beginNewService(definition)
	model.ServiceOptions[domain.FieldModel] = "missing-model"
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	model.ServiceModels = []string{"Qwen/Qwen3-8B"}
	model.ServiceModelsLoaded = true
	saveCount := 0
	model.SettingsCommands.SaveService = func(service domain.ServiceInstance, secrets domain.CredentialValues) (settings.Config, error) {
		saveCount++
		return model.Config, nil
	}

	model.saveService()
	if saveCount != 0 {
		t.Fatal("an unknown SiliconFlow model must not be saved")
	}
	if model.ServiceModelError != "该模型不存在" {
		t.Fatalf("model error = %q", model.ServiceModelError)
	}
}

func TestOpenAIStaleModelFetchDoesNotReplaceCurrentList(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	var firstToken int
	model.SettingsCommands.FetchModels = func(
		_ domain.ServiceInstance,
		_ domain.CredentialValues,
		token int,
	) {
		firstToken = token
	}
	model.beginServiceModelsFetch(false)
	model.invalidateServiceModels()
	var secondToken int
	model.SettingsCommands.FetchModels = func(
		_ domain.ServiceInstance,
		_ domain.CredentialValues,
		token int,
	) {
		secondToken = token
	}
	model.beginServiceModelsFetch(false)

	model.FinishServiceModels(firstToken, []string{"stale"}, nil)
	if model.ServiceModelsLoaded || len(model.ServiceModels) != 0 {
		t.Fatalf("stale models = %#v", model.ServiceModels)
	}
	model.FinishServiceModels(secondToken, []string{"current"}, nil)
	if !model.ServiceModelsLoaded || !slices.Equal(model.ServiceModels, []string{"current"}) {
		t.Fatalf("current models = %#v, loaded = %t", model.ServiceModels, model.ServiceModelsLoaded)
	}
}

func TestServiceListTogglesAndDeletesTheSelectedService(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{
			ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
			Options: domain.ServiceOptions{},
		},
		{
			ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: false,
			Options: domain.ServiceOptions{domain.FieldModel: "glm-4-flash"},
		},
	}
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	enabled, ok := tester.AccessByRole(ui.RoleSwitch, "启用 DeepL")
	if !ok {
		t.Fatal("service list enabled switch is missing")
	}
	tester.ClickAt(ui.Point{X: enabled.Bounds.X + enabled.Bounds.W/2, Y: enabled.Bounds.Y + enabled.Bounds.H/2})
	if model.Config.Services[0].Enabled {
		t.Fatal("clicking the list switch should disable the service")
	}
	if _, ok := model.Config.Services[0].Options[domain.ProviderFieldKey("endpoint")]; ok {
		t.Fatal("toggling a service should remove the legacy endpoint option")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "DeepL"); !ok {
		t.Fatal("disabled services should remain in the list")
	}
	if err := tester.Click("DeepL"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("删除服务"); err != nil {
		t.Fatal(err)
	}
	if len(model.Config.Services) != 2 {
		t.Fatalf("delete should wait for confirmation, got services = %+v", model.Config.Services)
	}
	if err := tester.Click("删除"); err != nil {
		t.Fatal(err)
	}
	if len(model.Config.Services) != 1 || model.Config.Services[0].ID != "zhipu" {
		t.Fatalf("services after delete = %+v", model.Config.Services)
	}
	if model.ServiceDraft != nil {
		t.Fatalf("selection after delete = %+v, want return to service list", model.ServiceDraft)
	}
}

func TestServiceListToggleFailureKeepsStateAndShowsNotice(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{{
		ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
		Options: domain.ServiceOptions{},
	}}
	model.SetConfig(cfg)
	model.SettingsCommands.SaveService = func(domain.ServiceInstance, domain.CredentialValues) (settings.Config, error) {
		return settings.Config{}, errors.New("保存失败")
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	enabled, ok := tester.AccessByRole(ui.RoleSwitch, "启用 DeepL")
	if !ok {
		t.Fatal("service list enabled switch is missing")
	}
	tester.ClickAt(ui.Point{X: enabled.Bounds.X + enabled.Bounds.W/2, Y: enabled.Bounds.Y + enabled.Bounds.H/2})
	if !model.Config.Services[0].Enabled {
		t.Fatal("failed persistence should keep the previous enabled state")
	}
	if !tester.HasText("保存失败") {
		t.Fatal("failed list toggle should show notice on the service list")
	}
}

func TestServiceListEnabledSwitchUsesVividBlue(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{{
		ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
		Options: domain.ServiceOptions{},
	}}
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(200 * time.Millisecond)
	tester.SetWindowActive(false)
	tester.Frame()
	enabled, ok := tester.AccessByRole(ui.RoleSwitch, "启用 DeepL")
	if !ok {
		t.Fatal("service list enabled switch is missing")
	}
	frame := tester.Image()
	for y := int(enabled.Bounds.Y); y < int(enabled.Bounds.Y+enabled.Bounds.H); y++ {
		for x := int(enabled.Bounds.X); x < int(enabled.Bounds.X+enabled.Bounds.W); x++ {
			pixel := frame.RGBAAt(x, y)
			if pixel.R < 90 && pixel.B > 220 && int(pixel.B)-int(pixel.R) > 130 {
				return
			}
		}
	}
	t.Fatal("enabled switch capsule should use a vivid blue")
}

func TestServiceEditorOmitsNameEndpointAndPromptFields(t *testing.T) {
	for _, definition := range catalog.All() {
		t.Run(string(definition.ID), func(t *testing.T) {
			model := NewModel()
			model.Section = SectionServices
			if !catalog.RequiresSetup(definition.ID) {
				model.beginService(domain.ServiceInstance{
					ID:         string(definition.ID),
					ProviderID: definition.ID,
					Name:       definition.Name,
					Enabled:    true,
				})
			} else {
				model.beginNewService(definition)
			}
			tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
			for _, label := range []string{"服务名称", "接口地址", "翻译提示词"} {
				if tester.HasText(label) {
					t.Errorf("%s editor should not expose %q", definition.ID, label)
				}
			}
		})
	}
}

func TestServiceEditorUsesUnifiedFormSurface(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, ok := catalog.Definition("zhipu")
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	form, ok := tester.Find("服务配置表单")
	if !ok {
		t.Fatal("service editor form surface is missing")
	}
	actionBar, ok := tester.Find("服务操作")
	if !ok {
		t.Fatal("service action bar is missing")
	}
	modelField, ok := tester.AccessByRole(ui.RoleTextField, "模型")
	if !ok {
		t.Fatal("model field is missing")
	}
	apiKey, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok {
		t.Fatal("API key field is missing")
	}
	if modelField.Bounds.X < form.X || modelField.Bounds.X+modelField.Bounds.W > form.X+form.W ||
		modelField.Bounds.Y < form.Y || modelField.Bounds.Y+modelField.Bounds.H > form.Y+form.H {
		t.Fatalf("model field %+v is outside the editor form %+v", modelField.Bounds, form)
	}
	if apiKey.Bounds.X < form.X || apiKey.Bounds.X+apiKey.Bounds.W > form.X+form.W ||
		apiKey.Bounds.Y < form.Y {
		t.Fatalf("API key %+v is outside the editor form %+v", apiKey.Bounds, form)
	}
	save, ok := tester.AccessByRole(ui.RoleButton, "保存")
	if !ok {
		t.Fatal("save button is missing")
	}
	validate, ok := tester.AccessByRole(ui.RoleButton, "验证")
	if !ok {
		t.Fatal("validate button is missing")
	}
	if save.Bounds.H != serviceControlHeight || validate.Bounds.H != serviceControlHeight ||
		save.Bounds.Y < actionBar.Y {
		t.Fatalf("action bar buttons save=%+v validate=%+v bar=%+v", save.Bounds, validate.Bounds, actionBar)
	}
}

func TestProviderAssetsAreHighResolutionWithTransparentCorners(t *testing.T) {
	for _, name := range []string{"zhipu", "volcengine_ocr", "deepl"} {
		t.Run(name, func(t *testing.T) {
			file, err := os.Open("assets/providers/" + name + ".png")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			img, err := png.Decode(file)
			if err != nil {
				t.Fatal(err)
			}
			bounds := img.Bounds()
			width, height := bounds.Dx(), bounds.Dy()
			if width != height || width != 128 {
				t.Errorf("asset is %dx%d, want a 128x128 square", width, height)
			}
			for _, p := range []image.Point{
				bounds.Min,
				{X: bounds.Max.X - 1, Y: bounds.Min.Y},
				{X: bounds.Min.X, Y: bounds.Max.Y - 1},
				bounds.Max.Sub(image.Pt(1, 1)),
			} {
				if _, _, _, alpha := img.At(p.X, p.Y).RGBA(); alpha > 0x0101 {
					t.Errorf("corner %v has alpha %d, want transparent", p, alpha)
				}
			}
		})
	}
}

func absFloat(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func countExactText(texts []string, want string) int {
	count := 0
	for _, text := range texts {
		if text == want {
			count++
		}
	}
	return count
}

func TestTranslationEnterShowsDemoResult(t *testing.T) {
	model := NewModel()
	model.Draft = "Translate this sentence."
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	if tester.HasText("DeepL") {
		t.Fatal("translation result is already visible before submitting")
	}

	tester.Key(0, ui.KeyEnter)
	if !tester.HasText("DeepL") || !tester.HasText("智谱翻译") {
		t.Fatal("Enter did not reveal a translation result")
	}
}

func TestTranslationShiftEnterKeepsComposerOpen(t *testing.T) {
	model := NewModel()
	model.Draft = "First line"
	var submitted []string
	model.OnSubmit = func(text string) {
		submitted = append(submitted, text)
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()
	tester.Key(ui.Shift, ui.KeyEnter)
	tester.Type("Second line")
	tester.Key(0, ui.KeyEnter)

	if len(submitted) != 1 || submitted[0] != "First line\nSecond line" {
		t.Fatalf("submitted = %#v", submitted)
	}
}

func TestTranslationPasteInsertsTextAndSubmitsImmediately(t *testing.T) {
	model := NewModel()
	var submitted []string
	model.OnSubmit = func(text string) {
		submitted = append(submitted, text)
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	tester.SetClipboard("Paste this paragraph")
	tester.Key(ui.Cmd, ui.KeyV)

	if len(submitted) != 1 || submitted[0] != "Paste this paragraph" {
		t.Fatalf("submitted = %#v", submitted)
	}
	if model.Draft != "Paste this paragraph" {
		t.Fatalf("draft = %q", model.Draft)
	}
}

func TestTranslationWhitespacePasteDoesNotSubmit(t *testing.T) {
	model := NewModel()
	submitted := 0
	model.OnSubmit = func(string) {
		submitted++
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	tester.SetClipboard(" \n\t ")
	tester.Key(ui.Cmd, ui.KeyV)

	if submitted != 0 {
		t.Fatalf("whitespace paste submitted %d translations", submitted)
	}
}

func TestTranslationTaskRendersServiceResults(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "partial",
		Phase:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "one", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: "Translated"},
			},
			{
				ServiceID: "two", ServiceName: "智谱翻译", State: "failed",
				Error: &domain.Failure{Message: "鉴权失败"},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	if !tester.HasText("Translated") || !tester.HasText("鉴权失败") {
		t.Fatal("translation task results should render in provider cards")
	}
}

func TestEmptyTranslationDraftKeepsEmptyState(t *testing.T) {
	model := NewModel()
	model.Config.Services = nil
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Phase:  "draft",
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	if !tester.HasText("输入文字后按 Enter") {
		t.Fatal("empty translation draft is missing its empty state")
	}
	if tester.HasText("正在翻译…") {
		t.Fatal("empty translation draft rendered a pending result")
	}
}

func TestYoudaoPinnedFirstInTranslationWindowWhileSettingsKeepsOrder(t *testing.T) {
	model := NewModel()
	model.Config.Services = []domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
		{ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: true},
		{ID: "youdao", ProviderID: domain.ProviderYoudao, Name: "有道翻译", Enabled: true},
	}

	settingsList := model.servicesByCategory(domain.ProviderTranslation)
	if len(settingsList) != 3 || settingsList[0].ID != "deepl" || settingsList[1].ID != "zhipu" || settingsList[2].ID != "youdao" {
		t.Fatalf("settings order = %+v, want [deepl zhipu youdao]", settingsList)
	}

	translationList := model.orderedTranslationServices()
	if len(translationList) != 3 || translationList[0].ID != "youdao" || translationList[1].ID != "deepl" || translationList[2].ID != "zhipu" {
		t.Fatalf("translation preview order = %+v, want [youdao deepl zhipu]", translationList)
	}
}

func TestAddYoudaoSavesDirectlyWithoutOpeningEditor(t *testing.T) {
	model := NewModel()
	model.Config.Services = nil
	installServiceCommands(model)
	definition, ok := catalog.Definition(domain.ProviderYoudao)
	if !ok {
		t.Fatal("missing Youdao definition")
	}

	model.addingService.Set(true)
	model.beginNewService(definition)

	if model.ServiceDraft != nil {
		t.Fatalf("Youdao should not open service editor, got draft %+v", model.ServiceDraft)
	}
	if model.addingService.Peek() {
		t.Fatal("add service dialog should close immediately")
	}
	if len(model.Config.Services) != 1 || model.Config.Services[0].ProviderID != domain.ProviderYoudao {
		t.Fatalf("services = %+v", model.Config.Services)
	}
}

func TestYoudaoDictionaryCardRendersSectionsAndLinks(t *testing.T) {
	model := NewModel()
	var spokenText, spokenLang, jumpedWord string
	model.OnSpeak = func(text, language string, _ func(), _ func(error)) {
		spokenText = text
		spokenLang = language
	}
	model.OnLookupWord = func(word string) {
		jumpedWord = word
	}
	model.Task = &domain.TaskSnapshot{
		Ref:        domain.NewTaskRef("dict-1"),
		Action:     domain.InputTranslate,
		State:      "succeeded",
		Phase:      "done",
		SourceText: "bus",
		Source:     "en",
		Target:     "zh-Hans",
		Results: []domain.ServiceResult{{
			ServiceID:   "youdao",
			ServiceName: "有道翻译",
			State:       "succeeded",
			Output: &domain.Translation{
				Text:   "英 /bʌs/\nn. 公共汽车",
				Source: "en",
				Target: "zh-Hans",
				Format: "plain",
				Dictionary: &domain.DictionaryEntry{
					Word: "bus",
					Phonetics: []domain.DictionaryPhonetic{
						{Label: "UK", Value: "bʌs", Language: "en-GB"},
						{Label: "US", Value: "bʌs", Language: "en-US"},
					},
					Parts: []domain.DictionaryPart{
						{Part: "n.", Means: []string{"公共汽车；总线"}},
					},
					Exchanges: []domain.DictionaryExchange{
						{Name: "复数", Words: []string{"buses", "busses"}},
					},
					Phrases: []domain.DictionaryPhrase{
						{Word: "Bus Stop", Means: []string{"巴士站", "公共汽车站"}},
					},
				},
			},
		}},
	}

	tester := ui.NewTesterWith(
		model.TranslationView,
		TranslationWidth,
		TranslationMaxHeight,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}},
	)
	for _, want := range []string{"/bʌs/", "n.", "公共汽车；总线", "复数", "buses", "相关短语", "Bus Stop"} {
		if !tester.HasText(want) {
			t.Fatalf("rich dictionary card missing %q", want)
		}
	}

	if err := tester.Click("英 /bʌs/"); err != nil {
		t.Fatal(err)
	}
	if spokenText != "bus" || spokenLang != "en-GB" {
		t.Fatalf("phonetic speech = (%q, %q), want (bus, en-GB)", spokenText, spokenLang)
	}

	if err := tester.Click("buses"); err != nil {
		t.Fatal(err)
	}
	if jumpedWord != "buses" {
		t.Fatalf("exchange link lookup = %q, want buses", jumpedWord)
	}

	if err := tester.Click("Bus Stop"); err != nil {
		t.Fatal(err)
	}
	if jumpedWord != "Bus Stop" {
		t.Fatalf("phrase link lookup = %q, want Bus Stop", jumpedWord)
	}
}

func TestTranslationResultCardsGrowWithStreamingText(t *testing.T) {
	model := NewModel()
	shortText := "短句"
	longText := strings.Repeat("这是一段持续返回的流式翻译内容，", 12)
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "partial",
		Phase:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "short", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: shortText},
			},
			{
				ServiceID: "long", ServiceName: "智谱翻译", State: "running",
				PartialText: longText,
			},
		},
	}
	tester := ui.NewTesterWith(
		model.TranslationView,
		TranslationWidth,
		tallTranslationTestHeight,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}},
	)

	short, ok := tester.Find("translation-result-short")
	if !ok {
		t.Fatal("short result card is missing")
	}
	long, ok := tester.Find("translation-result-long")
	if !ok {
		t.Fatal("long result card is missing")
	}
	if long.H <= short.H+20 {
		t.Fatalf("long result card height = %.1f, short = %.1f; want a taller card", long.H, short.H)
	}
}

func TestTranslationPinToggles(t *testing.T) {
	model := NewModel()
	var changes []bool
	model.OnPinChange = func(pinned bool) { changes = append(changes, pinned) }
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	bluePin := func(label string) bool {
		bounds, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing pin button %q", label)
		}
		frame := tester.Image()
		for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
			for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
				pixel := frame.RGBAAt(x, y)
				if pixel.R < 60 && int(pixel.B)-int(pixel.G) > 46 && pixel.B > 165 {
					return true
				}
			}
		}
		return false
	}
	if bluePin("固定窗口") {
		t.Fatal("the unpinned glyph should be neutral")
	}
	if err := tester.Click("固定窗口"); err != nil {
		t.Fatal(err)
	}
	if !model.Pinned {
		t.Fatal("pin button should keep the translation window visible")
	}
	if bluePin("取消固定窗口") {
		t.Fatal("the pinned glyph should stay monochrome, not blue")
	}
	if _, ok := tester.Find("取消固定窗口"); !ok {
		t.Fatal("missing unpin button after pinning")
	}
	if err := tester.Click("取消固定窗口"); err != nil {
		t.Fatal(err)
	}
	if model.Pinned {
		t.Fatal("the second click should unpin the translation window")
	}
	if len(changes) != 2 || !changes[0] || changes[1] {
		t.Fatalf("pin changes sent to the window = %v, want [true false]", changes)
	}
}

func TestServiceEditorAddsConfiguredInstance(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	definition, ok := catalog.Definition("deepl")
	if !ok {
		t.Fatal("missing DeepL definition")
	}

	model.beginNewService(definition)
	model.saveService()

	if len(model.Config.Services) != 2 {
		t.Fatalf("services = %+v", model.Config.Services)
	}
	added := model.Config.Services[len(model.Config.Services)-1]
	if added.ProviderID != domain.ProviderDeepL || !added.Enabled {
		t.Fatalf("added service = %+v", added)
	}
}

func TestServiceEditorClosesOnSaveAndReloadsSavedSecret(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("deepl")
	if !ok {
		t.Fatal("missing DeepL definition")
	}
	model.SettingsCommands.SaveService = func(service domain.ServiceInstance, _ domain.CredentialValues) (settings.Config, error) {
		service.SecretRef = "services/deepl/live"
		cfg := model.Config
		cfg.Services = []domain.ServiceInstance{service}
		return cfg, nil
	}
	model.SettingsCommands.LoadSecrets = func(_ domain.ServiceInstance, token int) {
		model.FinishServiceSecrets(token, domain.CredentialValues{domain.FieldAPIKey: "saved-secret"}, nil)
	}

	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "saved-secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	model.saveService()

	if model.ServiceDraft != nil {
		t.Fatal("saving should close the service editor and return to the service list")
	}

	saved := model.Config.Services[0]
	model.beginService(saved)
	if got := model.SecretValues[domain.FieldAPIKey]; got != "saved-secret" {
		t.Fatalf("reloaded secret = %q", got)
	}
	if model.serviceDirty() {
		t.Fatal("reopened saved service should have a clean baseline")
	}
}

func TestServiceSecretLoadIgnoresStaleSelection(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{
			ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
			SecretRef: "services/deepl/live",
		},
		{
			ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: true,
			SecretRef: "services/zhipu/live",
		},
	}
	model.SetConfig(cfg)
	var firstToken int
	var secondToken int
	model.SettingsCommands.LoadSecrets = func(service domain.ServiceInstance, token int) {
		if service.ID == "deepl" {
			firstToken = token
			return
		}
		secondToken = token
	}

	model.beginService(cfg.Services[0])
	if !model.ServiceSecretsLoading {
		t.Fatal("selecting a stored service should start an asynchronous secret load")
	}
	model.beginService(cfg.Services[1])
	model.FinishServiceSecrets(
		firstToken,
		domain.CredentialValues{domain.FieldAPIKey: "deepl-secret"},
		nil,
	)
	if got := model.SecretValues[domain.FieldAPIKey]; got != "" {
		t.Fatalf("stale secret load populated the current draft with %q", got)
	}
	if !model.ServiceSecretsLoading {
		t.Fatal("stale secret load should not finish the current request")
	}

	model.FinishServiceSecrets(
		secondToken,
		domain.CredentialValues{domain.FieldAPIKey: "zhipu-secret"},
		nil,
	)
	if model.ServiceSecretsLoading {
		t.Fatal("current secret load should finish")
	}
	if got := model.SecretValues[domain.FieldAPIKey]; got != "zhipu-secret" {
		t.Fatalf("loaded secret = %q", got)
	}
}

func TestServiceActionsWaitForSecretLoad(t *testing.T) {
	model := NewModel()
	service := domain.ServiceInstance{
		ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
		SecretRef: "services/deepl/live",
	}
	model.Config.Services = []domain.ServiceInstance{service}
	model.SettingsCommands.LoadSecrets = func(domain.ServiceInstance, int) {}
	model.beginService(service)
	model.Section = SectionServices
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	for _, label := range []string{"保存", "验证"} {
		button, ok := tester.AccessByRole(ui.RoleButton, label)
		if !ok || !button.Disabled {
			t.Fatalf("%s should be disabled while secrets load", label)
		}
	}
	if !tester.HasText("正在读取服务密钥…") {
		t.Fatal("secret loading state should be visible")
	}
}

func TestServiceEditorRequiresNewSecretWhenSavedCredentialIsMissing(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	model.SettingsCommands.LoadSecrets = func(_ domain.ServiceInstance, token int) {
		model.FinishServiceSecrets(token, nil, errors.New("credential missing"))
	}
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: domain.ProviderZhipu,
		Name:       "智谱翻译",
		Enabled:    true,
		SecretRef:  "services/zhipu/missing",
		Options:    domain.ServiceOptions{},
	}
	model.Config.Services = []domain.ServiceInstance{service}
	model.beginService(service)

	if model.ServiceDraft.SecretRef != "" {
		t.Fatal("missing credentials must not leave a stale secret reference")
	}
	if !strings.Contains(model.SettingsNotice, "重新输入") {
		t.Fatalf("settings notice = %q", model.SettingsNotice)
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	for _, label := range []string{"保存", "验证"} {
		button, ok := tester.AccessByRole(ui.RoleButton, label)
		if !ok || !button.Disabled {
			t.Fatalf("%s should stay disabled until a replacement secret is entered", label)
		}
	}
	field, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok {
		t.Fatal("API Key field is missing")
	}
	tester.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
	tester.Type("replacement")
	for _, label := range []string{"保存", "验证"} {
		button, ok := tester.AccessByRole(ui.RoleButton, label)
		if !ok || button.Disabled {
			t.Fatalf("%s should enable after a replacement secret is entered", label)
		}
	}
}

func TestSecretFieldEyeTogglesPasswordRendering(t *testing.T) {
	model := NewModel()
	model.SettingsCommands.LoadSecrets = func(_ domain.ServiceInstance, token int) {
		model.FinishServiceSecrets(token, domain.CredentialValues{domain.FieldAPIKey: "saved-secret"}, nil)
	}
	model.beginService(domain.ServiceInstance{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/live",
		Options:    domain.ServiceOptions{},
	})
	model.Section = SectionServices
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	field, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || !field.Password {
		t.Fatal("API key should start masked")
	}
	shell, shellOK := tester.Find("secret-field-api_key")
	eye, eyeOK := tester.Find("显示 API Key")
	if !shellOK || !eyeOK || eye.X < shell.X || eye.X+eye.W > shell.X+shell.W ||
		eye.Y < shell.Y || eye.Y+eye.H > shell.Y+shell.H {
		t.Fatalf("eye %+v should sit inside secret field %+v", eye, shell)
	}
	if err := tester.Click("显示 API Key"); err != nil {
		t.Fatal(err)
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || field.Password {
		t.Fatal("API key should be visible after clicking the eye")
	}
	if field.Value != "saved-secret" {
		t.Fatal("API key value should remain in the visible field")
	}
	if err := tester.Click("隐藏 API Key"); err != nil {
		t.Fatal(err)
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || !field.Password {
		t.Fatal("API key should be masked again")
	}
}

func TestServiceEditorFieldsStayAlignedAtMinimumWindowSize(t *testing.T) {
	for _, definition := range catalog.All() {
		t.Run(string(definition.ID), func(t *testing.T) {
			model := NewModel()
			model.Section = SectionServices
			if !catalog.RequiresSetup(definition.ID) {
				model.beginService(domain.ServiceInstance{
					ID:         string(definition.ID),
					ProviderID: definition.ID,
					Name:       definition.Name,
					Enabled:    true,
				})
			} else {
				model.beginNewService(definition)
			}
			tester := ui.NewTester(model.SettingsView, 620, 440)
			save, hasSave := tester.AccessByRole(ui.RoleButton, "保存")
			verify, hasVerify := tester.AccessByRole(ui.RoleButton, "验证")
			if !hasSave || !hasVerify {
				t.Fatal("editor is missing its save or validation control")
			}
			editor, hasEditor := tester.Find("service-editor-pane")
			if !hasEditor {
				t.Fatal("service editor pane is missing")
			}
			if save.Bounds.Y != verify.Bounds.Y || save.Bounds.H != verify.Bounds.H || save.Bounds.W != verify.Bounds.W {
				t.Fatalf("save %+v and validate %+v should align and have the same size", save.Bounds, verify.Bounds)
			}
			for _, field := range definition.Fields {
				role := ui.RoleTextField
				switch {
				case catalog.SupportsModelDiscovery(definition.ID) && field.Key == domain.FieldModel:
					role = ui.RoleComboBox
				case field.Kind == domain.ProviderFieldSelect:
					role = ui.RolePopUpButton
				}
				label, hasLabel := tester.AccessByRole(ui.RoleText, field.Label)
				input, hasInput := tester.AccessByRole(role, field.Label)
				if !hasLabel || !hasInput {
					t.Fatalf("field %q should remain available in the scroll area", field.Label)
				}
				if label.Bounds.X >= input.Bounds.X ||
					absFloat((label.Bounds.Y+label.Bounds.H/2)-(input.Bounds.Y+input.Bounds.H/2)) > 4 ||
					input.Bounds.X < editor.X || input.Bounds.X+input.Bounds.W > editor.X+editor.W {
					t.Fatalf("field %q label %+v and control %+v are not horizontally aligned inside the editor", field.Label, label.Bounds, input.Bounds)
				}
			}
		})
	}
}

func TestServiceEditorSaveTracksEditsFromTheForm(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	model.SettingsCommands.LoadSecrets = func(_ domain.ServiceInstance, token int) {
		model.FinishServiceSecrets(token, domain.CredentialValues{domain.FieldAPIKey: "saved-secret"}, nil)
	}
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: domain.ProviderZhipu,
		Name:       "智谱翻译",
		Enabled:    true,
		SecretRef:  "services/zhipu/live",
		Options: domain.ServiceOptions{
			domain.ProviderFieldKey("endpoint"): "https://open.bigmodel.cn/api/paas/v4/chat/completions",
			domain.FieldModel:                   "glm-4-flash",
			domain.ProviderFieldKey("prompt"):   "legacy prompt",
		},
	}
	model.Config.Services = []domain.ServiceInstance{service}
	model.Section = SectionServices
	model.beginService(service)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	assertSaveDisabled := func(want bool) {
		t.Helper()
		button, ok := tester.AccessByRole(ui.RoleButton, "保存")
		if !ok || button.Disabled != want {
			t.Fatalf("save button disabled = %t, want %t", button.Disabled, want)
		}
	}
	assertSaveDisabled(true)
	modelField, ok := tester.AccessByRole(ui.RoleTextField, "模型")
	if !ok {
		t.Fatal("model field is missing")
	}
	tester.ClickAt(ui.Point{X: modelField.Bounds.X + modelField.Bounds.W/2, Y: modelField.Bounds.Y + modelField.Bounds.H/2})
	tester.Command("selectAll")
	tester.Type("glm-4")
	assertSaveDisabled(false)
	tester.Command("selectAll")
	tester.Type("glm-4-flash")
	assertSaveDisabled(true)
	tester.Type("-plus")
	if err := tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if got := model.Config.Services[0].Options[domain.FieldModel]; got != "glm-4-flash-plus" {
		t.Fatalf("saved model = %q", got)
	}
	if _, ok := model.Config.Services[0].Options[domain.ProviderFieldKey("endpoint")]; ok {
		t.Fatal("saving should remove the legacy endpoint option")
	}
	if _, ok := model.Config.Services[0].Options[domain.ProviderFieldKey("prompt")]; ok {
		t.Fatal("saving should remove the legacy prompt option")
	}
	if model.ServiceDraft != nil {
		t.Fatal("saving should exit the service editor")
	}
	if _, ok := tester.Find("service-list-pane"); !ok {
		t.Fatal("saving should return to the parent service list view")
	}
}

func TestServiceEditorSavesTheSelectedOCRMode(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	model.Section = SectionServices
	definition, _ := catalog.Definition("volcengine-ocr")
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	editor, ok := tester.Find("service-editor-pane")
	if !ok {
		t.Fatal("service editor pane is missing")
	}
	tester.Scroll(ui.Point{X: editor.X + editor.W/2, Y: editor.Y + editor.H/2}, 0, 400)
	tester.Frame()

	mode, ok := tester.AccessByRole(ui.RolePopUpButton, "识别模式")
	if !ok || mode.Value != "文本块" {
		t.Fatalf("OCR mode = %q, want the localized label for text_block", mode.Value)
	}
	tester.ClickAt(ui.Point{X: mode.Bounds.X + mode.Bounds.W/2, Y: mode.Bounds.Y + mode.Bounds.H/2})
	tester.Key(0, ui.KeyHome)
	tester.Key(0, ui.KeyEnter)
	mode, ok = tester.AccessByRole(ui.RolePopUpButton, "识别模式")
	if !ok || mode.Value != "通用" {
		t.Fatalf("OCR mode = %q, want the localized label for default", mode.Value)
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	savedOCR := model.Config.Services[len(model.Config.Services)-1]
	if mode := savedOCR.Options[domain.FieldMode]; mode != "default" {
		t.Fatalf("saved OCR mode = %q, want default", mode)
	}
}

func TestServiceEditorDropsUndefinedProviderOptions(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	model.Section = SectionServices
	definition, ok := catalog.Definition("volcengine-ocr")
	if !ok {
		t.Fatal("missing Volcengine OCR definition")
	}
	model.beginNewService(definition)
	model.ServiceDraft.Options[domain.ProviderFieldKey("region")] = "cn-north-1"

	if err := model.persistService(); err != nil {
		t.Fatal(err)
	}
	if _, ok := model.Config.Services[0].Options[domain.ProviderFieldKey("region")]; ok {
		t.Fatal("undefined provider option was persisted")
	}
}

func TestServiceValidationButtonReportsSuccess(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("deepl")
	if !ok {
		t.Fatal("missing DeepL definition")
	}
	var token int
	var gotService domain.ServiceInstance
	var gotSecrets domain.CredentialValues
	model.SettingsCommands.ValidateService = func(
		service domain.ServiceInstance,
		secrets domain.CredentialValues,
		startedToken int,
	) {
		gotService = service
		gotSecrets = secrets
		token = startedToken
	}
	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	model.Section = SectionServices
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("验证"); err != nil {
		t.Fatal(err)
	}
	if gotService.ProviderID != domain.ProviderDeepL || gotSecrets[domain.FieldAPIKey] != "secret" {
		t.Fatalf("validation request = %+v, secrets = %#v", gotService, gotSecrets)
	}
	if !model.ServiceValidating {
		t.Fatal("validation should be pending")
	}

	model.FinishServiceValidation(token, nil)
	tester.Frame()
	if model.ServiceValidating || !model.ServiceValidationOK {
		t.Fatal("validation should finish successfully")
	}
	if !tester.HasText("验证通过") {
		t.Fatal("validation success is missing")
	}
}

func TestServiceValidationSuccessDoesNotSaveDraft(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("zhipu")
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	var token int
	saveCount := 0
	model.SettingsCommands.ValidateService = func(
		_ domain.ServiceInstance,
		_ domain.CredentialValues,
		startedToken int,
	) {
		token = startedToken
	}
	model.SettingsCommands.SaveService = func(domain.ServiceInstance, domain.CredentialValues) (settings.Config, error) {
		saveCount++
		return model.Config, nil
	}

	model.beginNewService(definition)
	model.SecretValues[domain.FieldAPIKey] = "secret"
	model.SecretChanged[domain.FieldAPIKey] = true
	model.beginServiceValidation()
	if saveCount != 0 {
		t.Fatal("validation should not save the draft")
	}

	model.FinishServiceValidation(token, nil)
	if saveCount != 0 {
		t.Fatalf("save count = %d, want 0", saveCount)
	}
	if model.ServiceDraft.SecretRef != "" {
		t.Fatalf("validated draft should remain unsaved, secret reference = %q", model.ServiceDraft.SecretRef)
	}
	if !model.ServiceValidationOK {
		t.Fatal("successful validation should remain visible")
	}
}

func TestServiceSelectionDrillsIntoEditorAndReturnsToList(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{ID: "production-deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL Pro", Enabled: true},
		{ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: true},
	}
	model.SetConfig(cfg)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("智谱翻译"); err != nil {
		t.Fatal(err)
	}
	if model.ServiceDraft == nil || model.ServiceDraft.ID != "zhipu" {
		t.Fatalf("selected service = %+v, want Zhipu", model.ServiceDraft)
	}
	if _, ok := tester.Find("service-editor-pane"); !ok {
		t.Fatal("selecting a service should open the service editor")
	}
	if err := tester.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if model.ServiceDraft != nil {
		t.Fatalf("back should close the service editor, got %+v", model.ServiceDraft)
	}
	if _, ok := tester.Find("service-list-pane"); !ok {
		t.Fatal("back should return to the service list")
	}
}

func TestDeletingSelectedServiceClearsSelections(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{
			ID:         "deepl",
			ProviderID: domain.ProviderDeepL,
			Name:       "DeepL",
			Enabled:    true,
			Options:    domain.ServiceOptions{},
		},
		{
			ID:         "volcengine-ocr",
			ProviderID: domain.ProviderVolcengineOCR,
			Name:       "火山 OCR",
			Enabled:    true,
			Options:    domain.ServiceOptions{domain.FieldMode: "text_block"},
		},
	}
	cfg.PreferredTranslationServiceID = "deepl"
	cfg.OCRServiceID = "volcengine-ocr"
	model.SetConfig(cfg)
	model.beginService(cfg.Services[0])

	model.deleteService()

	if model.Config.PreferredTranslationServiceID != "" {
		t.Fatalf("preferred service = %q, want empty", model.Config.PreferredTranslationServiceID)
	}
	if len(model.Config.Services) != 1 || model.Config.Services[0].ID != "volcengine-ocr" ||
		model.Config.OCRServiceID != "volcengine-ocr" {
		t.Fatalf("services after delete = %+v", model.Config.Services)
	}
}

func TestSystemThemeFollowsSystemAppearanceChanges(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Theme = "system"
	model.SetConfig(cfg)

	model.SetSystemDark(false)
	if model.Dark {
		t.Fatal("system theme should switch to light when system appearance is light")
	}
	model.SetSystemDark(true)
	if !model.Dark {
		t.Fatal("system theme should switch to dark when system appearance is dark")
	}

	cfg.Theme = "light"
	model.SetConfig(cfg)
	model.SetSystemDark(true)
	if model.Dark {
		t.Fatal("explicit light theme should ignore system appearance changes")
	}
}

func TestAboutPageShowsUpdatesWithoutCoreCapabilities(t *testing.T) {
	model := NewModel()
	var (
		autoChecks    = true
		autoDownloads = false
		checkedCount  int
	)
	model.SettingsCommands.SetAutomaticChecks = func(on bool) { autoChecks = on }
	relaunchCount := 0
	model.SettingsCommands.SetAutomaticDownloads = func(on bool) { autoDownloads = on }
	model.SettingsCommands.CheckForUpdates = func() { checkedCount++ }
	model.SettingsCommands.RelaunchForUpdate = func() { relaunchCount++ }

	tester := newTimedTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("关于"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(250 * time.Millisecond)

	if tester.HasText("核心能力") {
		t.Fatal("about page should not show core capabilities")
	}
	if tester.HasText("轻量级") {
		t.Fatal("about page should not show the removed legacy tagline")
	}
	if !tester.HasText("一个简洁、安静、且优雅的翻译工具") {
		t.Fatalf("about page should show the tagline in the hero card, texts=%q", tester.Texts())
	}
	if tester.HasText("v0.1.0") {
		t.Fatal("about page should not show the hardcoded version badge")
	}
	if !tester.HasText("当前版本 未知") {
		t.Fatalf("about page without a valid version should show unknown, texts=%q", tester.Texts())
	}

	model.SetAppVersion("0.1.26")
	model.SetUpdateState(UpdateState{
		AutomaticChecks:    true,
		AutomaticDownloads: false,
		LastCheck:          tester.Now().Add(-10 * time.Hour),
	})
	tester.Frame()

	if !tester.HasText("当前版本 0.1.26") {
		t.Fatalf("about page should display the configured version, texts=%q", tester.Texts())
	}
	if !tester.HasText("10 小时前") {
		t.Fatalf("about page should display last check time, texts=%q", tester.Texts())
	}

	for _, label := range []string{"自动检查更新", "自动下载并安装"} {
		toggle, ok := tester.AccessByRole(ui.RoleSwitch, label)
		if !ok {
			t.Fatalf("%q switch is missing", label)
		}
		if toggle.Bounds.W > 32 || toggle.Bounds.H > 18 {
			t.Fatalf("%q switch = %+v, want at most 32x18", label, toggle.Bounds)
		}
		tester.ClickAt(ui.Point{X: toggle.Bounds.X + toggle.Bounds.W/2, Y: toggle.Bounds.Y + toggle.Bounds.H/2})
	}
	if autoChecks || model.UpdateState.AutomaticChecks {
		t.Fatal("clicking automatic checks should disable it")
	}
	if !autoDownloads || !model.UpdateState.AutomaticDownloads {
		t.Fatal("clicking automatic downloads should enable it")
	}

	if err := tester.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	if checkedCount != 1 {
		t.Fatalf("checkForUpdates calls = %d, want 1", checkedCount)
	}

	model.SetUpdateState(UpdateState{
		AutomaticChecks:    false,
		AutomaticDownloads: true,
		LastCheck:          tester.Now(),
		AvailableVersion:   "0.2.0",
	})
	tester.Frame()
	if !tester.HasText("发现新版本 0.2.0") {
		t.Fatalf("about page should show available version, texts=%q", tester.Texts())
	}

	model.SetUpdateState(UpdateState{
		AutomaticChecks:    false,
		AutomaticDownloads: true,
		LastCheck:          tester.Now(),
		AvailableVersion:   "0.2.0",
		Installed:          true,
	})
	tester.Frame()
	if !tester.HasText("新版本 0.2.0 已就绪，重启即可生效") {
		t.Fatalf("about page should show installed update status, texts=%q", tester.Texts())
	}
	if err := tester.Click("重启并更新"); err != nil {
		t.Fatal(err)
	}
	if relaunchCount != 1 {
		t.Fatalf("relaunchForUpdate calls = %d, want 1", relaunchCount)
	}
}

func TestSettingsLanguageOptionSwitchesInterfaceBetweenSystemChineseAndEnglish(t *testing.T) {
	model := NewModel()
	installPreferenceCommand(model)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	langSelect, ok := tester.AccessByRole(ui.RolePopUpButton, "语言")
	if !ok || langSelect.Value != "跟随系统" {
		t.Fatalf("language selector = %+v (ok=%v), want 跟随系统", langSelect, ok)
	}
	themeSelect, ok := tester.AccessByRole(ui.RolePopUpButton, "主题")
	if !ok || langSelect.Bounds.Y <= themeSelect.Bounds.Y {
		t.Fatalf("language row (y=%.1f) should sit inside appearance below theme (y=%.1f)", langSelect.Bounds.Y, themeSelect.Bounds.Y)
	}
	tester.ClickAt(ui.Point{X: langSelect.Bounds.X + langSelect.Bounds.W/2, Y: langSelect.Bounds.Y + langSelect.Bounds.H/2})
	tester.Key(0, ui.KeyEnd)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if model.Config.Language != "en" || model.Locale != "en" {
		t.Fatalf("language/locale = %q/%q, want en/en", model.Config.Language, model.Locale)
	}
	if !tester.HasText("General") || !tester.HasText("Appearance") || !tester.HasText("Language") {
		t.Fatalf("settings page should switch to English, texts=%q", tester.Texts())
	}

	if err := tester.Click("About"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(250 * time.Millisecond)
	if !tester.HasText("Version Unknown") || !tester.HasText("Check for Updates") {
		t.Fatalf("about page should switch to English, texts=%q", tester.Texts())
	}

	// Switch back to Follow System and verify it tracks system locale updates.
	if err := tester.Click("General"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(250 * time.Millisecond)
	langSelect, ok = tester.AccessByRole(ui.RolePopUpButton, "Language")
	if !ok || langSelect.Value != "English" {
		t.Fatalf("English language selector = %+v (ok=%v), want English", langSelect, ok)
	}
	tester.ClickAt(ui.Point{X: langSelect.Bounds.X + langSelect.Bounds.W/2, Y: langSelect.Bounds.Y + langSelect.Bounds.H/2})
	tester.Key(0, ui.KeyHome)
	tester.Key(0, ui.KeyEnter)
	model.SetSystemLocale("zh-Hans")
	tester.Frame()

	if model.Config.Language != "system" || model.Locale != "zh-Hans" {
		t.Fatalf("language/locale = %q/%q, want system/zh-Hans", model.Config.Language, model.Locale)
	}
	if !tester.HasText("通用") || !tester.HasText("语言") {
		t.Fatalf("settings page should follow system Chinese locale, texts=%q", tester.Texts())
	}
}

func TestSettingsGeneralPageFitsWithoutScrollbar(t *testing.T) {
	cases := []struct {
		name           string
		locale         string
		titleBar       ui.TitleBar
		wantPosition   string
		wantSystem     string
		wantLaunchItem string
	}{
		{
			name:           "macos-zh",
			locale:         "zh-Hans",
			titleBar:       ui.TitleBar{Height: 28, Left: 72, Right: 14, Bottom: 28},
			wantPosition:   "翻译窗口位置",
			wantSystem:     "系统",
			wantLaunchItem: "开机自启动",
		},
		{
			name:           "macos-en",
			locale:         "en",
			titleBar:       ui.TitleBar{Height: 28, Left: 72, Right: 14, Bottom: 28},
			wantPosition:   "Translation Window Position",
			wantSystem:     "System",
			wantLaunchItem: "Launch at Login",
		},
		{
			name:           "windows-zh",
			locale:         "zh-Hans",
			titleBar:       ui.TitleBar{Height: 32, Right: 138, Bottom: 32},
			wantPosition:   "翻译窗口位置",
			wantSystem:     "系统",
			wantLaunchItem: "开机自启动",
		},
		{
			name:           "windows-en",
			locale:         "en",
			titleBar:       ui.TitleBar{Height: 32, Right: 138, Bottom: 32},
			wantPosition:   "Translation Window Position",
			wantSystem:     "System",
			wantLaunchItem: "Launch at Login",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := NewModel()
			model.SetSystemLocale(tc.locale)
			tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
			tester.SetTitleBar(tc.titleBar)
			tester.Frame()

			for _, want := range []string{tc.wantPosition, tc.wantSystem, tc.wantLaunchItem} {
				if !tester.HasText(want) {
					t.Fatalf("general page missing %q", want)
				}
			}
			probe := ui.Point{X: SettingsWidth - 80, Y: SettingsHeight / 2}
			if tester.SurfaceScrollsAt(probe, 24) || tester.SurfaceScrollsAt(probe, -24) {
				t.Fatalf("general page should fit without scrolling at %dx%d", SettingsWidth, SettingsHeight)
			}
		})
	}
}

func TestServiceEditorInputsAcceptClickAcrossFullVisualWidth(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition(domain.ProviderOpenAI)
	model.beginNewService(definition)

	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	defer tester.Close()
	tester.Frame()

	apiKey, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok {
		t.Fatal("API Key field is missing")
	}
	shell, ok := tester.Find("secret-field-api_key")
	if !ok {
		t.Fatal("API Key shell is missing")
	}
	eye, ok := tester.Find("显示 API Key")
	if !ok {
		t.Fatal("API Key visibility button is missing")
	}
	wantMinWidth := eye.X - shell.X - 4
	if apiKey.Bounds.W < wantMinWidth {
		t.Fatalf("empty API Key input width = %.1f, want at least %.1f", apiKey.Bounds.W, wantMinWidth)
	}

	tester.ClickAt(ui.Point{X: apiKey.Bounds.X + apiKey.Bounds.W - 12, Y: apiKey.Bounds.Center().Y})
	tester.Type("sk-test")
	if got := model.SecretValues[domain.FieldAPIKey]; got != "sk-test" {
		t.Fatalf("API Key value after clicking right side = %q, want %q", got, "sk-test")
	}

	modelField, ok := tester.AccessByRole(ui.RoleComboBox, "模型")
	if !ok {
		t.Fatal("Model field is missing")
	}
	if modelField.Bounds.W < 200 {
		t.Fatalf("empty model input width = %.1f, want full field width", modelField.Bounds.W)
	}
	tester.ClickAt(ui.Point{X: modelField.Bounds.X + modelField.Bounds.W - 12, Y: modelField.Bounds.Center().Y})
	tester.Type("gpt-5")
	if got := model.ServiceOptions[domain.FieldModel]; got != "gpt-5" {
		t.Fatalf("Model value after clicking right side = %q, want %q", got, "gpt-5")
	}
}

func TestAddServiceButtonClearsMacOSHiddenTitleBarDragRegion(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	defer tester.Close()
	tester.SetTitleBar(ui.TitleBar{Height: 48, Left: 78, Bottom: 32})
	tester.Frame()

	dragRegion, ok := tester.Find("settings-drag-region")
	if !ok {
		t.Fatal("settings drag region is missing")
	}
	addBtn, ok := tester.Find("添加服务")
	if !ok {
		t.Fatal("add service button is missing")
	}
	if dragRegion.Y+dragRegion.H > addBtn.Y {
		t.Fatalf("drag region bottom = %.1f overlaps add button top = %.1f", dragRegion.Y+dragRegion.H, addBtn.Y)
	}
	tester.ClickAt(ui.Point{X: addBtn.Center().X, Y: addBtn.Y + 2})
	if !model.addingService.Peek() {
		t.Fatal("clicking top edge of add service button did not open add dialog")
	}
}

func TestDeleteServiceDialogConfirmsOnEnter(t *testing.T) {
	model := NewModel()
	installServiceCommands(model)
	service := domain.ServiceInstance{
		ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
		Options: domain.ServiceOptions{},
	}
	model.Config.Services = []domain.ServiceInstance{service}
	model.Section = SectionServices
	model.beginService(service)

	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	defer tester.Close()
	tester.Frame()

	if err := tester.Click("删除服务"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("删除「DeepL」？") {
		t.Fatal("delete service confirmation dialog did not open")
	}
	tester.Key(0, ui.KeyEnter)
	if len(model.Config.Services) != 0 {
		t.Fatalf("pressing Enter did not confirm service deletion: services = %+v", model.Config.Services)
	}
	if model.ServiceDraft != nil {
		t.Fatal("service editor should close after confirming deletion")
	}
}

func TestGeneralLaunchAtLoginToggle(t *testing.T) {
	model := NewModel()
	var calls []bool
	var setErr error
	model.SettingsCommands.SetLaunchAtLogin = func(enabled bool) error {
		calls = append(calls, enabled)
		return setErr
	}

	model.setLaunchAtLogin(true)
	if !model.LaunchAtLogin || model.SettingsNotice != "" || !slices.Equal(calls, []bool{true}) {
		t.Fatalf("LaunchAtLogin=%v notice=%q calls=%v", model.LaunchAtLogin, model.SettingsNotice, calls)
	}

	setErr = errors.New("permission denied")
	model.setLaunchAtLogin(false)
	if !model.LaunchAtLogin || model.SettingsNotice == "" {
		t.Fatalf("failed toggle should preserve LaunchAtLogin=true and set notice; got LaunchAtLogin=%v notice=%q", model.LaunchAtLogin, model.SettingsNotice)
	}
}
