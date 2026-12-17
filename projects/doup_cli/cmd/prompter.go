package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// errCancelled is a question cancelled with Ctrl+C or Esc, or asked once the context was done (eg: by a signal).
var errCancelled = errors.New("cancelled")

// choice is an option of a select.
type choice struct {
	value, label, hint string
}

// inputQuestion is a question answered by typing.
type inputQuestion struct {
	title string
	// def is the answer given by submitting nothing, shown pre-filled.
	def string
	// placeholder is shown, faint, while there's no answer & no def.
	placeholder string
	// validate checks an answer, asking again with its error.
	validate func(string) error
}

// prompter asks questions & shows messages, on stderr. A cancelled question returns errCancelled.
type prompter interface {
	confirm(ctx context.Context, title string, def bool) (bool, error)
	selectOne(ctx context.Context, title string, options []choice, def string) (string, error)
	selectMany(ctx context.Context, title string, options []choice, defs []string,
		validate func([]string) error) ([]string, error)
	input(ctx context.Context, question inputQuestion) (string, error)
	// password asks for a hidden answer, which may be empty.
	password(ctx context.Context, title string) (string, error)

	note(title, body string)
	info(message string)
	warn(message string)
	success(message string)
	errorf(format string, args ...any)

	// spin shows title with a spinner while fn runs with ctx, always waiting for fn to return, & returns whether ctx
	// was done by then, & fn's error.
	spin(ctx context.Context, title string, fn func(context.Context) error) (interrupted bool, err error)
}

// maskedPrompter masks every secret doup knows of in what it shows.
type maskedPrompter struct {
	prompter
	secrets *secrets
}

func (p maskedPrompter) note(title, body string) {
	p.prompter.note(p.secrets.mask(title), p.secrets.mask(body))
}
func (p maskedPrompter) info(message string)    { p.prompter.info(p.secrets.mask(message)) }
func (p maskedPrompter) warn(message string)    { p.prompter.warn(p.secrets.mask(message)) }
func (p maskedPrompter) success(message string) { p.prompter.success(p.secrets.mask(message)) }

func (p maskedPrompter) errorf(format string, args ...any) {
	p.prompter.errorf("%s", p.secrets.mask(fmt.Sprintf(format, args...)))
}

var (
	styleInfo    = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleWarning = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleNote    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
)

// spinnerFrames are drawn in turn, one every spinnerInterval.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const spinnerInterval = 80 * time.Millisecond

// huhPrompter asks each question as a huh form of its own, reading in & drawing on out, a terminal.
type huhPrompter struct {
	in  io.Reader
	out io.Writer
	// messages are written to w, in profile's colors.
	w      io.Writer
	keymap *huh.KeyMap
}

func newHuhPrompter(in io.Reader, out io.Writer, profile colorprofile.Profile) *huhPrompter {
	keymap := huh.NewDefaultKeyMap()
	// huh only quits on ctrl+c, & Esc would otherwise only clear a select's filter.
	keymap.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"))
	// Every select holds a few options, so filtering is off: a binding without keys never matches.
	for _, binding := range []*key.Binding{
		&keymap.Select.Filter, &keymap.Select.SetFilter, &keymap.Select.ClearFilter,
		&keymap.MultiSelect.Filter, &keymap.MultiSelect.SetFilter, &keymap.MultiSelect.ClearFilter,
	} {
		*binding = key.NewBinding(key.WithDisabled())
	}
	return &huhPrompter{
		in: in, out: out, w: &colorprofile.Writer{Forward: out, Profile: profile}, keymap: keymap,
	}
}

// run asks field as a form of its own.
func (p *huhPrompter) run(ctx context.Context, field huh.Field) error {
	if ctx.Err() != nil {
		return errCancelled
	}
	err := huh.NewForm(huh.NewGroup(field)).
		WithInput(p.in).
		WithOutput(p.out).
		WithKeyMap(p.keymap).
		WithShowHelp(true).
		RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) || ctx.Err() != nil {
		return errCancelled
	}
	return err
}

