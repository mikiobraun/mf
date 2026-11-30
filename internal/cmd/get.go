package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mikiobraun/mf/registry"
	"github.com/spf13/cobra"
)

// getFields are the fields `mfc get` can print, in help order.
var getFields = []string{"endpoint", "url", "api", "key", "model", "tags", "context", "output", "vision"}

func newGetCmd() *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "get <name> [<field>]",
		Short: "Print a field of a model, for scripting",
		Long: "Print a field of a model, for scripting.\n\nFields: " + strings.Join(getFields, ", ") +
			"\n\n<name> is an alias, an endpoint/model reference, or an @tag.\n\n" +
			"With --json and no field, print the whole entry as a JSON object. The\n" +
			"key is left out; has_key reports whether one is configured.",
		Args: argHelp{
			min: 1, max: 2,
			args: [][2]string{
				{"<name>", addrArg},
				{"[<field>]", "field to print: " + strings.Join(getFields, ", ") +
					"\nomit it with --json to print the whole entry"},
			},
			example: "get fast url",
		}.validator(),
		RunE: func(cmd *cobra.Command, args []string) error {
			addr := args[0]
			switch {
			case asJSON && len(args) == 2:
				return fmt.Errorf("--json prints the whole entry; drop the field %q or drop --json", args[1])
			case !asJSON && len(args) == 1:
				return fmt.Errorf("get needs a field (%s), or --json for the whole entry", strings.Join(getFields, ", "))
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			ref, err := registry.Resolve(s, addr)
			if err != nil {
				return err
			}
			warnAmbiguousTag(addr, ref.TagMatches)

			if asJSON {
				return writeJSON(cmd.OutOrStdout(), newEntryJSON(s, ref))
			}

			switch field := args[1]; field {
			case "endpoint":
				fmt.Fprintln(cmd.OutOrStdout(), ref.Endpoint.Name)
			case "url":
				fmt.Fprintln(cmd.OutOrStdout(), ref.Endpoint.URL)
			case "model":
				fmt.Fprintln(cmd.OutOrStdout(), ref.ModelID)
			case "tags":
				fmt.Fprintln(cmd.OutOrStdout(), strings.Join(ref.Tags, ","))
			case "api":
				fmt.Fprintln(cmd.OutOrStdout(), ref.Endpoint.Dialect())
			case "context":
				fmt.Fprintln(cmd.OutOrStdout(), limitString(ref.Context))
			case "output":
				fmt.Fprintln(cmd.OutOrStdout(), limitString(ref.Output))
			case "vision":
				fmt.Fprintln(cmd.OutOrStdout(), strconv.FormatBool(ref.Vision))
			case "key":
				key, ok, err := ref.Key(cmd.Context(), s)
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("no key configured for %s (set one with `mfc set %s key <value>` or $%s)",
						addr, ref.Name, registry.KeyEnvVar(ref.Endpoint.Name))
				}
				fmt.Fprintln(cmd.OutOrStdout(), key)
			default:
				return fmt.Errorf("unknown field %q (expected one of: %s)", field, strings.Join(getFields, ", "))
			}
			return nil
		},
	}
	c.Flags().BoolVar(&asJSON, "json", false, "print the whole entry as JSON, without the key")
	return c
}

// entryJSON is the shape `mfc get --json` and `mfc list --json` print. Scripts
// depend on it, so fields are added rather than renamed or removed. The key
// itself is never included.
type entryJSON struct {
	Name     string   `json:"name"`
	Endpoint string   `json:"endpoint"`
	URL      string   `json:"url"`
	API      string   `json:"api"`
	Model    string   `json:"model"`
	Tags     []string `json:"tags"`
	Context  int      `json:"context,omitempty"`
	Output   int      `json:"output,omitempty"`
	Vision   bool     `json:"vision,omitempty"`
	HasKey   bool     `json:"has_key"`
}

// limitString prints an unset limit as an empty line, the way get prints an
// entry without tags.
func limitString(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func newEntryJSON(s *registry.Store, ref *registry.Ref) entryJSON {
	// has_key says a key is configured; it does not run a key command.
	_, hasKey := ref.KeySource(s)
	tags := ref.Tags
	if tags == nil {
		tags = []string{}
	}
	return entryJSON{
		Name:     ref.Name,
		Endpoint: ref.Endpoint.Name,
		URL:      ref.Endpoint.URL,
		API:      ref.Endpoint.Dialect(),
		Model:    ref.ModelID,
		Tags:     tags,
		Context:  ref.Context,
		Output:   ref.Output,
		Vision:   ref.Vision,
		HasKey:   hasKey,
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
