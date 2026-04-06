package commands

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/semyonkotliarenko/hibob-cli/internal/config"
	"github.com/spf13/cobra"
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Authentication management",
}

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Configure service user credentials",
	RunE: func(cmd *cobra.Command, args []string) error {
		reader := bufio.NewReader(os.Stdin)

		fmt.Print("Service User ID: ")
		userID, _ := reader.ReadString('\n')
		userID = strings.TrimSpace(userID)

		fmt.Print("Service User Token: ")
		token, _ := reader.ReadString('\n')
		token = strings.TrimSpace(token)

		if userID == "" || token == "" {
			return fmt.Errorf("both ID and token are required")
		}

		cfg, _ := config.Load()
		cfg.ServiceUserID = userID
		cfg.Token = token

		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("saving credentials: %w", err)
		}

		fmt.Println("Credentials saved successfully.")
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show authentication status",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}

		if cfg.ServiceUserID == "" {
			fmt.Println("Not authenticated. Run: hibob auth login")
			return nil
		}

		fmt.Printf("Service User ID: %s\n", cfg.ServiceUserID)
		fmt.Printf("Token: %s***\n", cfg.Token[:min(4, len(cfg.Token))])
		fmt.Printf("Base URL: %s\n", cfg.BaseURL)
		return nil
	},
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func init() {
	authCmd.AddCommand(loginCmd)
	authCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(authCmd)
}
