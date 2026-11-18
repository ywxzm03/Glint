package main

import (
	"bytes"
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"glint/internal/domain"
	"glint/internal/preview"
	"glint/internal/settings"
	"glint/internal/workflow"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type appWindow struct {
	model     *preview.Model
	settings  *mygo.Window
	translate *mygo.Window
	tray      *mygo.Tray
	runtime   *runtimeServices
	workflow  *workflow.Coordinator
	store     *settings.Store

	configMu sync.RWMutex
	config   settings.Config

	shortcutChords []string
}

func main() {
	renderDir := flag.String("render-preview", "", "write static preview images to this directory")
	flag.Parse()
	if *renderDir != "" {
		if err := writePreviews(*renderDir); err != nil {
			log.Fatal(err)
		}
		return
	}

	a := &appWindow{model: preview.NewModel()}
	mygo.App.SetName("Glint")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(a.ready)
	mygo.App.OnActivate(func(bool) { a.showSettings() })
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		if a.workflow != nil {
			a.workflow.Close()
		}
		for _, chord := range a.shortcutChords {
			mygo.GlobalShortcut.Unregister(chord)
		}
		if a.runtime != nil && a.runtime.Close != nil {
			a.runtime.Close()
		}
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *appWindow) ready() {
	a.loadSettings()
	runtimeServices, err := newRuntime(a.currentConfig)
	if err != nil {
		log.Printf("platform runtime: %v", err)
	} else {
		a.runtime = runtimeServices
		if runtimeServices.Start != nil {
			runtimeServices.Start()
		}
		a.workflow = workflow.New(workflow.Config{
			Options:     runtimeServices.Options,
			Selection:   runtimeServices.Selection,
			Capture:     runtimeServices.Capture,
			Translators: runtimeServices.Translators,
			Detector:    runtimeServices.Detector,
			Output:      runtimeServices.Output,
			Emit:        a.handleWorkflowEvent,
		})
	}
	a.model.OnSubmit = a.submitInput
	cfg := a.currentConfig()
	a.model.Dark = cfg.Theme != "light"
	a.model.KeepParagraph = cfg.KeepTranslationParagraphs

	a.settings = mygo.NewWindow(mygo.WindowOptions{
		Title:                "Glint",
		Width:                preview.SettingsWidth,
		Height:               preview.SettingsHeight,
		UseContentSize:       true,
		MinWidth:             620,
		MinHeight:            440,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 16},
		BackgroundColor:      "#131416",
		Content: ui.View(func(c *ui.Context) {
			if c.Shortcut(ui.Cmd, ui.KeyComma) {
				a.showSettings()
			}
			a.model.SettingsView(c)
		}),
	})
	a.settings.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.settings.Hide()
	})

	a.translate = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Glint",
		Width:             preview.TranslationWidth,
		Height:            preview.TranslationHeight,
		UseContentSize:    true,
		Hidden:            true,
		Frameless:         true,
		Panel:             true,
		CornerRadius:      14,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		AlwaysOnTop:       true,
		BackgroundColor:   "#131416",
		Content: ui.View(func(c *ui.Context) {
			if c.Shortcut(ui.Cmd, ui.KeyComma) {
				a.translate.Hide()
				a.showSettings()
			}
			if c.Shortcut(0, ui.KeyEscape) {
				if a.workflow != nil {
					a.workflow.Cancel()
				}
				a.translate.Hide()
			}
			a.model.TranslationView(c)
		}),
	})
	a.translate.OnBlur(func() {
		if !a.model.Pinned {
			a.translate.Hide()
		}
	})
	a.translate.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.translate.Hide()
	})
	a.installMenu()
	a.installTray()
	a.registerShortcuts()

	if os.Getenv("GLINT_PREVIEW") == "translation" {
		a.model.ShowTranslationDemo()
		a.showTranslation()
		return
	}
	a.showSettings()
}

