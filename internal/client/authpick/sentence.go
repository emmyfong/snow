package authpick

// SignedInSentence says which route pays for a signed-in Snow connection.
// Every picker shows the same words.
func SignedInSentence(name string) string {
	return "Your Snow connection '" + name + "' is signed in. It uses your Claude plan allowance. An API key bills per token."
}
