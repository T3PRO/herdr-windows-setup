package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"herdrwin/internal/app"
	"herdrwin/internal/payload"
	"herdrwin/internal/winos"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	c := app.NewCtx()
	if payload.Embedded {
		return runSetup(c, args)
	}
	return runTools(c, args)
}

func isCLI(cmd string) bool {
	switch cmd {
	case "list", "set", "tune", "show", "apply", "reset", "status", "version", "--version", "-V", "help", "-h", "--help", "/?":
		return true
	}
	return false
}

func fatal(msg string) int {
	winos.ShowError("Herdr", msg)
	fmt.Fprintln(os.Stderr, msg)
	return 1
}

func runTools(c *app.Ctx, args []string) int {
	cmd := "launch"
	if len(args) > 0 {
		cmd = args[0]
	}
	if cmd == "theme" {
		args = args[1:]
		if len(args) == 0 {
			cmd = "appearance"
		} else {
			cmd = args[0]
		}
	}
	switch {
	case cmd == "launch":
		msgs, err := c.Launch()
		for _, m := range msgs {
			fmt.Fprintln(os.Stderr, m)
		}
		if err != nil {
			return fatal(err.Error())
		}
		return 0
	case cmd == "appearance":
		if err := app.NewServer(c, "appearance", nil).Run(); err != nil {
			return fatal("The appearance window could not start: " + err.Error())
		}
		return 0
	case cmd == "uninstall":
		if !winos.Confirm("Herdr setup", "Remove the Herdr shortcuts, fonts, terminal profile and tools?\n\nHerdr itself and your Herdr config stay on this PC.") {
			return 0
		}
		var sb strings.Builder
		_ = c.Uninstall(func(s string) { sb.WriteString(s + "\n") })
		winos.ShowInfo("Herdr setup", sb.String())
		return 0
	case isCLI(cmd):
		winos.AttachParentConsole()
		return app.RunCLI(c, args, os.Stdout)
	}
	winos.AttachParentConsole()
	fmt.Fprint(os.Stdout, app.CLIUsage)
	return 2
}

func runSetup(c *app.Ctx, args []string) int {
	silent, uninstall := false, false
	opts := c.DefaultOptions()
	for _, a := range args {
		switch strings.ToLower(a) {
		case "/s", "-s", "--silent", "/silent":
			silent = true
		case "/uninstall", "--uninstall", "uninstall":
			uninstall, silent = true, true
		case "/nofonts", "--no-fonts":
			opts.Fonts = false
		case "/nolook", "--no-look":
			opts.Look = false
		case "/noherdr", "--no-herdr":
			opts.Herdr = false
		case "/noagents", "--no-agents":
			opts.Integrations = []string{}
		case "/nostartmenu":
			opts.StartMenu = false
		case "/desktop", "--desktop":
			opts.Desktop = true
		case "/nowt", "--no-wt":
			opts.InstallWT = false
		case "/?", "-h", "--help", "/help":
			winos.AttachParentConsole()
			fmt.Println(setupUsage)
			return 0
		}
	}
	if uninstall {
		winos.AttachParentConsole()
		_ = c.Uninstall(func(s string) { fmt.Println(s) })
		return 0
	}
	if silent {
		winos.AttachParentConsole()
		in := &app.Installer{C: c, Src: payload.FS(), Log: func(s string) { fmt.Println(s) }}
		if err := in.Run(opts); err != nil {
			fmt.Fprintln(os.Stderr, "FAILED:", err)
			return 1
		}
		return 0
	}
	if err := app.NewServer(c, "installer", payload.FS()).Run(); err != nil {
		return fatal("The setup window could not start: " + err.Error() + "\n\nRun HerdrSetup.exe /S for a silent install.")
	}
	return 0
}

var _ io.Writer = os.Stdout

const setupUsage = `HerdrSetup.exe        open the setup window
HerdrSetup.exe /S     silent install with the default options
  /nofonts /nolook /noherdr /noagents /nostartmenu /desktop /nowt   change what /S does
HerdrSetup.exe /uninstall   remove shortcuts, fonts, terminal profile and tools`
