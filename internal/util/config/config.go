package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
	"github.com/vlanse/glmr/internal/util/yamlpatch"
	"go.yaml.in/yaml/v4"
)

var ErrInvalidFile = errors.New("invalid config file")

func MakeProvider[ConfigT any](configFilename string) (*Provider[ConfigT], error) {
	pathPriority := []func() (string, error){
		func() (string, error) {
			return os.Getwd()
		},
		func() (string, error) {
			ex, err := os.Executable()
			if err != nil {
				return "", fmt.Errorf("could not get path to executable: %w", err)
			}
			return filepath.Dir(ex), nil
		},
		func() (string, error) {
			curUser, err := user.Current()
			if err != nil {
				return "", fmt.Errorf("error getting current OS user context: %w", err)
			}
			return curUser.HomeDir, nil
		},
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("error creating config watcher: %w", err)
	}

	p := &Provider[ConfigT]{
		watcher: watcher,
	}

	for _, pathGetter := range pathPriority {
		path, err := pathGetter()
		if err != nil {
			continue
		}

		p.path = filepath.Join(path, configFilename)

		if _, err := p.loadConfig(); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue // not in this directory, try the next one
			}
			return nil, fmt.Errorf("error reading config file %s: %w", p.path, err)
		}

		if err := p.watcher.Add(p.path); err != nil {
			return nil, fmt.Errorf("error adding config file to watcher: %w", err)
		}

		p.watchForChanges()
		return p, nil
	}

	return nil, fmt.Errorf(
		"could not find config file %q in the working directory, executable directory or home directory",
		configFilename,
	)
}

type Provider[ConfigT any] struct {
	mx             sync.RWMutex
	watcher        *fsnotify.Watcher
	path           string
	cfg            ConfigT
	changeCallback func(newConfig ConfigT)
}

func (p *Provider[ConfigT]) GetConfig() ConfigT {
	p.mx.RLock()
	defer p.mx.RUnlock()

	return p.cfg
}

func (p *Provider[ConfigT]) SetChangeCallback(callback func(newConfig ConfigT)) {
	p.mx.Lock()
	defer p.mx.Unlock()

	p.changeCallback = callback
}

func (p *Provider[ConfigT]) EffectivePath() string {
	return p.path
}

func (p *Provider[ConfigT]) ApplyChanges(mutateFn func(doc *yaml.Node) error) (ConfigT, error) {
	cfg, changed, err := p.update(mutateFn)
	if err != nil {
		var zero ConfigT
		return zero, err
	}

	if changed {
		p.notify(cfg)
	}
	return cfg, nil
}

func (p *Provider[ConfigT]) update(mutateFn func(*yaml.Node) error) (ConfigT, bool, error) {
	p.mx.Lock()
	defer p.mx.Unlock()

	var zero ConfigT

	data, err := os.ReadFile(p.path)
	if err != nil {
		return zero, false, fmt.Errorf("read config file %s: %w", p.path, err)
	}

	doc, err := yamlpatch.Parse(data)
	if err != nil {
		return zero, false, fmt.Errorf("%w %s: %w", ErrInvalidFile, p.path, err)
	}
	if err = mutateFn(doc); err != nil {
		return zero, false, err
	}

	updatedDoc, err := yamlpatch.Encode(doc)
	if err != nil {
		return zero, false, fmt.Errorf("encode config file %s: %w", p.path, err)
	}

	if bytes.Equal(updatedDoc, data) {
		return p.cfg, false, nil
	}

	cfg, err := decodeConfig[ConfigT](updatedDoc)
	if err != nil {
		return zero, false, fmt.Errorf("%w %s: %w", ErrInvalidFile, p.path, err)
	}
	if err = os.WriteFile(p.path, updatedDoc, 0o600); err != nil {
		return zero, false, fmt.Errorf("write config file %s: %w", p.path, err)
	}

	p.cfg = cfg
	return cfg, true, nil
}

func (p *Provider[ConfigT]) loadConfig() (ConfigT, error) {
	p.mx.Lock()
	defer p.mx.Unlock()

	var zero ConfigT

	data, err := os.ReadFile(p.path)
	if err != nil {
		return zero, err
	}

	cfg, err := decodeConfig[ConfigT](data)
	if err != nil {
		return zero, err
	}

	p.cfg = cfg
	return cfg, nil
}

func (p *Provider[ConfigT]) notify(cfg ConfigT) {
	p.mx.RLock()
	callback := p.changeCallback
	p.mx.RUnlock()

	if callback != nil {
		callback(cfg)
	}
}

func (p *Provider[ConfigT]) watchForChanges() {
	go func() {
		for {
			select {
			case event, ok := <-p.watcher.Events:
				if !ok {
					return
				}

				if event.Has(fsnotify.Write) {
					if cfg, err := p.loadConfig(); err == nil {
						p.notify(cfg)
					}
				}
			case _, ok := <-p.watcher.Errors:
				if !ok {
					return
				}
			}
		}
	}()
}

func decodeConfig[ConfigT any](data []byte) (ConfigT, error) {
	var cfg ConfigT
	err := yaml.Load(data, &cfg)
	return cfg, err
}
