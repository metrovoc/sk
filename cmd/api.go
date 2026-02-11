package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/itchyny/gojq"
	"github.com/metrovoc/sk/internal/api"
	"github.com/metrovoc/sk/internal/auth"
	"github.com/spf13/cobra"
)

type apiOptions struct {
	Paginate bool
	Limit    int
	JQ       string
	Raw      bool
}

var apiCmd = &cobra.Command{
	Use:   "api <method> [--params...]",
	Short: "Call Slack Web API",
	Long: `Transparent passthrough to any Slack Web API method.

All --key value pairs are forwarded as API parameters.
Auto-paginates by default, merging results across pages.

Flags:
  --limit N        Cap total items returned across all pages
  --no-paginate    Return single page only
  --jq <expr>      Filter output with jq expression
  --raw            Disable pretty printing

Examples:
  sk api conversations.list --types public_channel
  sk api conversations.history --channel C0123ABCD --limit 20
  sk api search.messages --query "important"
  sk api users.info --user U0123ABCD --jq '.user.real_name'

API reference: https://api.slack.com/methods`,
	DisableFlagParsing: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if hasHelpArg(args) {
			return cmd.Help()
		}
		method, params, opts, err := parseAPIArgs(args)
		if err != nil {
			return err
		}

		creds, err := auth.Load()
		if err != nil {
			return err
		}

		client := api.NewClient(creds)
		resp, err := client.Call(cmd.Context(), method, params, api.CallOptions{Paginate: opts.Paginate, Limit: opts.Limit})
		if err != nil {
			return err
		}

		output := any(resp)
		if opts.JQ != "" {
			output, err = applyJQ(opts.JQ, resp)
			if err != nil {
				return err
			}
		}

		var data []byte
		if opts.Raw {
			data, err = json.Marshal(output)
		} else {
			data, err = json.MarshalIndent(output, "", "  ")
		}
		if err != nil {
			return err
		}

		_, err = os.Stdout.Write(append(data, '\n'))
		return err
	},
}

func parseAPIArgs(args []string) (string, map[string][]string, apiOptions, error) {
	if len(args) == 0 {
		return "", nil, apiOptions{}, errors.New("method is required")
	}

	method := args[0]
	params := map[string][]string{}
	opts := apiOptions{Paginate: true}

	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return "", nil, apiOptions{}, errors.New("unexpected -- delimiter")
		}
		if !strings.HasPrefix(arg, "--") {
			return "", nil, apiOptions{}, fmt.Errorf("unexpected argument: %s", arg)
		}

		switch {
		case arg == "--no-paginate":
			opts.Paginate = false
		case arg == "--raw":
			opts.Raw = true
		case strings.HasPrefix(arg, "--limit="):
			value := strings.TrimPrefix(arg, "--limit=")
			limit, err := parsePositiveInt(value, "limit")
			if err != nil {
				return "", nil, apiOptions{}, err
			}
			opts.Limit = limit
		case arg == "--limit":
			if i+1 >= len(args) {
				return "", nil, apiOptions{}, errors.New("--limit requires a value")
			}
			i++
			limit, err := parsePositiveInt(args[i], "limit")
			if err != nil {
				return "", nil, apiOptions{}, err
			}
			opts.Limit = limit
		case strings.HasPrefix(arg, "--jq="):
			opts.JQ = strings.TrimPrefix(arg, "--jq=")
		case arg == "--jq":
			if i+1 >= len(args) {
				return "", nil, apiOptions{}, errors.New("--jq requires a value")
			}
			i++
			opts.JQ = args[i]
		default:
			key, value, consumed, err := parseParam(arg, args, i)
			if err != nil {
				return "", nil, apiOptions{}, err
			}
			if consumed {
				i++
			}
			params[key] = append(params[key], value)
		}
	}

	return method, params, opts, nil
}

func hasHelpArg(args []string) bool {
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

func parseParam(arg string, args []string, index int) (string, string, bool, error) {
	trimmed := strings.TrimPrefix(arg, "--")
	if trimmed == "" {
		return "", "", false, errors.New("parameter name is required")
	}
	if strings.Contains(trimmed, "=") {
		parts := strings.SplitN(trimmed, "=", 2)
		if parts[0] == "" {
			return "", "", false, errors.New("parameter name is required")
		}
		return parts[0], parts[1], false, nil
	}

	if index+1 >= len(args) {
		return "", "", false, fmt.Errorf("--%s requires a value", trimmed)
	}
	next := args[index+1]
	if strings.HasPrefix(next, "--") {
		return "", "", false, fmt.Errorf("--%s requires a value", trimmed)
	}
	return trimmed, next, true, nil
}

func parsePositiveInt(value string, name string) (int, error) {
	if strings.TrimSpace(value) == "" {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	var out int
	_, err := fmt.Sscanf(value, "%d", &out)
	if err != nil || out < 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return out, nil
}

func applyJQ(expr string, input any) (any, error) {
	query, err := gojq.Parse(expr)
	if err != nil {
		return nil, err
	}
	iter := query.Run(input)
	results := []any{}
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			return nil, err
		}
		results = append(results, v)
	}

	if len(results) == 0 {
		return nil, nil
	}
	if len(results) == 1 {
		return results[0], nil
	}
	return results, nil
}