func (p *huhPrompter) confirm(ctx context.Context, title string, def bool) (bool, error) {
	answer := def
	err := p.run(ctx, huh.NewConfirm().Title(title).Value(&answer))
	return answer, err
}

func (p *huhPrompter) selectOne(ctx context.Context, title string, options []choice, def string) (string, error) {
	answer := def
	err := p.run(ctx, huh.NewSelect[string]().Title(title).Options(huhOptions(options)...).Value(&answer))
	return answer, err
}

func (p *huhPrompter) selectMany(ctx context.Context, title string, options []choice, defs []string,
	validate func([]string) error,
) ([]string, error) {
	answer := append([]string(nil), defs...)
	// Without a height, huh sizes the options to fit beside the title, hiding them all when there's only one.
	field := huh.NewMultiSelect[string]().Title(title).Options(huhOptions(options)...).Filterable(false).
		Height(len(options) + 2).Value(&answer)
	if validate != nil {
		field = field.Validate(validate)
	}
	err := p.run(ctx, field)
	return answer, err
}

func huhOptions(options []choice) []huh.Option[string] {
	out := make([]huh.Option[string], len(options))
	for i, option := range options {
		label := option.label
		if option.hint != "" {
			label += " " + styleFaint.Render("("+option.hint+")")
		}
		out[i] = huh.NewOption(label, option.value)
	}
	return out
}

func (p *huhPrompter) input(ctx context.Context, question inputQuestion) (string, error) {
	answer := question.def
	field := huh.NewInput().Title(question.title).Placeholder(question.placeholder).Value(&answer)
	if question.validate != nil {
		field = field.Validate(question.validate)
	}
	err := p.run(ctx, field)
	return answer, err
}

func (p *huhPrompter) password(ctx context.Context, title string) (string, error) {
	var answer string
	err := p.run(ctx, huh.NewInput().Title(title).EchoMode(huh.EchoModePassword).Value(&answer))
	return answer, err
}

func (p *huhPrompter) note(title, body string) {
	_, _ = fmt.Fprintln(p.w, styleRepo.Render(title)+"\n"+styleNote.Render(body))
}

func (p *huhPrompter) info(message string)    { p.line(styleInfo, "●", message) }
func (p *huhPrompter) warn(message string)    { p.line(styleWarning, "▲", message) }
func (p *huhPrompter) success(message string) { p.line(styleDone, "◆", message) }

func (p *huhPrompter) errorf(format string, args ...any) {
	p.line(styleFailed, "■", fmt.Sprintf(format, args...))
}

// line writes message after a styled symbol, indenting any further lines under the first.
func (p *huhPrompter) line(style lipgloss.Style, symbol, message string) {
	message = strings.ReplaceAll(message, "\n", "\n  ")
	_, _ = fmt.Fprintf(p.w, "%s %s\n", style.Render(symbol), message)
}

// spin draws its own frames rather than using huh's spinner, which runs bubbletea & so puts the terminal in raw mode:
// Ctrl+C would then be a key press, returning straight away without cancelling or waiting for fn. Left as it is, the
// terminal turns Ctrl+C into a signal, which cancels ctx (see notifyContext), & fn is always waited for.
func (p *huhPrompter) spin(ctx context.Context, title string, fn func(context.Context) error) (bool, error) {
	done := make(chan error, 1)
	go func() { done <- fn(ctx) }()
	ticker := time.NewTicker(spinnerInterval)
	defer ticker.Stop()
	cancelled := ctx.Done()
	for frame := 0; ; frame++ {
		_, _ = fmt.Fprintf(p.w, "\r\x1b[K%s %s", styleInfo.Render(spinnerFrames[frame%len(spinnerFrames)]), title)
		select {
		case err := <-done:
			_, _ = fmt.Fprint(p.w, "\r\x1b[K")
			return ctx.Err() != nil, err
		case <-cancelled:
			cancelled = nil
			title += " " + styleFaint.Render("(stopping)")
		case <-ticker.C:
		}
	}
}
