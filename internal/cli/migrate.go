package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/leeovery/tick/internal/migrate"
	"github.com/leeovery/tick/internal/migrate/beads"
)

// providerNames lists all registered provider names. Kept in sync with the
// switch in newMigrateProvider.
var providerNames = []string{"beads"}

// newMigrateProvider resolves a provider by name, using baseDir for file-based providers.
// Returns *migrate.UnknownProviderError if the name is not recognized.
func newMigrateProvider(name string, baseDir string) (migrate.Provider, error) {
	switch name {
	case "beads":
		return beads.NewBeadsProvider(baseDir), nil
	default:
		return nil, &migrate.UnknownProviderError{
			Name:      name,
			Available: availableProviders(),
		}
	}
}

// availableProviders returns a sorted list of registered provider names.
func availableProviders() []string {
	sorted := slices.Clone(providerNames)
	slices.Sort(sorted)
	return sorted
}

// migrateFlags holds parsed migrate subcommand flags.
type migrateFlags struct {
	from        string
	dryRun      bool
	pendingOnly bool
}

// parseMigrateArgs extracts flag values from migrate subcommand args.
// migrate takes no positional argument, so the post-marker literals are ignored.
func parseMigrateArgs(flagArgs, _ []string) (migrateFlags, error) {
	var flags migrateFlags
	s := newFlagScanner(flagArgs)
	for s.next() {
		switch s.name {
		case "--from":
			v, ok := s.value()
			if !ok {
				return flags, fmt.Errorf("--from requires a value")
			}
			flags.from = v
		case "--dry-run":
			flags.dryRun = true
		case "--pending-only":
			flags.pendingOnly = true
		}
	}
	if flags.from == "" {
		return flags, fmt.Errorf("--from flag is required. Usage: tick migrate --from <provider>")
	}
	return flags, nil
}

// handleMigrate implements the migrate subcommand. It bypasses the format/formatter
// machinery and outputs migration progress directly; logger, which may be nil, takes
// the verbose output.
func (a *App) handleMigrate(flagArgs, literals []string, logger *VerboseLogger) int {
	mf, err := parseMigrateArgs(flagArgs, literals)
	if err != nil {
		fmt.Fprintf(a.Stderr, "Error: %s\n", err)
		return 1
	}

	if strings.TrimSpace(mf.from) == "" {
		fmt.Fprintf(a.Stderr, "Error: --from flag is required. Usage: tick migrate --from <provider>\n")
		return 1
	}

	dir, err := a.Getwd()
	if err != nil {
		fmt.Fprintf(a.Stderr, "Error: could not determine working directory: %s\n", err)
		return 1
	}

	provider, err := newMigrateProvider(mf.from, dir)
	if err != nil {
		fmt.Fprintf(a.Stderr, "Error: %s\n", err)
		return 1
	}

	if err := RunMigrate(dir, provider, mf.dryRun, mf.pendingOnly, a.Stdout, logger); err != nil {
		fmt.Fprintf(a.Stderr, "Error: %s\n", err)
		return 1
	}

	return 0
}

// RunMigrate executes the migration pipeline: opens the store, creates the engine
// with a TaskCreator (StoreTaskCreator for real runs, DryRunTaskCreator for dry-run),
// runs the provider, and outputs results via the presenter. Verbose output goes to
// logger, which may be nil.
func RunMigrate(dir string, provider migrate.Provider, dryRun bool, pendingOnly bool, stdout io.Writer, logger *VerboseLogger) error {
	var creator migrate.TaskCreator
	if dryRun {
		creator = &migrate.DryRunTaskCreator{}
	} else {
		store, err := openStore(dir, FormatConfig{Logger: logger})
		if err != nil {
			return err
		}
		defer store.Close()
		creator = migrate.NewStoreTaskCreator(store)
	}

	engine := migrate.NewEngine(creator, migrate.Options{PendingOnly: pendingOnly})

	// Run migration.
	results, runErr := engine.Run(provider)

	// Present results regardless of error (partial results on failure).
	migrate.Present(stdout, provider.Name(), dryRun, results)

	return runErr
}
