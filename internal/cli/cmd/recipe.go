package cmd

import (
	"fmt"
	"naviserver/internal/recipes"
	"os"

	"github.com/spf13/cobra"
)

var recipeCmd = &cobra.Command{
	Use:   "recipe",
	Short: "Validate game recipes offline",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var recipeValidateCmd = &cobra.Command{
	Use:   "validate <file.json>",
	Short: "Validate a NaviServer game recipe JSON file locally",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleRecipeValidate(args[0])
	},
}

func handleRecipeValidate(filePath string) error {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return newValidationError(fmt.Sprintf("could not read recipe file: %v", err))
	}
	revision, err := recipes.Parse(raw)
	if err != nil {
		return newValidationError(fmt.Sprintf("recipe validation failed: %v", err))
	}
	if isJSONOutput() {
		return printJSON(map[string]any{
			"valid":          true,
			"id":             revision.Document.ID,
			"version":        revision.Document.Version,
			"schema_version": revision.Document.SchemaVersion,
			"digest":         revision.Digest,
		})
	}
	fmt.Printf("Valid recipe: %s@%s (schema v%d, digest %s)\n",
		revision.Document.ID,
		revision.Document.Version,
		revision.Document.SchemaVersion,
		revision.Digest,
	)
	return nil
}

func init() {
	recipeCmd.AddCommand(recipeValidateCmd)
	RootCmd.AddCommand(recipeCmd)
}
