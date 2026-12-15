package src

import (
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testVars(name string) (string, bool) {
	value, ok := map[string]string{
		"TOKEN":      "abc",
		"EMPTY":      "",
		"SELF_REF":   "${env:TOKEN}",
		"SECRET_REF": "x${secret:token}",
	}[name]
	return value, ok
}

func resolvedValue(t *testing.T, value any) (any, error) {
	t.Helper()
	return resolveRefs(value, vars{lookup: testVars}, false)
}

func TestResolvesReferencesAnywhereInAnyStringValue(t *testing.T) {
	value, err := resolvedValue(t, map[string]any{
		"a":            "${env:TOKEN}",
		"b":            []any{"x-${env:TOKEN}-y", map[string]any{"c": "${env:TOKEN}${env:TOKEN}"}},
		"${env:TOKEN}": 1.0,
		"d":            true,
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"a": "abc", "b": []any{"x-abc-y", map[string]any{"c": "abcabc"}}, "${env:TOKEN}": 1.0, "d": true,
	}, value)
}

func TestDefaultsApplyWhenUnsetOrEmpty(t *testing.T) {
	for text, expected := range map[string]string{
		"${env:NOPE:-fallback}":  "fallback",
		"${env:EMPTY:-fallback}": "fallback",
		"${env:TOKEN:-fallback}": "abc",
		"${env:NOPE:-}":          "",
		"${env:NOPE:-a:-b}":      "a:-b",
		"${env:EMPTY}":           "",
	} {
		value, err := resolvedValue(t, text)
		require.NoError(t, err, text)
		assert.Equal(t, expected, value, text)
	}
}

func TestOtherDollarSyntaxIsLeftAlone(t *testing.T) {
	for _, text := range []string{
		"${{ secrets.X }}", "${FOO}", "$env:FOO", "a$b", "$", "$$", "${ env:TOKEN}", "${ENV:TOKEN}",
	} {
		value, err := resolvedValue(t, text)
		require.NoError(t, err, text)
		assert.Equal(t, text, value)
	}
}

func TestEscapedReferencesAreLiteral(t *testing.T) {
	value, err := resolvedValue(t, "$${env:TOKEN} ${env:TOKEN}")
	require.NoError(t, err)
	assert.Equal(t, "${env:TOKEN} abc", value)
}

func TestValuesAreNotRescanned(t *testing.T) {
	value, err := resolvedValue(t, "${env:SELF_REF}")
	require.NoError(t, err)
	assert.Equal(t, "${env:TOKEN}", value)
}

func TestUnsetVarsAreAnErrorNamingWhere(t *testing.T) {
	_, err := resolvedValue(t, map[string]any{"repos": []any{map[string]any{"a/b~c": "${env:NOPE}"}}})
	var unset *UnsetEnvVarError
	require.ErrorAs(t, err, &unset)
	assert.Equal(t, &UnsetEnvVarError{Name: "NOPE", Pointer: "/repos/0/a~1b~0c"}, unset)
}

func TestMalformedReferencesAreAnError(t *testing.T) {
	for _, text := range []string{"${env:TOKEN", "${env:}", "${env:1X}", "${env:A-B}", "${env::-x}", "${env:A B}"} {
		_, err := resolvedValue(t, map[string]any{"a": text})
		var invalid *InvalidInterpolationError
		require.ErrorAs(t, err, &invalid, text)
		assert.Equal(t, "/a", invalid.Pointer)
		assert.NotContains(t, err.Error(), text)
	}
}

func TestVarsThatAreNotAllowedAreNeverRead(t *testing.T) {
	resolve := func(text string) (any, error) {
		read := []string{}
		lookup := func(name string) (string, bool) {
			read = append(read, name)
			return testVars(name)
		}
		value, err := resolveRefs(
			text,
			vars{lookup: lookup, allow: func(name string) bool { return name == "EMPTY" }},
			false,
		)
		assert.NotContains(t, read, "TOKEN")
		return value, err
	}
	value, err := resolve("${env:EMPTY}")
	require.NoError(t, err)
	assert.Equal(t, "", value)

	value, err = resolve("${env:TOKEN:-fallback}")
	require.NoError(t, err)
	assert.Equal(t, "fallback", value)

	_, err = resolve("${env:TOKEN}")
	var notAllowed *EnvVarNotAllowedError
	require.ErrorAs(t, err, &notAllowed)
	assert.Equal(t, "TOKEN", notAllowed.Name)
}

func TestCheckValidatesSyntaxWithoutResolving(t *testing.T) {
	value := map[string]any{"a": "${env:NOPE}", "b": "$${env:X}"}
	require.NoError(t, checkRefs(value))
	assert.Equal(t, map[string]any{"a": "${env:NOPE}", "b": "$${env:X}"}, value)

	var invalid *InvalidInterpolationError
	assert.ErrorAs(t, checkRefs(map[string]any{"a": "${env:"}), &invalid)
}

func TestSecretRefsInEnvValuesAreEscapedWhenAsked(t *testing.T) {
	value, err := resolveRefs("${env:SECRET_REF}", vars{lookup: testVars}, true)
	require.NoError(t, err)
	assert.Equal(t, "x$${secret:token}", value)

	value, err = resolveRefs("${env:SECRET_REF} ${secret:a}", vars{lookup: testVars}, false)
	require.NoError(t, err)
	assert.Equal(t, "x${secret:token} ${secret:a}", value)
}

func TestSecretRefsAreReplacedByNameAndPointer(t *testing.T) {
	var seen []string
	value, err := replaceSecretRefs(
		map[string]any{"a": "Bearer ${secret:token}", "b": []any{"$${secret:literal}", "${secret:x_1}${secret:token}"}},
		"/with",
		func(name, pointer string) (string, error) {
			seen = append(seen, name+"@"+pointer)
			return "<" + name + ">", nil
		},
	)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"a": "Bearer <token>", "b": []any{"${secret:literal}", "<x_1><token>"}}, value)
	assert.Equal(t, []string{"token@/with/a", "x_1@/with/b/1", "token@/with/b/1"}, seen)
}

