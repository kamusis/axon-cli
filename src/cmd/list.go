package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kamusis/axon-cli/internal/config"
	"github.com/kamusis/axon-cli/internal/vendor"
	"github.com/spf13/cobra"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List local items in the Hub grouped by category",
	Long: `Scan the local Hub repo and print items grouped by category.

Categories are discovered from standard Hub directories present in the local
repo (skills, workflows, commands, rules) combined with any additional directory
or file target sources defined in axon.yaml. For each category, all immediate
children are listed by name — subdirectories for folder-based categories
like skills, or files for flat categories like workflows and commands.
No details are shown; use 'axon inspect <name>' for that.

Example:
  axon list`,
	Args: cobra.NoArgs,
	RunE: runList,
}

func init() {
	rootCmd.AddCommand(listCmd)
}

// itemInfo holds the name of an item and whether it is a directory or vendor.
type itemInfo struct {
	Name     string
	IsDir    bool
	IsVendor bool
}

// categoryItems holds a category label and its discovered items.
type categoryItems struct {
	Label string
	Items []itemInfo
}

// listItems discovers unique categories from existing standard Hub directories
// plus directory-type cfg.Targets (via cfg.EffectiveContentRoots), and scans
// each source directory for immediate children. File-type targets are collected
// separately and returned as a single "files" category at the end.
func listItems(cfg *config.Config) []categoryItems {
	var result []categoryItems

	for _, src := range cfg.EffectiveContentRoots() {
		label := filepath.Base(src)
		sourceDir := filepath.Join(cfg.RepoPath, src)

		entries, err := os.ReadDir(sourceDir)
		var items []itemInfo
		if err == nil {
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, ".") {
					continue // skip hidden entries
				}
				isVendor := false
				if e.IsDir() {
					if prov, _ := vendor.ReadProvenance(filepath.Join(sourceDir, name)); prov != nil {
						isVendor = true
					}
				}
				items = append(items, itemInfo{
					Name:     name,
					IsDir:    e.IsDir(),
					IsVendor: isVendor,
				})
			}
		}
		// Always include the category, even if empty or source dir missing.
		result = append(result, categoryItems{Label: label, Items: items})
	}

	seenFiles := make(map[string]bool)
	var fileItems []itemInfo
	for _, t := range cfg.Targets {
		if !t.IsFile() {
			continue
		}
		src := strings.TrimSpace(t.Source)
		if src == "" || seenFiles[src] {
			continue
		}
		seenFiles[src] = true
		fileItems = append(fileItems, itemInfo{Name: filepath.Base(src), IsDir: false})
	}

	if len(fileItems) > 0 {
		result = append(result, categoryItems{Label: "files", Items: fileItems})
	}
	return result
}

func runList(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("cannot load config: %w\nRun 'axon init' first.", err)
	}

	cats := listItems(cfg)
	if len(cats) == 0 {
		printWarn("", "No content categories found in Hub or axon.yaml.")
		return nil
	}

	printSection("Local Inventory")
	titler := cases.Title(language.Und)

	for _, cat := range cats {
		printBullet(titler.String(cat.Label))
		if len(cat.Items) == 0 {
			printMiss("", "(empty)")
		} else {
			for _, item := range cat.Items {
				if item.IsDir {
					if item.IsVendor {
						printDir(item.Name + " [vendor]")
					} else {
						printDir(item.Name)
					}
				} else {
					printItem(item.Name)
				}
			}
		}
	}
	return nil
}
