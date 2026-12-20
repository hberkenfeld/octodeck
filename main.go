// OctoDeck – FT8/FT4 client for FlexRadio.
//
// Copyright (C) 2026 Holger Berkenfeld, DF1QR
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"embed"
	"errors"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hberkenfeld/octodeck/internal/app"
	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// The built frontend (frontend/dist) is embedded into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Typed events: the binding generator creates TS types for these.
	application.RegisterEvent[app.RadioState](app.EventRadioState)
	application.RegisterEvent[string](app.EventRadioStatus)
	application.RegisterEvent[decoder.Decode](app.EventDecode)
	application.RegisterEvent[app.SliceInfo](app.EventSliceUpdate)
	application.RegisterEvent[app.TXState](app.EventTXState)
	application.RegisterEvent[app.QSOLogEntry](app.EventQSOLogged)
	application.RegisterEvent[app.TXSent](app.EventTXSent)
	application.RegisterEvent[app.Occupancy](app.EventOccupancy)
	application.RegisterEvent[app.WorkedState](app.EventWorkedState)
	application.RegisterEvent[app.HuntState](app.EventHuntState)
}

func main() {
	// --profile NAME: own settings, log and caches, e.g. for a second
	// radio (one window per profile).
	profile, err := config.ProfileArg(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	cfgPath, err := config.ProfilePath(profile)
	if err != nil {
		log.Fatal(err)
	}
	// One window per profile: a second window of the same profile only
	// offers switching to another profile.
	busy := false
	if release, err := config.LockProfile(profile); err == nil {
		defer release()
	} else if errors.Is(err, config.ErrProfileInUse) {
		busy = true
	} else {
		log.Printf("profile lock: %v", err)
	}
	svc, err := app.New(cfgPath, nil)
	if err != nil {
		log.Fatal(err)
	}
	app.SetProfile(svc, profile, busy)
	title := app.WindowTitle(svc.ProfileLabel())

	wapp := application.New(application.Options{
		Name:        "OctoDeck",
		Description: "FT8/FT4 client for FlexRadio",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.SetEmitter(svc, func(name string, data any) {
		wapp.Event.Emit(name, data)
	})
	app.SetFileDialogs(svc, wailsDialogs{wapp})
	app.SetQuit(svc, wapp.Quit)
	if !busy {
		app.StartCtyUpdate(svc)
		app.StartLoTWUpdate(svc)
		app.StartPSKReporter(svc)
		app.StartDXpedSpots(svc)
		app.StartWorkedSync(svc)
		app.StartPeers(svc)
		app.StartWWA(svc)
		app.StartDXpedUpdate(svc)
	}

	win := wapp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            title,
		Width:            1280,
		Height:           800,
		BackgroundColour: application.NewRGB(15, 17, 23),
		URL:              "/",
	})
	app.SetTitleFunc(svc, func(t string) { win.SetTitle(t) })

	err = wapp.Run()
	app.Close(svc)
	if err != nil {
		log.Fatal(err)
	}
}

// wailsDialogs are the native open/save dialogs for the ADIF import and
// export (empty path = cancelled).
type wailsDialogs struct{ app *application.App }

func (d wailsDialogs) OpenFile(title string) (string, error) {
	return d.app.Dialog.OpenFile().
		SetTitle(title).
		AddFilter("ADIF", "*.adi;*.adif;*.ADI;*.ADIF").
		AddFilter("*.*", "*.*").
		PromptForSingleSelection()
}

func (d wailsDialogs) SaveFile(title, filename string) (string, error) {
	dlg := d.app.Dialog.SaveFile().SetFilename(filename)
	if strings.HasSuffix(filename, ".log") {
		dlg = dlg.AddFilter("Cabrillo", "*.log;*.cbr")
	} else {
		dlg = dlg.AddFilter("ADIF", "*.adi")
	}
	return dlg.PromptForSingleSelection()
}
