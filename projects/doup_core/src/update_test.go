package src

import (
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	"github.com/stretchr/testify/assert"
)

// A repo without auth of its own uses the shared auth for its transport, see TestSharedHTTPSAuth in tests/.
func TestRepoAuth(t *testing.T) {
	bot := &doupconfig.DoupBotConfigFile{Auth: &doupconfig.DoupBotAuth{
		HTTPS: &doupconfig.HTTPSAuth{User: "x-access-token", Pass: "token"},
		SSH:   &doupconfig.SSHAuth{Key: "key"},
	}}
	https := doupconfig.DoupBotRepo{Origin: "https://github.com/acme/app.git"}
	assert.Equal(t, doupgit.HTTPSAuth{User: "x-access-token", Pass: "token"}, gitAuth(repoAuth(bot, &https)))
	ssh := doupconfig.DoupBotRepo{Origin: "git@github.com:acme/app.git"}
	assert.Equal(t, doupgit.SSHAuth{Key: "key"}, gitAuth(repoAuth(bot, &ssh)))

	own := doupconfig.DoupBotRepo{Origin: https.Origin, Auth: &doupconfig.DoupBotRepoAuth{
		HTTPS: &doupconfig.HTTPSAuth{User: "me", Pass: "mine"},
	}}
	assert.Equal(t, doupgit.HTTPSAuth{User: "me", Pass: "mine"}, gitAuth(repoAuth(bot, &own)), "its own auth wins")

	assert.Nil(t, gitAuth(repoAuth(&doupconfig.DoupBotConfigFile{}, &https)), "the user's own git setup")
}

func TestConcurrencyDefaults(t *testing.T) {
	r := newRun(Options{Bot: &doupconfig.DoupBotConfigFile{Concurrency: doupconfig.Concurrency{Repos: 9}}})
	defaults := doupconfig.DefaultConcurrency()
	defaults.Repos = 9
	assert.Equal(t, defaults, r.limits)
}
