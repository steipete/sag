package cmd

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var longOption = regexp.MustCompile(`^--[A-Za-z][A-Za-z0-9-]*(=.*)?$`)

// parseArgs resolves implicit speech and checks raw operands before pflag can
// consume another flag as a value or overwrite an earlier blank occurrence.
func parseArgs(args []string) ([]string, error) {
	if len(args) == 0 && !isStdinTTY() {
		return []string{"speak"}, nil
	}
	// npm/pnpm may prefix the invocation with a pass-through separator.
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	rootCmd.InitDefaultHelpCmd()
	rootCmd.InitDefaultCompletionCmd(args...)
	rootCmd.InitDefaultHelpFlag()
	cmd := rootCmd
	speak, _, _ := rootCmd.Find([]string{"speak"})
	speak.InitDefaultHelpFlag()

	// Keep the first error until we know whether help overrides it.
	var firstErr error
	var implicit, help, topic, literal bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case strings.TrimSpace(arg) == "":
			if firstErr == nil {
				firstErr = fmt.Errorf("argument %d is blank. Supply text or omit the argument", i+1)
			}
		case literal && !topic:
			continue
		case !literal && arg == "--":
			literal = true
		case !literal && (arg == "--help" || arg == "-h"):
			help = true
		case !literal && strings.HasPrefix(arg, "-") && arg != "-":
			flags := cmd.Flags()
			if implicit || cmd == rootCmd && !topic {
				flags = speak.Flags()
			}
			flag, consumed, err := checkOption(flags, args[i:])
			if err != nil && firstErr == nil {
				firstErr = err
			}
			if flag != nil && cmd == rootCmd && !topic && rootCmd.Flags().Lookup(flag.Name) == nil {
				cmd, implicit = speak, true
			}
			i += consumed
		case cmd == rootCmd && strings.EqualFold(arg, "help") && !topic:
			topic = true
		default:
			// Keep flag-first text as speech, but track command names
			// after global options for a possible later help flag.
			if cmd == rootCmd && i > 0 && !topic {
				implicit = true
			}
			if sub := subcommand(cmd, arg); sub != nil {
				cmd = sub
				cmd.InitDefaultHelpFlag()
			} else if topic && firstErr == nil {
				firstErr = fmt.Errorf("unknown help topic. Run 'sag help' to list commands")
			} else if cmd == rootCmd && !topic {
				cmd, implicit = speak, true
			}
		}
	}

	if help || topic && firstErr == nil {
		return append(strings.Fields(cmd.CommandPath())[1:], "--help"), nil
	}
	if implicit || cmd == rootCmd && len(args) > 0 {
		args = append([]string{"speak"}, args...)
	}
	return args, firstErr
}

func checkOption(flags *pflag.FlagSet, args []string) (*pflag.Flag, int, error) {
	flag, value, attached := splitOption(flags, args[0])
	if flag == nil || flag.NoOptDefVal != "" && !attached {
		return flag, 0, nil // Cobra reports unknown flags and checks types.
	}
	consumed := 0
	if !attached {
		if len(args) < 2 || looksLikeOption(flags, args[1]) {
			return flag, 0, missingValue(flag)
		}
		value, consumed = args[1], 1
	}
	if strings.TrimSpace(value) == "" && !allowsEmpty(flag, value) {
		return flag, consumed, missingValue(flag)
	}
	return flag, consumed, nil
}

// Only an explicit empty base URL selects the provider default.
func allowsEmpty(flag *pflag.Flag, value string) bool {
	return flag == rootCmd.PersistentFlags().Lookup("base-url") && value == ""
}

func missingValue(flag *pflag.Flag) error {
	return fmt.Errorf("--%[1]s needs a value. Pass a nonblank value or use --%[1]s=VALUE for a literal flag", flag.Name)
}

func subcommand(cmd *cobra.Command, arg string) *cobra.Command {
	for _, sub := range cmd.Commands() {
		if strings.EqualFold(sub.Name(), arg) || sub.HasAlias(strings.ToLower(arg)) {
			return sub
		}
	}
	return nil
}

// A short option taking a value consumes the rest of its cluster (-ofile).
func splitOption(flags *pflag.FlagSet, arg string) (*pflag.Flag, string, bool) {
	if name, ok := strings.CutPrefix(arg, "--"); ok {
		name, value, attached := strings.Cut(name, "=")
		return flags.Lookup(name), value, attached
	}
	for rest := arg[1:]; len(rest) > 0; rest = rest[1:] {
		f := flags.ShorthandLookup(rest[:1])
		if f == nil || f.NoOptDefVal == "" || len(rest) == 1 || rest[1] == '=' {
			return f, strings.TrimPrefix(rest[1:], "="), len(rest) > 1
		}
	}
	return nil, "", false
}

func looksLikeOption(flags *pflag.FlagSet, value string) bool {
	name, _, _ := strings.Cut(value, "=")
	if strings.HasPrefix(name, "--") {
		return flags.Lookup(name[2:]) != nil || longOption.MatchString(value)
	}
	return len(name) == 2 && name[0] == '-' && flags.ShorthandLookup(name[1:]) != nil
}
