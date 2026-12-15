package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// maxBodyRunes is the most characters GitHub accepts in a pull request's body or a comment.
const maxBodyRunes = 65_536

// truncatedNote ends a body or comment that was cut short to fit maxBodyRunes.
const truncatedNote = "\n\n---\n\n_This description was truncated to fit within GitHub's size limit._"

// checkContent checks the content doup controls before anything is sent to GitHub. headBranch is only checked when
// checkHead is set, ie: for createPr.
func checkContent(headBranch string, checkHead bool, content doupplugin.PullRequestContent) error {
	switch {
	case checkHead && strings.TrimSpace(headBranch) == "":
		return invalidInput("the head branch must not be blank")
	case strings.TrimSpace(content.BaseBranch) == "":
		return invalidInput("the base branch must not be blank")
	case strings.TrimSpace(content.Title) == "":
		return invalidInput("the title must not be blank")
	case !validMarkerValue(content.Version):
		return invalidInput(fmt.Sprintf(
			"the version %q must not be empty, hold whitespace or hold -->", content.Version))
	case !validMarkerValue(content.Fingerprint):
		return invalidInput(fmt.Sprintf(
			"the fingerprint %q must not be empty, hold whitespace or hold -->", content.Fingerprint))
	}
	return nil
}

func invalidInput(message string) error {
	return doupplugin.NewError(doupplugin.ErrInvalidInput, message, nil)
}

// prBody is the body of a pull request with content: both markers first, so they are never truncated & are always the
// first of their key, then content's body, all truncated to fit GitHub's limit. content must have been checked.
func prBody(content doupplugin.PullRequestContent) string {
	body := marker(versionKey, content.Version) + "\n" + marker(fingerprintKey, content.Fingerprint)
	if strings.TrimSpace(content.Body) != "" {
		body += "\n\n" + content.Body
	}
	return truncate(body)
}

// truncate cuts text, on a character boundary, to at most maxBodyRunes characters, ending it with truncatedNote when
// it was cut.
func truncate(text string) string {
	if utf8.RuneCountInString(text) <= maxBodyRunes {
		return text
	}
	keep := maxBodyRunes - utf8.RuneCountInString(truncatedNote)
	end := 0
	for i := range text {
		if keep == 0 {
			end = i
			break
		}
		keep--
	}
	return text[:end] + truncatedNote
}
