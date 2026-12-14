package src

const (
	// ManagedLabel is on every container & network the Docker strategy creates, eg:
	// `docker ps -a --filter label=dev.doup.managed`.
	ManagedLabel = "dev.doup.managed"

	// SessionLabel holds the session (one per runtime, see Runtime.Session) that created a container or network.
	SessionLabel = "dev.doup.session"

	// ReaperLabel is on reaper containers only, holding the session they reap. Reapers don't carry SessionLabel, so a
	// reaper never reaps itself & prune can tell which sessions still have a live reaper.
	ReaperLabel = "dev.doup.reaper"

	// roleLabel says what a resource is for, it's only informative.
	roleLabel = "dev.doup.role"
)

// roleSandbox is the role of a sandbox's network.
const roleSandbox = "sandbox"

// labels for a resource of session, with role.
func labels(session, role string) map[string]string {
	return map[string]string{ManagedLabel: "true", SessionLabel: session, roleLabel: role}
}
