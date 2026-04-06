package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type agentTool struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Usage       string            `json:"usage"`
	Args        []agentArg        `json:"args,omitempty"`
	Flags       []agentFlag       `json:"flags,omitempty"`
	Examples    []string          `json:"examples,omitempty"`
}

type agentArg struct {
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type agentFlag struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Default     string `json:"default,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description"`
}

type agentSchema struct {
	Tool        string      `json:"tool"`
	Version     string      `json:"version"`
	Description string      `json:"description"`
	AuthMethod  string      `json:"authMethod"`
	Commands    []agentTool `json:"commands"`
}

var agentSchemaCmd = &cobra.Command{
	Use:   "agent-schema",
	Short: "Generate machine-readable schema of all commands for LLM agents",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema := agentSchema{
			Tool:        "hibob",
			Version:     "1.0.0",
			Description: "HiBob HR platform CLI",
			AuthMethod:  "basic (service user ID + token), configure via: hibob auth login",
			Commands:    collectCommands(rootCmd, ""),
		}

		data, err := json.MarshalIndent(schema, "", "  ")
		if err != nil {
			return err
		}

		outPath := "/tmp/hibob-agent-schema.json"
		if err := os.WriteFile(outPath, data, 0644); err != nil {
			return err
		}

		fmt.Printf(
			"Agent schema written to %s (%d commands)\n",
			outPath, len(schema.Commands),
		)
		return nil
	},
}

func collectCommands(
	cmd *cobra.Command, prefix string,
) []agentTool {
	var tools []agentTool

	for _, sub := range cmd.Commands() {
		if sub.Hidden || sub.Name() == "help" ||
			sub.Name() == "completion" {
			continue
		}

		fullName := sub.Name()
		if prefix != "" {
			fullName = prefix + " " + sub.Name()
		}

		// If has subcommands, recurse
		if sub.HasSubCommands() {
			tools = append(tools,
				collectCommands(sub, fullName)...)
			continue
		}

		tool := agentTool{
			Name:        fullName,
			Description: sub.Short,
			Usage:       "hibob " + fullName,
		}

		// Extract positional args from Use string
		useParts := strings.Fields(sub.Use)
		pos := 0
		for _, part := range useParts[1:] {
			if strings.HasPrefix(part, "<") ||
				strings.HasPrefix(part, "[") {
				argName := strings.Trim(part, "<>[]")
				tool.Args = append(tool.Args, agentArg{
					Name:     argName,
					Position: pos,
				})
				pos++
			}
		}

		// Extract flags
		sub.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "help" || f.Name == "output" {
				return
			}

			flag := agentFlag{
				Name:        "--" + f.Name,
				Type:        flagTypeName(f),
				Description: f.Usage,
			}

			if f.DefValue != "" && f.DefValue != "false" &&
				f.DefValue != "0" && f.DefValue != "[]" {
				flag.Default = f.DefValue
			}

			// Check if required
			if ann := f.Annotations; ann != nil {
				if _, ok := ann[cobra.BashCompOneRequiredFlag]; ok {
					flag.Required = true
				}
			}
			// Also check via cobra required annotation
			if req, ok := f.Annotations["cobra_annotation_bash_completion_one_required_flag"]; ok && len(req) > 0 {
				flag.Required = true
			}

			tool.Flags = append(tool.Flags, flag)
		})

		// Generate example
		example := "hibob " + fullName
		for _, arg := range tool.Args {
			example += " <" + arg.Name + ">"
		}
		for _, f := range tool.Flags {
			if f.Required {
				switch f.Type {
				case "string":
					example += " " + f.Name + " \"value\""
				case "bool":
					example += " " + f.Name
				case "int":
					example += " " + f.Name + " 0"
				}
			}
		}
		tool.Examples = []string{example}

		tools = append(tools, tool)
	}

	return tools
}

func flagTypeName(f *pflag.Flag) string {
	t := f.Value.Type()
	switch t {
	case "string":
		return "string"
	case "bool":
		return "bool"
	case "int":
		return "int"
	case "float64":
		return "float"
	case "stringSlice":
		return "string[]"
	default:
		return t
	}
}

func init() {
	rootCmd.AddCommand(agentSchemaCmd)
}
