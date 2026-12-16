package main

import "github.com/wailsapp/wails/v3/pkg/application"

type GreetService struct {
	app *application.App
}

func (g *GreetService) Greet(name string) string {

	g.app.Logger.Info("Processing data", "length", len(name))
	return "Hello " + name + "!"
}
