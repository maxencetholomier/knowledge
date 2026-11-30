package prompt

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

var reader = bufio.NewReader(os.Stdin)

func Ask(question, choices string) (string, error) {
	fmt.Printf("%s (%s): ", question, choices)

	line, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("failed to read input: %w", err)
	}

	return strings.ToLower(strings.TrimSpace(line)), nil
}
