package tests

import (
	"context"
	"log/slog"

	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
)

// pin is the README's usage snippet, kept here so it always compiles.
func pin(ctx context.Context, logger *slog.Logger) (string, string, error) {
	// One client per run, shared by every goroutine: it reuses connections & each repository's authentication.
	client := doupregistry.New(doupregistry.Options{Logger: logger, UserAgent: "doup/1.2.3"})

	// Every tag, across every page.
	tags, err := client.ListTags(ctx, "ghcr.io/brad-jones/doup-openspec/ecosystem-bun")
	if err != nil {
		return "", "", err
	}

	// ...pick one, eg: with doup_config's `Range.HighestMatchingTag(tags)`...
	tag := tags[len(tags)-1]

	// The digest `image@digest` pins: the image index's for a multi-platform image.
	digest, err := client.Resolve(ctx, "ghcr.io/brad-jones/doup-openspec/ecosystem-bun", tag)
	if err != nil {
		return "", "", err
	}
	return tag, digest, nil
}

func Example() {
	_ = pin
}
