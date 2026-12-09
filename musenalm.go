package main

import (
	"log"

	"github.com/Theodor-Springmann-Stiftung/musenalm/app"
	localcmd "github.com/Theodor-Springmann-Stiftung/musenalm/cmd"
	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers"
	_ "github.com/Theodor-Springmann-Stiftung/musenalm/migrations"
	_ "github.com/Theodor-Springmann-Stiftung/musenalm/controllers"
	"ganigeorgiev.com/pocketbase/pocketbase/plugins/migratecmd"
)

const (
	DEV_CONFIG     = "config.dev.json"
	DEFAULT_CONFIG = "config.json"
)

func main() {
	cfg := app.NewConfigProvider([]string{DEFAULT_CONFIG}, []string{DEV_CONFIG})
	if err := cfg.Read(); err != nil {
		helpers.Assert(err, "Error reading config")
	}

	app := app.New(*cfg.Config)

	migratecmd.MustRegister(app.PB, app.PB.RootCmd, migratecmd.Config{
		Automigrate:  false,
		TemplateLang: migratecmd.TemplateLangGo,
	})
	localcmd.RegisterResetKeepAuthCommand(app)

	if err := app.Serve(); err != nil {
		log.Fatal(err)
	}
}
