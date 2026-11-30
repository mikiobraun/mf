package cmd

import (
	"fmt"
	"strings"

	"github.com/mikiobraun/mf/registry"
	"github.com/spf13/cobra"
)

const keyTargetArg = "an endpoint, for its endpoint-wide key, or a model alias,\n" +
	"for a key that applies to that entry only"

func newKeyCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "key",
		Short: "Manage API keys and key commands in models.secrets",
		Long: "Manage API keys in models.secrets. A key is stored either as the key\n" +
			"itself or as a command that prints it, such as `pass show llm/openai`.\n" +
			"A command runs each time mf needs the key, so it can hand out\n" +
			"short-lived tokens; its first line of output is the key.\n\n" +
			"$MF_KEY_<ENDPOINT> overrides both.",
	}
	c.AddCommand(newKeySetCmd(), newKeyCommandCmd(), newKeyRemoveCmd())
	return c
}

// keyScope turns a key target into a secret scope: an endpoint name gives
// the endpoint-wide scope, a model alias the model scope on its endpoint. A
// name that is both is refused rather than guessed.
func keyScope(s *registry.Store, target string) (endpoint, model string, err error) {
	_, isEndpoint := s.Endpoint(target)
	m, isModel := s.Model(target)
	switch {
	case isEndpoint && isModel:
		return "", "", fmt.Errorf("%q is both an endpoint and a model alias; rename one of them to set a key on it", target)
	case isEndpoint:
		return target, "", nil
	case isModel:
		return m.Endpoint, m.Name, nil
	}
	return "", "", fmt.Errorf("no endpoint or model alias named %q (known endpoints: %s)", target, s.EndpointNames())
}

func describeScope(endpoint, model string) string {
	if model != "" {
		return fmt.Sprintf("model %s (endpoint %s)", model, endpoint)
	}
	return "endpoint " + endpoint
}

func newKeySetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <target> [<key>]",
		Short: "Store a key, prompting for it if omitted",
		Args: argHelp{
			min: 1, max: 2,
			args: [][2]string{
				{"<target>", keyTargetArg},
				{"[<key>]", "the key; omit it to type it without echo, or to read\nit from a pipe"},
			},
			example: "key set openai",
		}.validator(),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			endpoint, model, err := keyScope(s, args[0])
			if err != nil {
				return err
			}
			var key string
			if len(args) == 2 {
				key = args[1]
			} else if key, err = promptSecret(cmd, fmt.Sprintf("API key for %s: ", describeScope(endpoint, model))); err != nil {
				return err
			}
			if key == "" {
				return fmt.Errorf("no key given; use `mfc key remove %s` to drop the stored one", args[0])
			}
			s.PutSecret(endpoint, model, key)
			if err := s.SaveSecrets(); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "set key for %s\n", describeScope(endpoint, model))
			return nil
		},
	}
}

func newKeyCommandCmd() *cobra.Command {
	help := argHelp{
		min: 2, max: -1,
		args: [][2]string{
			{"<target>", keyTargetArg},
			{"-- <cmd> [<args>...]", "the command that prints the key, after a literal --;\nrun without a shell, so pipes and $VARS need sh -c"},
		},
		example: "key command openai -- pass show llm/openai",
	}
	return &cobra.Command{
		Use:   "command <target> -- <cmd> [<args>...]",
		Short: "Store a command that prints the key",
		Long: "Store a command that prints the key, replacing any stored key or\n" +
			"command at that scope. The command is not run now.\n\n" +
			"It runs each time mf needs the key, without a shell, with stdin and\n" +
			"stderr on the terminal so it can prompt or open a browser to log in.\n" +
			"The first line it prints is the key; a non-zero exit is an error.",
		Args: func(c *cobra.Command, args []string) error {
			if err := help.validator()(c, args); err != nil {
				return err
			}
			if c.ArgsLenAtDash() != 1 {
				return fmt.Errorf("key command takes one target, then -- and the command\n%s", help.details(c))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			target, argv := args[0], args[1:]
			s, err := openStore()
			if err != nil {
				return err
			}
			endpoint, model, err := keyScope(s, target)
			if err != nil {
				return err
			}
			s.PutSecretCommand(endpoint, model, argv)
			if err := s.SaveSecrets(); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "set key command for %s: %s\n", describeScope(endpoint, model), strings.Join(argv, " "))
			return nil
		},
	}
}

func newKeyRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <target>",
		Short: "Remove the stored key or key command",
		Args: argHelp{
			min: 1, max: 1,
			args:    [][2]string{{"<target>", keyTargetArg}},
			example: "key remove openai",
		}.validator(),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			endpoint, model, err := keyScope(s, args[0])
			if err != nil {
				return err
			}
			if !s.RemoveSecret(endpoint, model) {
				return fmt.Errorf("no key stored for %s", describeScope(endpoint, model))
			}
			if err := s.SaveSecrets(); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed key for %s\n", describeScope(endpoint, model))
			return nil
		},
	}
}
