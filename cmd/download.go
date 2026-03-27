package cmd

import (
	"errors"
	"fmt"

	"github.com/metrovoc/sk/internal/auth"
	"github.com/metrovoc/sk/internal/download"
	"github.com/spf13/cobra"
)

var downloadOutput string

var downloadCmd = &cobra.Command{
	Use:   "download <url>",
	Short: "Download a Slack-hosted file",
	Long: `Download a Slack-hosted file with authentication.

Use url_private_download from message file attachments.
Shows progress for files >= 1 MiB.

Examples:
  sk download "https://files.slack.com/files-pri/.../file.pdf"
  sk download "https://files.slack.com/files-pri/.../file.pdf" -o ~/downloads/`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errors.New("url is required")
		}
		if len(args) > 1 {
			return errors.New("only one url is allowed")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		account, err := resolveAccount(cmd)
		if err != nil {
			return err
		}

		creds, err := auth.Load(account)
		if err != nil {
			return err
		}

		downloader := download.NewDownloader(creds)
		path, err := downloader.Download(cmd.Context(), args[0], downloadOutput)
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Saved to %s\n", path)
		return nil
	},
}

func init() {
	downloadCmd.Flags().StringVarP(&downloadOutput, "output", "o", "", "Output path")
}