func (a *appWindow) installMenu() {
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Glint", Submenu: []*mygo.MenuItem{
			{Label: "设置…", Accelerator: "Cmd+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
			{Label: "输入翻译", Accelerator: "Alt+A", Click: func(*mygo.MenuItem, *mygo.Window) { a.openInputTranslation() }},
			{Label: "划词翻译", Accelerator: "Alt+D", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSelectionTranslation() }},
			{Label: "截图翻译", Accelerator: "Alt+S", Click: func(*mygo.MenuItem, *mygo.Window) { a.openScreenshotTranslation() }},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (a *appWindow) installTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "glint",
		Icon:           trayIcon(),
		IconIsTemplate: true,
		ToolTip:        "Glint",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
			{Label: "输入翻译", Accelerator: "Alt+A", Click: func(*mygo.MenuItem, *mygo.Window) { a.openInputTranslation() }},
			{Label: "划词翻译", Accelerator: "Alt+D", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSelectionTranslation() }},
			{Label: "截图翻译", Accelerator: "Alt+S", Click: func(*mygo.MenuItem, *mygo.Window) { a.openScreenshotTranslation() }},
			{Label: "截图 OCR", Click: func(*mygo.MenuItem, *mygo.Window) { a.openScreenshotOCR() }},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}),
	})
	if err != nil {
		log.Printf("tray: %v", err)
		return
	}
	a.tray = tray
}

func (a *appWindow) registerShortcuts() {
	if a.workflow == nil {
		return
	}
	cfg := a.currentConfig()
	shortcuts := []struct {
		key   string
		label string
		open  func()
	}{
		{cfg.Hotkeys.Selection, "划词翻译", a.openSelectionTranslation},
		{cfg.Hotkeys.Screenshot, "截图翻译", a.openScreenshotTranslation},
		{cfg.Hotkeys.Input, "输入翻译", a.openInputTranslation},
		{cfg.Hotkeys.OCR, "截图 OCR", a.openScreenshotOCR},
	}
	for _, shortcut := range shortcuts {
		if shortcut.key == "" {
			continue
		}
		shortcut := shortcut
		if err := mygo.GlobalShortcut.Register(shortcut.key, shortcut.open); err != nil {
			log.Printf("%s shortcut (%s): %v", shortcut.label, shortcut.key, err)
			continue
		}
		a.shortcutChords = append(a.shortcutChords, shortcut.key)
	}
}

func (a *appWindow) showSettings() {
	if a.settings == nil {
		return
	}
	if a.translate != nil {
		a.translate.Hide()
	}
	a.settings.Show()
}

func (a *appWindow) showTranslation() {
	if a.translate == nil {
		return
	}
	if a.settings != nil {
		a.settings.Hide()
	}
	a.translate.Center()
	a.translate.Show()
}

func (a *appWindow) openInputTranslation() {
	a.model.Draft = ""
	a.model.ShowDemo = false
	a.model.Task = nil
	a.showTranslation()
	a.begin(domain.Intent{Action: domain.InputTranslate})
}

func (a *appWindow) openSelectionTranslation() {
	if a.workflow == nil || a.runtime == nil {
		return
	}
	target := strconv.FormatInt(int64(a.runtimeFrontmostPID()), 10)
	a.settings.Hide()
	a.translate.Hide()
	a.model.ShowDemo = false
	a.model.Task = nil
	a.workflow.Begin(workflow.BeginCommand{
		Intent:          domain.Intent{Action: domain.SelectionTranslate},
		SelectionTarget: target,
	})
}

func (a *appWindow) openScreenshotTranslation() {
	a.startScreenshot(domain.ScreenshotTranslate)
}

func (a *appWindow) openScreenshotOCR() {
	a.startScreenshot(domain.ScreenshotOCR)
}

func (a *appWindow) startScreenshot(action domain.Action) {
	if a.workflow == nil {
		return
	}
	a.settings.Hide()
	a.translate.Hide()
	a.model.ShowDemo = false
	a.model.Task = nil
	a.begin(domain.Intent{Action: action})
}

func (a *appWindow) begin(intent domain.Intent, commands ...workflow.BeginCommand) {
	if a.workflow == nil {
		return
	}
	command := workflow.BeginCommand{Intent: intent}
	if len(commands) > 0 {
		command = commands[0]
	}
	a.workflow.Begin(command)
}

