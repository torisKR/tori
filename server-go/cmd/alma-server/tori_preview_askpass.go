package main

// toriPreviewAskpassRequested refuses even incomplete/empty legacy invocation
// markers. A generic SSH_ASKPASS executable or SSH_ASKPASS_REQUIRE setting
// alone can be ordinary shell configuration; SSH_ASKPASS_PROMPT is a marker
// supplied to an actual helper invocation. This guard does not isolate every
// environment variable that may be inherited by a later child process.
func toriPreviewAskpassRequested(lookup func(string) (string, bool)) bool {
	for _, marker := range []string{"ALMA_SSH_ASKPASS_AT", "ALMA_SSH_ASKPASS_TOKEN", "SSH_ASKPASS_PROMPT"} {
		if _, present := lookup(marker); present {
			return true
		}
	}
	return false
}
