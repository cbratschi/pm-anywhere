package desktop

import (
    "fmt"
    "strconv"
    "strings"
)

// ApplicationChoice describes a host application-picker row. The key is
// returned literally; the caller resolves it to a trusted launch command.
type ApplicationChoice struct {
    Key, Name, Detail string
}

// SelectApplication shows the native launcher and returns a selected key
// or a user-selected program path. Cancel returns empty strings.
func SelectApplication(choices []ApplicationChoice) (key, file string, err error) {
    if err = initialize(); err != nil {
        return "", "", err
    }

    words := []string{"applicationPicker"}

    for _, choice := range choices {
        words = append(words, choice.Key, choice.Name, choice.Detail)
    }

    result, err := evalWords(words...)

    if err != nil {
        return "", "", err
    }

    if result == "cancel" {
        return "", "", nil
    }

    if path, ok := strings.CutPrefix(result, "file "); ok {
        return "", path, nil
    }

    if _, e := strconv.Atoi(result); e != nil {
        return "", "", fmt.Errorf("invalid native launcher selection")
    }

    for index, choice := range choices {
        if result == strconv.Itoa(index) {
            return choice.Key, "", nil
        }
    }

    return "", "", fmt.Errorf("unknown native launcher selection")
}
