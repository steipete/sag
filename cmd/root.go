package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

type rootConfig struct {
	Provider   string
	APIKey     string
	APIKeyFile string
	BaseURL    string
}

var (
	cfg         rootConfig
	versionFlag bool
	rootCmd     = &cobra.Command{
		Use:     "sag",
		Short:   "🗣️ TTS speech, mac-style ease",
		Long:    "Command-line TTS with macOS-style playback and voice flags. Call it like macOS 'say': if you skip the subcommand, text args are passed to 'speak' (e.g. `sag \"Hello\"`).\n\nTip: run `sag prompting` for ElevenLabs prompting tips. Provider selection is automatic: configure exactly one of ElevenLabs or 60db, or select --provider local for a separately managed loopback runtime.",
		Example: "  sag \"Hi Peter\"\n  echo 'piped input' | sag\n  sag speak --model-id eleven_multilingual_v2 --rate 200 \"Faster speech\"\n  sag prompting",
		Version: "0.7.0",
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			// Flags and arguments are valid here, so later errors stand on their own without the full help.
			cmd.SilenceUsage = true
			if versionFlag {
				fmt.Println(cmd.Root().Name(), cmd.Root().Version)
				os.Exit(0)
			}
			return nil
		},
	}
)

// Execute is the entry point from main.
func Execute() {
	if err := execute(os.Args[1:]); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfg.Provider, "provider", "auto", "Provider: auto (ElevenLabs/60db keys) or local (loopback runtime, no API key)")
	rootCmd.PersistentFlags().StringVar(&cfg.APIKey, "api-key", "", "ElevenLabs API key (or ELEVENLABS_API_KEY)")
	rootCmd.PersistentFlags().StringVar(&cfg.APIKeyFile, "api-key-file", "", "Read ElevenLabs API key from file (or ELEVENLABS_API_KEY_FILE)")
	rootCmd.PersistentFlags().StringVar(&cfg.BaseURL, "base-url", "", "Override the provider API base URL (empty = provider default)")
	rootCmd.PersistentFlags().BoolVarP(&versionFlag, "version", "V", false, "Print version and exit")
}

func execute(args []string) error {
	args, err := parseArgs(args)
	if err != nil {
		rootCmd.PrintErrln(rootCmd.ErrPrefix(), err)
		return err
	}
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}
