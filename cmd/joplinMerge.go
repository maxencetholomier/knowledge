package cmd

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/maxencetholomier/knowledge/internal/files"
	"github.com/maxencetholomier/knowledge/internal/joplin"
	"github.com/maxencetholomier/knowledge/internal/merge"

	"github.com/spf13/cobra"
)

var joplinMergeNotebook string
var joplinMergeShowDiff bool
var joplinMergeForceLocal bool
var joplinMergeForceJoplin bool

type mergeAction struct {
	action       merge.Direction
	fileContent  string
	fileName     string
	fileUpdate   time.Time
	joplinBody   string
	joplinTitle  string
	joplinUpdate time.Time
}

var joplinMergeCmd = &cobra.Command{
	Use:   "merge",
	Short: "Merge notes with Joplin bidirectionally",
	Long: `Synchronize notes between the knowledge base and Joplin by merging changes
bidirectionally based on modification timestamps.

IMPORTANT: The merge process uses modification timestamps to determine which version is newer.
The newest version will be preserved and the older version will be overwritten.
If you have modified the same note both locally and in the cloud, there is no conflict resolution -
data loss may occur as the older version will be replaced by the newer one.`,
	RunE: func(cmd *cobra.Command, args []string) error {

		if joplinMergeForceLocal && joplinMergeForceJoplin {
			return fmt.Errorf("--force-local and --force-joplin are mutually exclusive")
		}

		forceAction := merge.None
		if joplinMergeForceLocal {
			forceAction = merge.Push
		} else if joplinMergeForceJoplin {
			forceAction = merge.Pull
		}

		notebookName, notebookId, err := joplin.GetNotebookInfo(joplinMergeNotebook)
		if err != nil {
			return err
		}

		query := joplin.GetQuery{Fields: []string{"title", "body", "updated_time"}, NotebookID: notebookId}
		joplinNotes, err := joplin.GetNotes(query)
		if err != nil {
			return err
		}

		mergeActions, err := getMergeActions(joplinNotes, forceAction)
		if err != nil {
			return err
		}

		if len(mergeActions) == 0 {
			fmt.Println("No notes need synchronization - all notes are up to date.")
			return nil
		}

		mergeActions, err = selectMergeActions(mergeActions, notebookName)
		if err != nil || len(mergeActions) == 0 {
			return err
		}

		return applyMergeActions(mergeActions, notebookId)
	},
}

func applyMergeActions(mergeActions []mergeAction, notebookId string) error {
	fmt.Printf("\nSynchronizing %d notes...\n", len(mergeActions))

	failed := 0
	for _, action := range mergeActions {
		var err error
		if action.action == merge.Pull {
			err = pullFromJoplin(action)
		} else {
			err = pushToJoplin(action, notebookId)
		}
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			failed++
		}
	}
	fmt.Printf("\nSynchronized %d notes.\n", len(mergeActions)-failed)
	return batchError(failed, len(mergeActions), "synchronizations")
}

func pullFromJoplin(action mergeAction) error {
	fileContent := "# " + action.joplinTitle + "\n\n" + joplin.StripLeadingHeading(action.joplinBody)
	if err := files.Create(DirZet+"/"+action.fileName, joplin.ReplaceIdsToLink(fileContent)); err != nil {
		return fmt.Errorf("pulling %s: %w", action.fileName, err)
	}
	return nil
}

func pushToJoplin(action mergeAction, notebookId string) error {
	body, err := os.ReadFile(DirZet + "/" + action.fileName)
	if err != nil {
		return fmt.Errorf("reading %s: %w", action.fileName, err)
	}

	if err := joplin.SendResourceFromBody(string(body), DirZet); err != nil {
		return fmt.Errorf("posting resources for %s: %w", action.fileName, err)
	}

	query := joplin.WriteQuery{Method: joplin.PUT, FileName: action.fileName, DirZet: DirZet, NotebookId: notebookId}
	if err := joplin.Send(query); err != nil {
		return fmt.Errorf("pushing %s: %w", action.fileName, err)
	}
	return nil
}