// secretRefsValue is a plugin's With with several references per string, nested at every depth, & escapes.
func secretRefsValue() map[string]any {
	return map[string]any{
		"auth":    "Bearer ${secret:token}",
		"pair":    "${secret:user}:${secret:pass}@${secret:user}",
		"escaped": "$${secret:literal} & ${secret:token}",
		"n":       float64(3),
		"b":       true,
		"nested":  map[string]any{"list": []any{"x", "${secret:deep}", map[string]any{"y": "${secret:deeper}"}}},
	}
}

func TestSecretRefNamesAreSortedAndUnique(t *testing.T) {
	value := secretRefsValue()
	assert.Equal(t, []string{"deep", "deeper", "pass", "token", "user"}, SecretRefNames(value))
	assert.Equal(t, secretRefsValue(), value, "the argument is not changed")
	assert.Empty(t, SecretRefNames(map[string]any{"a": "$${secret:escaped}", "b": 1}))
	assert.Empty(t, SecretRefNames(nil))
	assert.Equal(t, []string{"a"}, SecretRefNames("${secret:a} ${secret:Bad} ${secret:b}"),
		"a malformed reference ends the search of its string")
}

func TestReplaceSecretRefsReplacesEveryReferenceInACopy(t *testing.T) {
	value := secretRefsValue()
	replaced, err := ReplaceSecretRefs(value, func(name string) (string, error) { return "<" + name + ">", nil })
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"auth":    "Bearer <token>",
		"pair":    "<user>:<pass>@<user>",
		"escaped": "${secret:literal} & <token>",
		"n":       float64(3),
		"b":       true,
		"nested":  map[string]any{"list": []any{"x", "<deep>", map[string]any{"y": "<deeper>"}}},
	}, replaced)
	assert.Equal(t, secretRefsValue(), value, "the argument is not changed")
}

func TestReplaceSecretRefsReturnsTheErrorOfReplace(t *testing.T) {
	failed := errors.New("no placeholder")
	value := secretRefsValue()
	_, err := ReplaceSecretRefs(value, func(name string) (string, error) {
		if name == "deeper" {
			return "", failed
		}
		return "x", nil
	})
	assert.ErrorIs(t, err, failed)
	assert.Same(t, failed, err, "returned as is")
	assert.Equal(t, secretRefsValue(), value, "the argument is not changed, even on failure")

	_, err = ReplaceSecretRefs(map[string]any{"a": []any{"${secret:Bad}"}}, func(string) (string, error) {
		return "x", nil
	})
	var invalid *InvalidInterpolationError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "/a/0", invalid.Pointer)
}

func TestSecretRefFunctionsAreSafeToCallConcurrently(t *testing.T) {
	value := secretRefsValue()
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			placeholder := string(rune('a' + i))
			replaced, err := ReplaceSecretRefs(value, func(string) (string, error) { return placeholder, nil })
			assert.NoError(t, err)
			assert.Equal(t, "Bearer "+placeholder, replaced.(map[string]any)["auth"])
			assert.Len(t, SecretRefNames(value), 5)
		})
	}
	wg.Wait()
	assert.Equal(t, secretRefsValue(), value, "the argument is not changed")
}

func TestMalformedSecretRefsAreAnError(t *testing.T) {
	for _, text := range []string{"${secret:token", "${secret:}", "${secret:Token}", "${secret:1x}", "${secret:a-b}"} {
		err := checkSecretRefs(map[string]any{"a": text}, "/with")
		var invalid *InvalidInterpolationError
		require.ErrorAs(t, err, &invalid, text)
		assert.Equal(t, "/with/a", invalid.Pointer)
	}
	assert.NoError(t, checkSecretRefs(map[string]any{"a": "${secret:ok} $${secret:Not-Checked"}, ""))
}
