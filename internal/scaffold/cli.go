// Package scaffold implements the Gothend developer CLI.
package scaffold

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func Run(args []string, out io.Writer) error {
	command := NewCommand()
	command.SetArgs(args)
	command.SetOut(out)
	command.SetErr(out)
	return command.Execute()
}

// NewCommand returns an independent command tree, suitable for embedding or testing.
func NewCommand() *cobra.Command {
	var dir string
	var dry bool
	root := &cobra.Command{Use: "gothend", Short: "Create gothend services and scaffold their modules and APIs", Version: version(), SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().StringVar(&dir, "dir", ".", "project directory (or a subdirectory)")
	root.PersistentFlags().BoolVar(&dry, "dry-run", false, "preview changed paths without writing")
	apply := func(cmd *cobra.Command, build func(string) (plan, string, error)) error {
		path, err := projectRoot(dir)
		if err != nil {
			return err
		}
		changes, next, err := build(path)
		if err != nil {
			return err
		}
		if err = changes.apply(path, dry, cmd.OutOrStdout()); err != nil {
			return err
		}
		if !dry {
			fmt.Fprintln(cmd.OutOrStdout(), next)
		}
		return nil
	}
	renameCmd := &cobra.Command{Use: "rename <module-path> [service-name]", Short: "Rename the Go module and service defaults", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		return apply(cmd, func(path string) (plan, string, error) {
			name := ""
			if len(args) == 2 {
				name = args[1]
			}
			changes, err := rename(path, args[0], name)
			return changes, "Reconcile .env with .env.example, then run go mod tidy and go build ./...", err
		})
	}}
	var opts NewOptions
	newCmd := &cobra.Command{
		Use:   "new <dir>",
		Short: "Create a new service that builds on the gothend framework",
		Example: `  gothend new billing --module github.com/acme/billing
  gothend new billing --module github.com/acme/billing --grpc --graphql --websocket --postgres --redis`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			changes, next, err := newService(target, opts)
			if err != nil {
				return err
			}
			if err := changes.apply(target, dry, cmd.OutOrStdout()); err != nil {
				return err
			}
			if !dry {
				fmt.Fprintln(cmd.OutOrStdout(), next)
			}
			return nil
		},
	}
	newCmd.Flags().StringVar(&opts.Module, "module", "", "Go module path of the new service")
	newCmd.Flags().StringVar(&opts.Name, "name", "", "service name (default: last segment of --module)")
	newCmd.Flags().BoolVar(&opts.GRPC, "grpc", false, "serve gRPC alongside HTTP")
	newCmd.Flags().BoolVar(&opts.GraphQL, "graphql", false, "serve a gqlgen GraphQL schema at /api/graphql")
	newCmd.Flags().BoolVar(&opts.WebSocket, "websocket", false, "serve WebSocket messages at /api/ws")
	newCmd.Flags().BoolVar(&opts.Postgres, "postgres", false, "connect PostgreSQL")
	newCmd.Flags().BoolVar(&opts.Redis, "redis", false, "connect Redis")
	newCmd.Flags().StringVar(&opts.Replace, "replace", "", "build against a local gothend checkout (adds a go.mod replace)")
	_ = newCmd.MarkFlagRequired("module")

	add := &cobra.Command{Use: "add", Short: "Scaffold a module or API"}
	moduleCmd := &cobra.Command{Use: "module <name>", Short: "Create an application Fx module under app/modules", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		return apply(cmd, func(path string) (plan, string, error) { return generate(path, "add module", args[0], "", "") })
	}}
	var transport, module string
	api := &cobra.Command{Use: "api <name>", Short: "Create an HTTP handler, gRPC contract, GraphQL schema, or WebSocket handler", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		return apply(cmd, func(path string) (plan, string, error) { return generate(path, "add api", args[0], transport, module) })
	}}
	api.Flags().StringVar(&transport, "transport", "", "API transport: http, grpc, graphql, ws")
	api.Flags().StringVar(&module, "module", "v1", "existing HTTP API module")
	_ = api.MarkFlagRequired("transport")
	_ = api.RegisterFlagCompletionFunc("transport", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"http", "grpc", "graphql", "ws"}, cobra.ShellCompDirectiveNoFileComp
	})
	add.AddCommand(moduleCmd, api)
	root.AddCommand(newCmd, renameCmd, add)
	return root
}

func projectRoot(dir string) (string, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(root, "go.mod")); err == nil && !info.IsDir() {
			return root, nil
		}
		parent := filepath.Dir(root)
		if parent == root {
			return "", fmt.Errorf("no go.mod found above %s", dir)
		}
		root = parent
	}
}
