package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"syscall"

	"qac/internal/config"
	"qac/internal/ui"
)

func main() {
	opts, err := parseFlags(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		os.Exit(2)
	}

	cfg, err := config.InitConfig()
	if err != nil {
		fmt.Println(err)
		return
	}

	if err := config.CleanConfig(cfg); err != nil {
		fmt.Println(err)
		return
	}

	if err := config.SaveConfig(cfg); err != nil {
		fmt.Println(err)
		return
	}

	opened, err := ui.Run(cfg, opts)
	if err != nil {
		fmt.Println(err)
		return
	}
	if opened {
		closeConsole()
	}
}

func parseFlags(args []string) (ui.Options, error) {
	fs := flag.NewFlagSet("qac", flag.ContinueOnError)
	var opts ui.Options
	fs.BoolVar(&opts.KeepOpen, "k", false, "keep qac open after opening repositories")
	fs.BoolVar(&opts.KeepOpen, "keep", false, "keep qac open after opening repositories")
	fs.BoolVar(&opts.KeepOpen, "keep-open", false, "keep qac open after opening repositories")
	if err := fs.Parse(args); err != nil {
		return ui.Options{}, err
	}
	return opts, nil
}

func closeConsole() {
	ppid := os.Getppid()
	if ppid <= 1 || !isParentShell(ppid) {
		return
	}
	_ = syscall.Kill(ppid, syscall.SIGHUP)
}

func isParentShell(ppid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", ppid))
	if err != nil {
		return false
	}
	return isShellName(strings.TrimSpace(string(data)))
}

func isShellName(name string) bool {
	switch strings.TrimPrefix(name, "-") {
	case "sh", "bash", "zsh", "fish", "dash", "ash", "ksh", "mksh", "csh", "tcsh", "nu", "elvish", "xonsh", "pwsh":
		return true
	}
	return false
}
