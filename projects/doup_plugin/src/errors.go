package src

import (
	"errors"
	"strings"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/ecosystem"
)

// NewError returns an error of kind, one of the plugin errors, eg: ErrNotFound, to answer a call with. Its message only
// describes its own context, eg: "failed to read Cargo.toml", & is kind's message when empty. Its causes are the
// messages of cause's unwrap chain, outermost first, each without the messages of the causes it wraps.
func NewError(kind *doupjsonrpc.Error, message string, cause error) *doupjsonrpc.Error {
	if message == "" {
		message = kind.Message
	}
	out := &doupjsonrpc.Error{Code: kind.Code, Message: message}
	return out.WithData(ecosystem.PluginErrorData{Causes: Causes(cause)})
}

// Causes returns the messages of err's unwrap chain, outermost first. A message that ends with the message of the error
// it wraps, as `fmt.Errorf("...: %w", err)` makes, has that part removed, & one that adds nothing is left out. An error
// wrapping many, eg: from errors.Join, ends the chain with its whole message.
func Causes(err error) []string {
	causes := []string{}
	for err != nil {
		msg, next := err.Error(), errors.Unwrap(err)
		if next != nil {
			msg = strings.TrimSuffix(msg, ": "+next.Error())
			if msg == next.Error() {
				msg = ""
			}
		}
		if msg != "" {
			causes = append(causes, msg)
		}
		err = next
	}
	return causes
}
