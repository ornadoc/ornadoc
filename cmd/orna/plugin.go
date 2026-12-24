package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/plugins"
)

// loadPlugins registers the installed plugins' blocks and themes.
func loadPlugins() error {
	dir, err := plugins.Dir()
	if err != nil {
		return err
	}
	return plugins.Load(dir)
}

// addPlugin installs the plugin at src, and removes it again if it cannot be
// used, such as when it clashes with a built-in: it would make every later command fail.
func addPlugin(src, dir string) (*plugins.Plugin, error) {
	if err := plugins.Load(dir); err != nil {
		return nil, err
	}
	p, err := plugins.Add(src, dir)
	if err != nil {
		return nil, err
	}
	if err := p.Register(); err != nil {
		return nil, errors.Join(fmt.Errorf("%w (not installed)", err), plugins.Remove(p.Name, dir))
	}
	return p, nil
}

// tryPlugins loads the plugins once, right after updating name, so a clash with
// a built-in or another plugin shows up now, not at the next build.
func tryPlugins(name string) error {
	if err := loadPlugins(); err != nil {
		return fmt.Errorf("%w (run: orna plugin remove %s)", err, name)
	}
	return nil
}

// afterBuild runs the plugins' after-build commands on a built website.
func afterBuild(site, out string) error {
	dir, err := plugins.Dir()
	if err != nil {
		return err
	}
	return plugins.AfterBuild(dir, site, out, os.Stderr)
}

// pluginCmd runs `orna plugin list|add|update|remove`.
func pluginCmd(args []string, out io.Writer) error {
	dir, err := plugins.Dir()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "list":
		ps, err := plugins.List(dir)
		if err != nil {
			return err
		}
		if len(ps) == 0 {
			fmt.Fprintln(out, "no plugins installed in", dir)
		}
		for _, p := range ps {
			fmt.Fprintln(out, strings.TrimSpace(p.Name+" "+p.Version+"\t"+p.Description))
			if adds := summary(p); adds != "" {
				fmt.Fprintln(out, "  "+adds)
			}
			if p.Source != "" {
				fmt.Fprintln(out, "  from: "+p.Source)
			}
		}
		return nil
	case len(args) == 2 && args[0] == "add":
		p, err := addPlugin(args[1], dir)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "installed %s in %s\n", p.Name, p.Dir)
		return nil
	case len(args) == 2 && args[0] == "update":
		old, p, err := plugins.Update(args[1], dir)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "updated %s %s -> %s\n", p.Name, cmp.Or(old.Version, "?"), cmp.Or(p.Version, "?"))
		return tryPlugins(p.Name)
	case len(args) == 2 && args[0] == "remove":
		if err := plugins.Remove(args[1], dir); err != nil {
			return err
		}
		fmt.Fprintln(out, "removed", args[1])
		return nil
	}
	return fmt.Errorf("usage: orna plugin list | add <folder|git-url> | update <name|folder|git-url> | remove <name>")
}

// summary is what the plugin adds, e.g. "blocks: note, quote  themes: forest".
func summary(p *plugins.Plugin) string {
	var parts []string
	for _, kind := range []struct {
		label string
		names []string
	}{{"blocks", keys(p.Blocks)}, {"fences", keys(p.Fences)}, {"inlines", keys(p.Inlines)}, {"themes", keys(p.Themes)}} {
		if len(kind.names) > 0 {
			parts = append(parts, kind.label+": "+strings.Join(kind.names, ", "))
		}
	}
	if len(p.Head) > 0 {
		parts = append(parts, "head: "+strings.Join(p.Head, " "))
	}
	if len(p.AfterBuild) > 0 {
		parts = append(parts, "after-build: "+strings.Join(p.AfterBuild, " "))
	}
	return strings.Join(parts, "  ")
}

func keys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}