func (a *appWindow) submitInput(text string) {
	a.model.ShowDemo = false
	a.model.Task = nil
	a.begin(domain.Intent{Action: domain.InputTranslate, Text: text})
}

func (a *appWindow) handleWorkflowEvent(event domain.Event) {
	if a.workflow == nil {
		return
	}
	if event.Kind == "delta" || event.Kind == "service_done" || event.Kind == "phase" {
		snapshot := a.workflow.Snapshot()
		if snapshot != nil {
			a.translate.Update(func() {
				a.model.Task = snapshot
				if event.Kind == "phase" && event.Phase == "translate" &&
					snapshot.Action != domain.InputTranslate {
					a.model.Draft = snapshot.SourceText
				}
			})
		}
		if event.Kind == "phase" && event.Phase == "translate" {
			a.showTranslation()
		}
		return
	}
	if event.Kind != "task_done" || event.Task == nil {
		return
	}
	task := event.Task
	a.translate.Update(func() {
		a.model.Task = task
		if task.Action != domain.InputTranslate && task.SourceText != "" {
			a.model.Draft = task.SourceText
		}
	})
	if task.Action != domain.ScreenshotOCR {
		a.showTranslation()
	}
}

func (a *appWindow) runtimeFrontmostPID() int32 {
	if d, ok := a.runtime.Selection.(interface{ FrontmostPID() int32 }); ok {
		return d.FrontmostPID()
	}
	return 0
}

func (a *appWindow) loadSettings() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Printf("settings directory: %v", err)
		a.setConfig(settings.DefaultConfig())
		return
	}
	store, err := settings.OpenStore(filepath.Join(dir, "Glint", "profiles", "default"))
	if err != nil {
		log.Printf("open settings: %v", err)
		a.setConfig(settings.DefaultConfig())
		return
	}
	cfg, err := store.Load()
	if err != nil {
		log.Printf("load settings: %v", err)
		cfg = settings.DefaultConfig()
	}
	a.store = store
	a.setConfig(cfg)
}

func (a *appWindow) currentConfig() settings.Config {
	a.configMu.RLock()
	defer a.configMu.RUnlock()
	return a.config
}

func (a *appWindow) setConfig(cfg settings.Config) {
	a.configMu.Lock()
	a.config = cfg
	a.configMu.Unlock()
}

func writePreviews(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	model := preview.NewModel()
	if err := writePNG(filepath.Join(dir, "settings.png"), model.RenderScaled(preview.ModeSettings, 2)); err != nil {
		return err
	}
	model.Section = preview.SectionServices
	if err := writePNG(filepath.Join(dir, "services.png"), model.RenderScaled(preview.ModeSettings, 2)); err != nil {
		return err
	}
	model.Section = preview.SectionAbout
	if err := writePNG(filepath.Join(dir, "about.png"), model.RenderScaled(preview.ModeSettings, 2)); err != nil {
		return err
	}
	model.ShowTranslationDemo()
	return writePNG(filepath.Join(dir, "translation.png"), model.RenderScaled(preview.ModeTranslation, 2))
}

func writePNG(path string, img image.Image) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}

func trayIcon() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{A: 255}
	line := func(points ...[2]int) {
		for i := 1; i < len(points); i++ {
			drawLine(img, points[i-1], points[i], 2.4, ink)
		}
	}
	line([2]int{3, 27}, [2]int{12, 5}, [2]int{20, 18}, [2]int{27, 8}, [2]int{30, 27})
	line([2]int{20, 18}, [2]int{18, 23}, [2]int{16, 20})

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil
	}
	return out.Bytes()
}

func drawLine(img *image.NRGBA, from, to [2]int, width float32, ink color.NRGBA) {
	dx, dy := to[0]-from[0], to[1]-from[1]
	steps := max(abs(dx), abs(dy)) * 3
	if steps == 0 {
		steps = 1
	}
	radius := int(width)
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		x := int(float32(from[0]) + float32(dx)*t)
		y := int(float32(from[1]) + float32(dy)*t)
		for py := y - radius; py <= y+radius; py++ {
			for px := x - radius; px <= x+radius; px++ {
				if image.Pt(px, py).In(img.Bounds()) {
					img.SetNRGBA(px, py, ink)
				}
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
