package cmd

import (
	"encoding/json"
	"fmt"
	"naviserver/internal/recipes"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var recipeImportEggOut string

var recipeCmd = &cobra.Command{
	Use:   "recipe",
	Short: "Validate game recipes and convert Pterodactyl/Pelican eggs offline",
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

var recipeImportEggCmd = &cobra.Command{
	Use:   "import-egg <file.json|yaml>",
	Short: "Convert a Pterodactyl or Pelican egg file into a Game Recipe v2 draft locally",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleRecipeImportEgg(args[0], strings.TrimSpace(recipeImportEggOut))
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

func handleRecipeImportEgg(filePath, outPath string) error {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return newValidationError(fmt.Sprintf("could not read egg file: %v", err))
	}

	format := ""
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".json":
		format = "json"
	case ".yaml", ".yml":
		format = "yaml"
	}

	result, err := recipes.ConvertEgg(string(raw), format)
	if err != nil {
		return newValidationError(fmt.Sprintf("egg conversion failed: %v", err))
	}

	if outPath != "" {
		encoded, err := json.MarshalIndent(result.Recipe, "", "  ")
		if err != nil {
			return err
		}
		encoded = append(encoded, '\n')
		if err := os.WriteFile(outPath, encoded, 0600); err != nil {
			return fmt.Errorf("failed to write recipe output to %s: %w", outPath, err)
		}
		if isJSONOutput() {
			return printJSON(map[string]any{
				"written":          outPath,
				"warnings":         result.Warnings,
				"converted_fields": result.ConvertedFields,
			})
		}
		for _, w := range result.Warnings {
			fmt.Fprintln(os.Stderr, "Warning:", w)
		}
		fmt.Printf("Wrote converted Game Recipe v2 draft to %s\n", outPath)
		return nil
	}

	if isJSONOutput() {
		return printJSON(result)
	}

	for _, w := range result.Warnings {
		fmt.Fprintln(os.Stderr, "Warning:", w)
	}
	return printJSON(result.Recipe)
}

func init() {
	recipeImportEggCmd.Flags().StringVar(&recipeImportEggOut, "out", "", "Write converted recipe JSON to a file")
	recipeCmd.AddCommand(recipeValidateCmd)
	recipeCmd.AddCommand(recipeImportEggCmd)
	RootCmd.AddCommand(recipeCmd)
}
