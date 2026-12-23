package editor

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	projectPathPlaceholder = "{project_path}"
)

type basic struct {
	param map[string]string
}

func newBasic(settings Integration) integration {
	return basic{param: settings.Param}
}

func (b basic) openMR(_ context.Context, project Project, _ int64) error {
	cmdLine := b.param[ParamCmd]
	if len(cmdLine) == 0 {
		return errors.New("editor command line not configured")
	}

	parts := splitCmdLine(cmdLine)
	var cmd string
	var args []string
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if i == 0 {
			cmd = part
			continue
		}
		if part == projectPathPlaceholder {
			path, err := absolutePath(project.Path)
			if err != nil {
				return err
			}
			part = path
		}
		args = append(args, part)
	}

	c := exec.Command(cmd, args...)
	if err := c.Start(); err != nil {
		return fmt.Errorf("start editor on project: %w", err)
	}

	// wait editor process without blocking the request handler:
	// GUI editors stay alive for as long as the IDE is open
	go func() {
		if err := c.Wait(); err != nil {
			log.Printf("editor %q exited with error: %v", cmd, err)
		}
	}()

	return nil
}

func (basic) status(context.Context) error {
	return nil
}

func absolutePath(path string) (string, error) {
	if strings.HasPrefix(path, "~") {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve the home directory in project path %q: %w", path, err)
		}
		path = strings.Replace(path, "~", homeDir, 1)
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("make project path %q absolute: %w", path, err)
	}
	return abs, nil
}

func splitCmdLine(line string) []string {
	var (
		parts  []string
		cur    strings.Builder
		quote  rune
		quoted bool
	)

	flush := func() {
		if cur.Len() > 0 || quoted {
			parts = append(parts, cur.String())
			cur.Reset()
			quoted = false
		}
	}

	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			quoted = true
		case unicode.IsSpace(r):
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()

	return parts
}
