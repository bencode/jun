package app

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bencode/jun/internal/config"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/tool"
)

// storedLoop is a loop as loops.json keeps it across Jun's runs.
type storedLoop struct {
	Every   string `json:"every"`
	Command string `json:"command"`
	Project string `json:"project"`
	Dir     string `json:"dir"`
}

func loopsPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "loops.json")
}

func loadLoops(path string) ([]storedLoop, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []storedLoop
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&list); err != nil {
		return nil, fmt.Errorf("decode %q: %w", path, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode %q: more than one JSON document", path)
	}
	return list, nil
}

// saveLoops replaces loops.json whole with the running loops and any kept
// entries whose project was missing at startup.
func (a *app) saveLoops() error {
	if a.loopsPath == "" {
		return nil
	}
	list := make([]storedLoop, 0, len(a.loops)+len(a.keptLoops))
	for _, id := range slices.Sorted(maps.Keys(a.loops)) {
		l := a.loops[id]
		list = append(list, storedLoop{
			Every:   everyLabel(l.every),
			Command: l.command,
			Project: l.project,
			Dir:     l.dir,
		})
	}
	list = append(list, a.keptLoops...)

	var buf bytes.Buffer
	if len(list) == 0 {
		buf.WriteString("[]\n")
	} else {
		buf.WriteString("[")
		for i, item := range list {
			line, err := json.Marshal(item)
			if err != nil {
				return err
			}
			if i > 0 {
				buf.WriteString(",")
			}
			buf.WriteString("\n  ")
			buf.Write(line)
		}
		buf.WriteString("\n]\n")
	}
	return config.WriteFile(a.loopsPath, buf.Bytes())
}

// restoreLoops reads loops.json beside the configuration and starts each
// saved loop in its project and directory. Entries whose project is missing
// are reported and kept in the file untouched.
func (a *app) restoreLoops(configPath string) {
	path := loopsPath(configPath)
	list, err := loadLoops(path)
	if err != nil {
		a.report(fmt.Errorf("%s: %w", a.text("Loops could not be loaded; they are not kept for this session",
			"loop 无法加载；本次运行不保存 loop"), err))
		return
	}
	a.loopsPath = path
	a.keptLoops = nil
	var errs []error
	for _, entry := range list {
		if strings.TrimSpace(entry.Command) == "" {
			errs = append(errs, fmt.Errorf("saved loop in %q has no command", entry.Project))
			a.keptLoops = append(a.keptLoops, entry)
			continue
		}
		every, err := time.ParseDuration(entry.Every)
		if err == nil {
			err = tool.CheckEvery(every)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("saved loop %q: %w", entry.Command, err))
			a.keptLoops = append(a.keptLoops, entry)
			continue
		}
		i := slices.IndexFunc(a.state.Projects, func(p *layout.Project) bool { return strings.EqualFold(p.Name, entry.Project) })
		if i < 0 {
			errs = append(errs, fmt.Errorf("loop for missing project %q not started: %s", entry.Project, entry.Command))
			a.keptLoops = append(a.keptLoops, entry)
			continue
		}
		p := a.state.Projects[i]
		if _, err := a.startLoop(p.Name, cmp.Or(entry.Dir, p.CWD), every, entry.Command); err != nil {
			errs = append(errs, fmt.Errorf("restore loop %q in %s: %w", entry.Command, p.Name, err))
			a.keptLoops = append(a.keptLoops, entry)
		}
	}
	a.report(errors.Join(errs...))
}
