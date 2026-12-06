package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"github.com/MateusBueno2034/LogAnalyzer/assets"
	"github.com/MateusBueno2034/LogAnalyzer/internal/ui"
	"os"
)

func main() {
	a := app.NewWithID("com.mateusbueno.loganalyzer")
	a.SetIcon(fyne.NewStaticResource("loganalyzer.png", assets.Icon))
	ui.New(a, os.Args[1:]).ShowAndRun()
}
