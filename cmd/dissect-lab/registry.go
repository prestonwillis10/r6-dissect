package main

import (
	"sort"
	"strings"
)

// commands maps a command name to its implementation. Each command file registers its commands
// from init(); main.go holds no command list.
var commands = map[string]func(*lab, []string) error{}

// register adds a command. It panics when the name is already taken, so a duplicate fails at start-up.
func register(name string, fn func(*lab, []string) error) {
	if _, dup := commands[name]; dup {
		panic("dissect-lab: command " + name + " registered twice")
	}
	commands[name] = fn
}

// commandNames returns the registered command names, sorted.
func commandNames() []string {
	out := make([]string, 0, len(commands))
	for name := range commands {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// commandList is the sorted command names for the usage and unknown-command messages.
func commandList() string { return strings.Join(commandNames(), ", ") }