func getMergeActions(joplinNotes []joplin.Note, forceAction merge.Direction) ([]mergeAction, error) {
	fileTimestamps, err := files.GetLastUpdates(DirZet)
	if err != nil {
		return nil, err
	}

	var mergeActions []mergeAction
	for _, note := range joplinNotes {
		fileName := joplin.IdToFilename(note.ID)
		if fileName == "" {
			continue
		}

		action := mergeAction{
			fileName:     fileName,
			joplinTitle:  note.Title,
			fileUpdate:   fileTimestamps[fileName],
			joplinUpdate: note.UpdatedTime,
			joplinBody:   note.Body,
		}

		fileContent, readErr := os.ReadFile(DirZet + "/" + fileName)
		localMissing := readErr != nil || action.fileUpdate.IsZero()
		action.fileContent = strings.TrimSpace(string(fileContent))

		switch {
		case forceAction == merge.Push && localMissing:
			continue
		case readErr != nil:
			action.action = merge.Pull
		default:
			action.action = merge.Decide(
				action.fileContent, joplinNoteAsLocal(note.Title, note.Body),
				action.fileUpdate, action.joplinUpdate, forceAction,
			)
		}

		if action.action != merge.None {
			mergeActions = append(mergeActions, action)
		}
	}

	return mergeActions, nil
}

func printMergeAction(action mergeAction) {
	joplinAsLocal := joplinNoteAsLocal(action.joplinTitle, action.joplinBody)

	var arrow, direction string
	var updateTime time.Time
	var diffFrom, diffTo string

	if action.action == merge.Pull {
		arrow, direction = "←", "pull from Joplin"
		updateTime = action.joplinUpdate
		diffFrom, diffTo = action.fileContent, joplinAsLocal
	} else if action.action == merge.Push {
		arrow, direction = "→", "push to Joplin"
		updateTime = action.fileUpdate
		diffFrom, diffTo = joplinAsLocal, action.fileContent
	}

	fmt.Printf("  %s %s - %s (%s, updated %s)\n",
		arrow, action.fileName[:14], action.joplinTitle, direction, updateTime.Format("2006-01-02 15:04"))
	if joplinMergeShowDiff && action.fileContent != "" {
		fmt.Printf("    Changes:\n")
		merge.PrintDiff(os.Stdout, diffFrom, diffTo, 5)
	}
}

func mergeLine(action mergeAction) string {
	direction := "push to Joplin"
	if action.action == merge.Pull {
		direction = "pull from Joplin"
	}
	return action.fileName[:14] + " - " + action.joplinTitle + " (" + direction + ")"
}

func selectMergeActions(mergeActions []mergeAction, notebookName string) ([]mergeAction, error) {
	fmt.Printf("Will synchronize %d notes:\n", len(mergeActions))

	pullCount := 0
	pushCount := 0

	for _, action := range mergeActions {
		printMergeAction(action)
		if action.action == merge.Pull {
			pullCount++
		} else if action.action == merge.Push {
			pushCount++
		}
	}

	fmt.Printf("\nSummary: %d notes to pull from Joplin, %d notes to push to Joplin\n", pullCount, pushCount)
	if pushCount > 0 && notebookName != "" {
		fmt.Printf("Notes pushed to Joplin will be moved to notebook '%s'\n", notebookName)
	}

	var lines []string
	for _, action := range mergeActions {
		lines = append(lines, mergeLine(action))
	}
	selected, err := selectItems("Proceed with synchronization?", mergeActions, lines)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		fmt.Println("Synchronization cancelled.")
	}
	return selected, nil
}

func init() {
	joplinMergeCmd.Flags().StringVarP(&joplinMergeNotebook, "notebook", "n", "",
		"specify the notebook to move local notes to when pushing to Joplin")
	joplinMergeCmd.Flags().BoolVar(&joplinMergeShowDiff, "diff", false, "show diff of changes for each file")
	joplinMergeCmd.Flags().BoolVar(&joplinMergeForceLocal, "force-local", false,
		"push all notes from local to Joplin, ignoring timestamps")
	joplinMergeCmd.Flags().BoolVar(&joplinMergeForceJoplin, "force-joplin", false,
		"pull all notes from Joplin to local, ignoring timestamps")
	joplinCmd.AddCommand(joplinMergeCmd)
}

func joplinNoteAsLocal(title, body string) string {
	return strings.TrimSpace("# " + title + "\n\n" + joplin.StripLeadingHeading(joplin.ReplaceIdsToLink(body)))
}
