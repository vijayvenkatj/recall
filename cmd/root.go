package cmd

import (
	"database/sql"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vijayvenkatj/recall/internal/app"
	"github.com/vijayvenkatj/recall/internal/config"
	"github.com/vijayvenkatj/recall/internal/repository"

	_ "modernc.org/sqlite"
)

var ask bool

func init() {
	rootCmd.Flags().BoolVar(&ask, "ask", false, "Expand a question with the configured LLM before searching locally")
}

var application *app.App

// version is overridden at release time via -ldflags "-X ...cmd.version=...".
var version = "dev"

var rootCmd = &cobra.Command{
	Use:     "recall [query]",
	Version: version,
	Short:   "Recall CLI - Search and manage your terminal memories",
	Long: `Recall is a CLI tool to capture terminal sessions and search through them using FTS5.
To search your memories, simply provide a query as an argument:
  recall "how did I check disk space?"`,

	// Allow unknown commands to be treated as search queries
	FParseErrWhitelist: cobra.FParseErrWhitelist{
		UnknownFlags: true,
	},
	Args: cobra.ArbitraryArgs,

	RunE: func(cmd *cobra.Command, args []string) error {
		return application.Search(cmd.Context(), strings.Join(args, " "), ask)
	},

	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if application != nil {
			return nil
		}

		config, err := config.LoadConfig()
		if err != nil {
			return err
		}

		db, err := sql.Open(config.DBDriver, config.DBString)
		if err != nil {
			return err
		}

		db.SetMaxOpenConns(1)
		if err := db.PingContext(cmd.Context()); err != nil {
			db.Close()
			return err
		}

		store := repository.New(db)
		candidate := app.New(config, *store)
		if err := candidate.Migrate(cmd.Context()); err != nil {
			db.Close()
			return err
		}
		application = candidate

		return nil
	},
}

func Execute() {
	err := rootCmd.Execute()
	if application != nil {
		application.Store.DB.Close()
		application = nil
	}
	if err != nil {
		os.Exit(1)
	}
}
