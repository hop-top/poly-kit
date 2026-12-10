package main

import (
	"context"
	"errors"
	"os"

	"github.com/spf13/cobra"
	kitinit "hop.top/kit/cmd/kit/init"
	kittelemetry "hop.top/kit/cmd/kit/telemetry"
	kittmpl "hop.top/kit/cmd/kit/template"
	"hop.top/kit/go/console/cli"
	breakercmd "hop.top/kit/go/console/cli/breaker"
	configcmd "hop.top/kit/go/console/cli/config"
	conformancecmd "hop.top/kit/go/console/cli/conformance"
	"hop.top/kit/go/console/cli/peers"
	scopecmd "hop.top/kit/go/console/cli/scope"
	"hop.top/kit/go/console/cli/service"
	"hop.top/kit/go/console/output"
	coreconfig "hop.top/kit/go/core/config"
	uxpcmd "hop.top/kit/go/core/uxp/invoke/cmd/uxp"
	"hop.top/kit/go/transport/api"
)

// version is stamped with -ldflags "-X main.version=..." at release; main
// resolves it through cli.BuildVersion so go install builds report the
// module version.
var version = "dev"

// commandGroups maps each top-level command name to its cobra GroupID in
// the kit help taxonomy (ORGANIZE, ...). Every visible
// top-level command should have an entry; unmapped commands fall back to
// the default "COMMANDS" group.
var commandGroups = map[string]string{
	// ORGANIZE — scaffolding, project layout, templates.
	"init":     "organize",
	"template": "organize",
	"symlink":  "organize",

	// INTERACT — long-running interactive surfaces.
	"service": "interact",
	"serve":   "interact",

	// INSTANCE — node-bound concerns (mesh peers, audit).
	"peer": "instance",

	// MANAGEMENT — diagnostics, configuration, introspection.
	"config":      "management",
	"breaker":     "management",
	"conformance": "management",
	"scope":       "management",
	"telemetry":   "management",
	"toolspec":    "management",
	"uxp":         "management",
}

// applyCommandGroups walks the root's children and assigns GroupID from
// commandGroups. Must run after all subcommands are registered so every
// child sees its assignment.
func applyCommandGroups(root *cli.Root) {
	for _, c := range root.Cmd.Commands() {
		if id, ok := commandGroups[c.Name()]; ok {
			c.GroupID = id
		}
	}
}

// newKitRoot builds kit's own root: the reserved verbs, identity and
// peers, and the two kit-shipped services with the document engine
// riding on the api service. main and the tests share it so the tree
// under test is the tree that ships.
//
// The engine is an adopter of kit's serve capability like any other:
// WithAPI registers the api service, the engine's routes reach it
// through APIConfig.Handlers, its flags sit on the serve parent, and
// the startup line the SDK sidecars read rides on the readiness event.
// Nothing here mounts a server by hand.
func newKitRoot(version string) (*cli.Root, *engine) {
	eng := newEngine()
	var root *cli.Root
	root = cli.New(cli.Config{
		Name:    "kit",
		Version: version,
		Short:   "Generic document engine for kit apps",
		// Help.Groups registers custom groups in display order. Kit adds
		// the built-in "management" group (Hidden) automatically — do not
		// re-list it here or AddGroup would duplicate it. The order below
		// is the help display order.
		Help: cli.HelpConfig{
			Groups: []cli.GroupConfig{
				{ID: "organize", Title: "ORGANIZE"},
				{ID: "interact", Title: "INTERACT"},
				{ID: "instance", Title: "INSTANCE"},
			},
		},
		Hooks: cli.Hooks{
			PrePersistentRunE: func(cmd *cobra.Command, args []string) error {
				return eng.prepare(root, cmd, args)
			},
		},
	},
		cli.WithIdentity(cli.IdentityConfig{}),
		peers.With(peers.Config{}),
		// Mount the reserved `kit status` subcommand so the kit
		// binary itself dogfoods the the static-conformance contract surface. Six
		// default providers (profile/env/workspace/auth/effective-
		// config/kit-annotations) cover the introspection contract;
		// adopters who fork kit add their own via
		// root.RegisterStatusProvider before Execute.
		cli.WithStatus(cli.StatusConfig{}),
		// The api service carries the document engine. A wildcard
		// loopback port keeps `kit service start` auto-assigning as the leaf
		// command did; Auth is the engine's own rule (reads open, writes
		// need the run's bearer token).
		service.WithAPI(service.APIConfig{
			Addr: "127.0.0.1:0",
			Auth: eng.auth,
			// root is assigned by the time the service starts; the
			// closure reads it then, not now.
			Handlers: func(r *api.Router) { eng.registerRoutes(r, root) },
		}),
		// The socket service: kit's own commands over an owner-only Unix
		// socket. Registered, not enabled; `kit service start socket` starts it.
		service.WithSocket(service.SocketConfig{}),
		service.WithServiceBus(eng.bus),
	)
	eng.mountFlags(root)
	eng.announce(os.Stdout)

	root.Cmd.AddCommand(kitinit.InitCmd(root))
	root.Cmd.AddCommand(kittmpl.GroupCmd(root))
	root.Cmd.AddCommand(symlinkCmd(root))
	root.Cmd.AddCommand(scopecmd.Cmd())
	root.Cmd.AddCommand(breakercmd.Cmd())
	root.Cmd.AddCommand(conformancecmd.Cmd())
	root.Cmd.AddCommand(configCmd())
	root.Cmd.AddCommand(kittelemetry.Cmd())
	root.Cmd.AddCommand(toolspecCmd(root))
	root.Cmd.AddCommand(uxpcmd.Cmd())

	applyCommandGroups(root)
	return root, eng
}

func main() {
	root, eng := newKitRoot(cli.BuildVersion(version))
	defer eng.close()

	if err := root.Execute(context.Background()); err != nil {
		eng.close()
		// The kit RunE middleware wraps every leaf error into an
		// *output.Error envelope carrying the authoritative ExitCode.
		// Honor it: typed AsCLIError errors (envelopes, conformance
		// sentinels, output.UsageError/NotFoundError/etc.) all set
		// ExitCode deliberately, and previously had it collapsed to 1
		// by this switch. Now it survives.
		if code := exitCodeFromEnvelope(err); code != 0 {
			os.Exit(code)
		}
		// Context cancellation is the one signal not modeled as an
		// AsCLIError envelope (it comes from the cobra/fang plumbing).
		if errors.Is(err, context.Canceled) {
			os.Exit(130)
		}
		os.Exit(1)
	}
}

// exitCodeFromEnvelope returns the ExitCode carried by an *output.Error
// envelope (set by RunE middleware on every wrapped leaf), or 0 if err
// doesn't unwrap to one.
func exitCodeFromEnvelope(err error) int {
	type asCLIError interface{ AsCLIError() *output.Error }
	var ce asCLIError
	if errors.As(err, &ce) {
		if out := ce.AsCLIError(); out != nil && out.ExitCode != 0 {
			return out.ExitCode
		}
	}
	return 0
}

func configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect kit configuration",
		Args:  cobra.NoArgs,
	}
	configcmd.RegisterPathSubcommands(cmd, "kit", configcmd.WithResolver(kitResolver))
	return cmd
}

func kitResolver(cwd string) []configcmd.ResolvedPath {
	src := coreconfig.Paths(cwd)
	out := make([]configcmd.ResolvedPath, len(src))
	for i, p := range src {
		out[i] = configcmd.ResolvedPath{
			Path:   p.Path,
			Source: p.Source,
			Scope:  p.Scope,
			Exists: p.Exists,
		}
	}
	return out
}
