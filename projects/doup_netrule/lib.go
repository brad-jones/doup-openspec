// Package doupnetrule is the grammar of a network rule: how a destination is written in an allow list, a deny list or
// a secret's hosts. See README.md.
package doupnetrule

import "github.com/brad-jones/doup-openspec/projects/doup_netrule/src"

// Rule is a parsed network rule, see ParseRule.
type Rule = src.Rule

// RuleError is why a rule could not be parsed. It names the rule & the reason.
type RuleError = src.RuleError

// ParseRule parses a network rule, normalizing its case & any trailing dot.
func ParseRule(entry string) (Rule, error) { return src.ParseRule(entry) }
