package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/steipete/sag/internal/elevenlabs"
)

func init() {
	for _, entry := range []struct{ name, description string }{
		{"models", "List ElevenLabs speech models, per-request limits and languages"},
		{"quota", "Show ElevenLabs subscription usage and reset time as JSON"},
		{"dictionaries", "List ElevenLabs pronunciation dictionary IDs and latest versions"},
		{"effects", "Show the ElevenLabs speech effects catalog as JSON"},
	} {
		rootCmd.AddCommand(&cobra.Command{Use: entry.name, Short: entry.description, Args: cobra.NoArgs, RunE: runCatalog})
	}
}

func runCatalog(cmd *cobra.Command, _ []string) error {
	provider, err := selectProvider()
	if err != nil {
		return err
	}
	client := provider.elevenlabs
	if client == nil {
		return fmt.Errorf("%s requires ElevenLabs", cmd.Name())
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
	defer cancel()
	out := cmd.OutOrStdout()
	switch cmd.Name() {
	case "models":
		models, err := client.Models(ctx)
		if err != nil {
			return err
		}
		return printModels(out, models)
	case "quota":
		quota, err := client.Subscription(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(quota)
	case "effects":
		catalog, err := client.Effects(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(catalog)
	case "dictionaries":
		dicts, err := client.Dictionaries(ctx)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		if _, err := fmt.Fprintln(w, "DICTIONARY ID\tVERSION ID\tNAME"); err != nil {
			return err
		}
		for _, d := range dicts {
			if _, err := fmt.Fprintf(w, "%s\t%s\t%s\n", d.ID, d.Version, d.Name); err != nil {
				return err
			}
		}
		return w.Flush()
	}
	return errors.New("unknown catalog")
}

func capability(enabled *bool) string {
	if enabled == nil {
		return "unknown"
	}
	return strconv.FormatBool(*enabled)
}

func printModels(out io.Writer, models []elevenlabs.Model) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "MODEL ID\tNAME\tCHARACTERS\tSTYLE\tBOOST\tLANGUAGES"); err != nil {
		return err
	}
	for _, m := range models {
		limit := "unknown"
		if m.Limit > 0 {
			limit = strconv.Itoa(m.Limit)
		}
		var codes []string
		for _, l := range m.Languages {
			codes = append(codes, l.ID)
		}
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", m.ID, m.Name, limit, capability(m.Style), capability(m.Boost), strings.Join(codes, ",")); err != nil {
			return err
		}
	}
	return w.Flush()
}
