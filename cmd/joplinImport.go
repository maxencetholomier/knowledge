package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/maxencetholomier/knowledge/internal/files"
	"github.com/maxencetholomier/knowledge/internal/joplin"
	"github.com/maxencetholomier/knowledge/internal/utils"

	"github.com/spf13/cobra"
)

var joplinImportNotebook string

type localNote struct {
	id          string
	title       string
	body        string
	fileName    string
	fileContent string
}

var joplinImportCmd = &cobra.Command{
	Use:   "import",
	Short: "Import notes from Joplin",
	Long:  `Import notes from Joplin application into the kl knowledge base.`,
	RunE: func(cmd *cobra.Command, args []string) error {

		notebookName, notebookId, err := joplin.GetNotebookInfo(joplinImportNotebook)
		if err != nil {
			return err
		}

		query := joplin.GetQuery{Fields: []string{"title", "body"}, NotebookID: notebookId}
		joplinNotes, err := joplin.GetNotes(query)
		if err != nil {
			return err
		}

		notesToImport, err := selectNotesToImport(collectNotesToImport(joplinNotes), notebookName)
		if err != nil {
			return err
		}
		var importErr error
		if len(notesToImport) > 0 {
			importErr = errors.Join(downloadResources(notesToImport), writeNotesToFiles(notesToImport))
		}

		notesToDelete, err := collectLocalNotesInJoplinTrash()
		if err != nil {
			return errors.Join(importErr, err)
		}
		notesToDelete, err = selectLocalNotesToDelete(notesToDelete)
		if err != nil {
			return errors.Join(importErr, err)
		}
		if len(notesToDelete) > 0 {
			return errors.Join(importErr, deleteLocalNotes(notesToDelete))
		}

		return importErr
	},
}

func downloadResources(notes []localNote) error {
	failed := 0
	for _, note := range notes {
		timestamp := strings.TrimSuffix(note.fileName, ".md")
		if err := joplin.DownloadLinkedResources(note.body, timestamp, DirZet); err != nil {
			if strings.Contains(err.Error(), "404") {
				fmt.Printf("Warning: Some resources not found for %s\n", timestamp)
			} else {
				fmt.Printf("Error downloading resources for %s: %v\n", timestamp, err)
				failed++
			}
		}
	}
	return batchError(failed, len(notes), "resource downloads")
}

func writeNotesToFiles(notesToImport []localNote) error {
	fmt.Printf("\nImporting %d notes...\n", len(notesToImport))

	failed := 0
	for _, note := range notesToImport {
		if err := files.Create(DirZet+"/"+note.fileName, note.fileContent); err != nil {
			fmt.Printf("Error creating %s: %v\n", strings.TrimSuffix(note.fileName, ".md"), err)
			failed++
		}
	}

	fmt.Printf("\nImported %d notes from Joplin.\n", len(notesToImport)-failed)
	return batchError(failed, len(notesToImport), "note imports")
}

func selectNotesToImport(notesToImport []localNote, notebookName string) ([]localNote, error) {
	if len(notesToImport) == 0 {
		fmt.Println("No new notes to import from Joplin.")
		return nil, nil
	}

	if notebookName != "" {
		fmt.Printf("Will import %d new notes from notebook '%s':\n", len(notesToImport), notebookName)
	} else {
		fmt.Printf("Will import %d new notes from Joplin:\n", len(notesToImport))
	}

	var lines []string
	for _, note := range notesToImport {
		timestamp := strings.TrimSuffix(note.fileName, ".md")
		if note.title != "" {
			lines = append(lines, timestamp+" - "+note.title)
		} else {
			lines = append(lines, timestamp+" (no title)")
		}
	}

	printBullets(lines)
	selected, err := selectItems("Proceed with import?", notesToImport, lines)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		fmt.Println("Import cancelled.")
	}
	return selected, nil
}

func collectNotesToImport(notes []joplin.Note) []localNote {
	var notesToImport []localNote

	for _, note := range notes {
		fileName := joplin.IdToFilename(note.ID)
		if fileName == "" {
			fileName = utils.CreateTimestamp() + ".md"
		}
		timestamp := strings.TrimSuffix(fileName, ".md")

		if _, err := os.Stat(DirZet + "/" + fileName); os.IsNotExist(err) {
			fileContent, err := joplin.NoteToMarkdown(note.Title, note.Body, timestamp)
			if err != nil {
				fmt.Printf("Error processing %s: %v\n", timestamp, err)
				continue
			}
			notesToImport = append(notesToImport, localNote{
				id:          note.ID,
				title:       note.Title,
				body:        note.Body,
				fileName:    fileName,
				fileContent: fileContent,
			})
		}
	}

	return notesToImport
}

func collectLocalNotesInJoplinTrash() ([]localNote, error) {
	query := joplin.GetQuery{Fields: []string{"title"}, OnlyDeleted: true}
	trashed, err := joplin.GetNotes(query)
	if err != nil {
		return nil, err
	}

	var result []localNote
	for _, note := range trashed {
		fileName := joplin.IdToFilename(note.ID)
		if fileName == "" {
			continue
		}
		if _, err := os.Stat(DirZet + "/" + fileName); err == nil {
			result = append(result, localNote{fileName: fileName, title: note.Title})
		}
	}
	return result, nil
}

func selectLocalNotesToDelete(notes []localNote) ([]localNote, error) {
	if len(notes) == 0 {
		fmt.Println("No local notes to delete.")
		return nil, nil
	}

	fmt.Printf("\nFound %d local note(s) deleted in Joplin:\n", len(notes))
	var lines []string
	for _, note := range notes {
		lines = append(lines, strings.TrimSuffix(note.fileName, ".md")+" - "+note.title)
	}
	printBullets(lines)

	selected, err := selectItems("Delete these local notes?", notes, lines)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		fmt.Println("Local deletion cancelled.")
	}
	return selected, nil
}

func deleteLocalNotes(notes []localNote) error {
	fmt.Printf("\nDeleting %d local notes...\n", len(notes))
	failed := 0
	for _, note := range notes {
		if err := os.Remove(DirZet + "/" + note.fileName); err != nil {
			fmt.Printf("  ✗ Failed to delete %s: %v\n", note.fileName, err)
			failed++
		} else {
			fmt.Printf("  ✓ Deleted %s - %s\n", strings.TrimSuffix(note.fileName, ".md"), note.title)
		}
	}
	fmt.Printf("\nDeleted %d local notes.\n", len(notes)-failed)
	return batchError(failed, len(notes), "deletions")
}

func init() {
	joplinImportCmd.Flags().StringVarP(&joplinImportNotebook, "notebook", "n", "",
		"specify the notebook to import notes from")
	joplinCmd.AddCommand(joplinImportCmd)
}
