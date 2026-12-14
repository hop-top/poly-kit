package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/core/config"
)

// resolvedCfg is filled after the merge: DataDir and Port take computed
// defaults when the files leave them empty. Both are immutable.
type resolvedCfg struct {
	DataDir string `yaml:"data_dir"`
	Port    int    `yaml:"port"`
	APIKey  string `yaml:"api_key"`
	Level   string `yaml:"level" reload:"true"`
}

var errBadLevel = errors.New("level rejected by finalize")

var resolveDefaults = config.FinalizeFor(func(c *resolvedCfg) error {
	if c.Level == "bad" {
		return errBadLevel
	}
	if c.DataDir == "" {
		c.DataDir = "/resolved/data"
	}
	if c.Port == 0 {
		c.Port = 8080
	}
	return nil
})

func writeResolvedYAML(t *testing.T, dir, level string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	body := "api_key: file-api-key-value\nlevel: " + level + "\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

func TestLoad_FinalizeRunsAfterOverrides(t *testing.T) {
	dir := t.TempDir()
	var seen string
	opts := config.Options{
		ProjectConfigPath: writeResolvedYAML(t, dir, "info"),
		Overrides:         map[string]any{"level": "warn"},
		Finalize: func(cfg any) error {
			seen = cfg.(*resolvedCfg).Level
			return resolveDefaults(cfg)
		},
	}
	var cfg resolvedCfg
	require.NoError(t, config.Load(&cfg, opts))
	assert.Equal(t, "warn", seen, "finalize sees overrides applied")
	assert.Equal(t, "/resolved/data", cfg.DataDir)
	assert.Equal(t, 8080, cfg.Port)
}

func TestLoad_FinalizeErrorFailsLoad(t *testing.T) {
	dir := t.TempDir()
	opts := config.Options{
		ProjectConfigPath: writeResolvedYAML(t, dir, "bad"),
		Finalize:          resolveDefaults,
	}
	var cfg resolvedCfg
	err := config.Load(&cfg, opts)
	require.ErrorIs(t, err, errBadLevel)
	assert.Contains(t, err.Error(), "finalize config: ")
}

func TestReload_FinalizedSnapshotReloadsMutableChange(t *testing.T) {
	dir := t.TempDir()
	opts := config.Options{
		ProjectConfigPath: writeResolvedYAML(t, dir, "info"),
		Finalize:          resolveDefaults,
	}
	var loaded resolvedCfg
	require.NoError(t, config.Load(&loaded, opts))
	pub := &recordingPublisher{}
	r := mustNew(t, &loaded, opts, config.WithReloadPublisher(pub))

	writeResolvedYAML(t, dir, "debug")
	require.NoError(t, r.Reload(opts), "resolved fields must not read as immutable changes")
	snap := r.Snapshot()
	assert.Equal(t, "debug", snap.Level)
	assert.Equal(t, "/resolved/data", snap.DataDir)
	assert.Equal(t, 8080, snap.Port)

	events := waitForEvent(t, pub, string(config.DefaultReloadTopics.Reloaded), 1)
	assert.Equal(t, []string{"level"}, events[0].Payload.(config.ReloadedPayload).Changed)
}

func TestReload_FinalizeErrorKeepsSnapshot(t *testing.T) {
	dir := t.TempDir()
	opts := config.Options{
		ProjectConfigPath: writeResolvedYAML(t, dir, "info"),
		Finalize:          resolveDefaults,
	}
	var loaded resolvedCfg
	require.NoError(t, config.Load(&loaded, opts))
	pub := &recordingPublisher{}
	r := mustNew(t, &loaded, opts, config.WithReloadPublisher(pub))
	pre := r.Snapshot()

	writeResolvedYAML(t, dir, "bad")
	err := r.Reload(opts)
	require.ErrorIs(t, err, errBadLevel)
	assert.Same(t, pre, r.Snapshot())

	assert.Contains(t, err.Error(), "finalize config: level rejected by finalize")

	events := waitForEvent(t, pub, string(config.DefaultReloadTopics.ReloadFailed), 1)
	p := events[0].Payload.(config.ReloadFailedPayload)
	assert.Equal(t, config.ReloadFailReasonFinalizeError, p.Reason)
	assert.Equal(t, "config reload: finalize failed", p.Error)
	assert.NotContains(t, payloadJSON(t, p), "file-api-key-value")
}

func TestFinalizeFor_MismatchedTypeFailsLoad(t *testing.T) {
	dir := t.TempDir()
	opts := config.Options{
		ProjectConfigPath: writeResolvedYAML(t, dir, "info"),
		Finalize:          config.FinalizeFor(func(*reloadCfg) error { return nil }),
	}
	var cfg resolvedCfg
	err := config.Load(&cfg, opts)
	require.Error(t, err)
	assert.Equal(t,
		"finalize config: FinalizeFor[config_test.reloadCfg] got *config_test.resolvedCfg",
		err.Error())
}

func TestReload_FinalizeErrorEventCarriesNoCauseText(t *testing.T) {
	for _, secret := range noValueSecrets {
		t.Run(secret[:4], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			require.NoError(t, os.WriteFile(path, []byte("level: info\n"), 0o600))
			opts := config.Options{
				ProjectConfigPath: path,
				Finalize: config.FinalizeFor(func(c *portCfg) error {
					if c.Level == "bad" {
						return errors.New("cannot resolve " + secret)
					}
					return nil
				}),
			}
			r, pub := reloadPortCfg(t, opts)

			require.NoError(t, os.WriteFile(path, []byte("level: bad\n"), 0o600))
			err := r.Reload(opts)
			require.Error(t, err)
			assert.Contains(t, err.Error(), secret)
			p := waitForEvent(t, pub, string(config.DefaultReloadTopics.ReloadFailed), 1)[0].
				Payload.(config.ReloadFailedPayload)
			assert.Equal(t, "config reload: finalize failed", p.Error)
			assertNoSecret(t, p, secret)
		})
	}
}
