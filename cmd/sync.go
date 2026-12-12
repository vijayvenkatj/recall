package cmd

import "github.com/spf13/cobra"

var describeCommands bool

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync command history into the database",
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		ctx := cmd.Context()
		if err := application.Sync(ctx); err != nil {
			return err
		}
		if describeCommands || (!cmd.Flags().Changed("ai") && application.Config.AIIndexOnSync) {
			return application.DescribeCommands(ctx)
		}
		return nil
	},
}

func init() {
	syncCmd.Flags().BoolVar(&describeCommands, "ai", false, "Send batches of captured commands to the configured LLM to generate searchable descriptions")
	rootCmd.AddCommand(syncCmd)
}
