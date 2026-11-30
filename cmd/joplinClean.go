package cmd

import (
	"fmt"
	"strings"

	"github.com/maxencetholomier/knowledge/internal/files"
	"github.com/maxencetholomier/knowledge/internal/joplin"

	"github.com/spf13/cobra"
)

var joplinCleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Clean notes in Joplin that are not present locally",
	Long:  `Remove notes from Joplin that do not have corresponding local files in the knowledge base.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		scanner := files.NewScanner(DirZet).WithExtensions("md")
		localFiles, err := scanner.ListFiles()
		if err != nil {
			return fmt.Errorf("failed to scan local files: %w", err)
		}

		localTimestamps := files.GetTimestamps(localFiles)

		query := joplin.GetQuery{Fields: []string{"title"}}
		joplinNotes, err := joplin.GetNotes(query)
		if err != nil {
			return fmt.Errorf("failed to get Joplin notes: %w", err)
		}

		notesToDelete := collectNotesToDelete(joplinNotes, localTimestamps)

		notesToDelete, err = selectNotesToClean(notesToDelete)
		if err != nil || len(notesToDelete) == 0 {
			return err
		}

		return deleteJoplinNotes(notesToDelete)
	},
}

func deleteJoplinNotes(notes []joplin.Note) error {
	fmt.Printf("\nDeleting %d notes from Joplin...\n", len(notes))

	deletedCount := 0
	for _, note := range notes {
		displayName := note.Title
		if displayName == "" {
			displayName = "untitled note"
		}

		if err := joplin.DeleteNote(note.ID); err != nil {
			fmt.Printf("✗ Failed to delete \"%s\": %v\n", displayName, err)
		} else {
			fmt.Printf("✓ Deleted \"%s\"\n", displayName)
			deletedCount++
		}
	}

	fmt.Printf("\nCleaning completed. Deleted %d notes from Joplin.\n", deletedCount)
	return nil
}

func selectNotesToClean(notes []joplin.Note) ([]joplin.Note, error) {
	if len(notes) == 0 {
		fmt.Println("No notes to clean from Joplin.")
		return nil, nil
	}

	fmt.Printf("Found %d notes in Joplin that are not present locally:\n", len(notes))
	var lines []string
	for _, note := range notes {
		lines = append(lines, cleanLine(note))
	}
	printBullets(lines)

	selected, err := selectItems("Do you want to delete these notes from Joplin?", notes, lines)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		fmt.Println("Operation cancelled.")
	}
	return selected, nil
}

func cleanLine(note joplin.Note) string {
	filename := joplin.IdToFilename(note.ID)
	switch {
	case filename != "" && note.Title != "":
		return strings.Split(filename, ".")[0] + " - " + note.Title
	case filename != "":
		return strings.Split(filename, ".")[0] + " (no title)"
	case note.Title != "":
		return note.Title + " (unrecognized ID format)"
	default:
		return note.ID + " (no title, unrecognized ID format)"
	}
}

func collectNotesToDelete(joplinNotes []joplin.Note, localTimestamps []string) []joplin.Note {
	var notesToDelete []joplin.Note

	for _, joplinNote := range joplinNotes {
		filename := joplin.IdToFilename(joplinNote.ID)
		if filename != "" {
			noteTimestamp := strings.Split(filename, ".")[0]
			if len(noteTimestamp) == 14 {
				found := false
				for _, localTimestamp := range localTimestamps {
					if noteTimestamp == localTimestamp {
						found = true
						break
					}
				}
				if !found {
					notesToDelete = append(notesToDelete, joplinNote)
				}
			} else {
				notesToDelete = append(notesToDelete, joplinNote)
			}
		} else {
			notesToDelete = append(notesToDelete, joplinNote)
		}
	}

	return notesToDelete
}

func init() {
	joplinCmd.AddCommand(joplinCleanCmd)
}
