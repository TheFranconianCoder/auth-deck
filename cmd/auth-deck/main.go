package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/TheFranconianCoder/auth-deck/internal/api"
	"github.com/TheFranconianCoder/auth-deck/internal/core/usecases"
	"github.com/TheFranconianCoder/auth-deck/internal/infrastructure/browser"
	"github.com/TheFranconianCoder/auth-deck/internal/infrastructure/config"
	"github.com/TheFranconianCoder/auth-deck/internal/infrastructure/oauth"
	infraproxy "github.com/TheFranconianCoder/auth-deck/internal/infrastructure/proxy"
	filestore "github.com/TheFranconianCoder/auth-deck/internal/infrastructure/store"
	"github.com/TheFranconianCoder/auth-deck/internal/state"
	"github.com/TheFranconianCoder/auth-deck/internal/tui"
	"github.com/TheFranconianCoder/auth-deck/internal/version"
)

func main() {
	root := newRootCmd()
	root.SetArgs(normalizeFlags(os.Args[1:]))
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	var (
		configPath  string
		showVersion bool
	)
	cmd := &cobra.Command{
		Use:           "auth-deck",
		Short:         "Local OAuth 2.0 token proxy and TUI",
		Long:          "AuthDeck is a local OAuth 2.0 token proxy that presents one endpoint to API clients and selects the upstream identity provider on demand.",
		SilenceUsage:  true,
		SilenceErrors: true,
		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if showVersion {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), version.Full())
				return err
			}
			return runApp(configPath)
		},
	}
	cmd.Flags().StringVar(&configPath, "config", "", "path to config (default: OS config directory)")
	cmd.Flags().BoolVar(&showVersion, "version", false, "print version information and exit")
	cmd.AddCommand(versionCmd())
	return cmd
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), version.Full())
			return err
		},
	}
}

// normalizeFlags accepts the single-dash long flags used before the Cobra
// migration. Standard flag treated -config and --config alike; pflag does not.
func normalizeFlags(args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i := range out {
		arg := out[i]
		if arg == "--" {
			break
		}
		if len(arg) > 2 && arg[0] == '-' && arg[1] != '-' && isASCIILetter(arg[1]) {
			out[i] = "-" + arg
		}
	}
	return out
}

func isASCIILetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func runApp(path string) error {
	if path == "" {
		path = config.DefaultConfigPath()
	}

	cfg, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}

	queue := state.NewRequestQueue()
	authStates := state.NewAuthStates()

	tokenStore, err := filestore.NewFileStore(cfg.TokenStorePath)
	if err != nil {
		return fmt.Errorf("token store error: %w", err)
	}

	var program *tea.Program
	notifier := usecases.NotifierFunc(func(event any) {
		if program != nil {
			program.Send(event)
		}
	})

	tokens := usecases.NewTokenService(
		cfg.Catalog,
		tokenStore,
		oauth.NewClient(),
		usecases.BrowserFunc(browser.Open),
		authStates,
		notifier,
	)
	selector := usecases.NewProviderSelector(queue, notifier)
	proxy := usecases.NewProxyService(cfg.Catalog, tokens, infraproxy.NewForwarder(), queue)

	router := api.NewRouter(selector, tokens, proxy, cfg.Catalog, queue)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fetch := func(provider string) {
		go func() { _, _ = tokens.RefreshNow(ctx, provider) }()
	}

	program = tea.NewProgram(
		tui.NewModel(cfg.Catalog, queue, tokenStore.All(), fetch),
		tea.WithAltScreen(),
	)

	go tokens.AutoRefresh(ctx, 30*time.Second)

	server := &http.Server{Addr: cfg.Addr, Handler: router}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "HTTP error: %v\n", err)
		}
	}()

	fmt.Printf("AuthDeck listening on %s\n", cfg.Addr)

	if err := program.Start(); err != nil {
		return fmt.Errorf("TUI error: %w", err)
	}

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = server.Shutdown(shutdownCtx)
	return nil
}
