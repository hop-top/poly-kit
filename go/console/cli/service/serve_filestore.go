package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/svcconfig"
	"hop.top/kit/go/core/xdg"
	"hop.top/kit/go/storage/kv"
)

// fileStoreBackends are the kv backends a served credential store (API
// keys, sessions) may use from configuration: file backends, whose Path is
// the only setting. sqlite is shared by every process that opens the file;
// badger holds an exclusive lock, so a tool that must run beside the
// service (`token key`) runs while the service is stopped.
var fileStoreBackends = []string{"sqlite", "badger"}

// fileStoreSpec says which served credential a file store holds.
type fileStoreSpec struct {
	// block is the services.<svc> block that configures it
	// ("auth.apikey"); its keys are backend and path.
	block string
	// file is the default file name under <data dir>/<tool>.
	file string
	// what names the credential in messages ("API keys").
	what string
	// codeBackend and codePath are the code default, which the block
	// overrides key by key.
	codeBackend, codePath string
}

// fileStoreConfig resolves the kv store of one served credential:
// services.<svc>.<block>, then services.all, then the code default, then
// the kit default (sqlite at <data dir>/<tool>/<file>). It opens nothing.
func (t tlsResolver) fileStoreConfig(r *cli.Root, sp fileStoreSpec) (kv.Config, error) {
	cfg := kv.Config{Backend: DefaultAPIKeyBackend}
	if sp.codeBackend != "" {
		cfg.Backend = sp.codeBackend
	}
	cfg.Path = sp.codePath
	backendKey := svcconfig.Key(t.svc, sp.block, "backend")
	if b, k := t.str(sp.block, "backend"); b != "" {
		cfg.Backend, backendKey = b, k
	}
	if p, _ := t.str(sp.block, "path"); p != "" {
		cfg.Path = p
	}
	if !slices.Contains(fileStoreBackends, cfg.Backend) {
		return cfg, fmt.Errorf("%s: %q cannot hold %s; use %s", backendKey, cfg.Backend, sp.what,
			strings.Join(fileStoreBackends, " or "))
	}
	if !slices.Contains(kv.Backends(), cfg.Backend) {
		return cfg, fmt.Errorf("%s: kv backend %q is not registered; import hop.top/kit/go/storage/kv/%s",
			backendKey, cfg.Backend, cfg.Backend)
	}
	if cfg.Path == "" {
		tool := "kit"
		if r != nil && r.Config.Name != "" {
			tool = r.Config.Name
		}
		dir, err := xdg.DataDir(tool)
		if err != nil {
			return cfg, fmt.Errorf("%s: %w", svcconfig.Key(t.svc, sp.block, "path"), err)
		}
		cfg.Path = filepath.Join(dir, sp.file)
	}
	return cfg, nil
}

// openFileStore opens the store cfg names. What it creates is owner-only,
// whatever the umask: the directory the store lives in (0700), and the
// store itself — the sqlite file (0600, which its journal and WAL files
// inherit) or the badger directory (0700). A store that already exists
// keeps its permissions.
func openFileStore(ctx context.Context, cfg kv.Config) (kv.Store, error) {
	if err := os.MkdirAll(filepath.Dir(cfg.Path), 0o700); err != nil {
		return nil, err
	}
	switch cfg.Backend {
	case "sqlite":
		// An empty file is an empty database; creating it here fixes
		// its mode before the driver would create it 0644.
		f, err := os.OpenFile(cfg.Path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		switch {
		case err == nil:
			if err := f.Close(); err != nil {
				return nil, err
			}
		case !errors.Is(err, fs.ErrExist):
			return nil, err
		}
	case "badger":
		if err := os.MkdirAll(cfg.Path, 0o700); err != nil {
			return nil, err
		}
	}
	return kv.OpenContext(ctx, cfg)
}
