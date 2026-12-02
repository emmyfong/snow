package newsession

// startLabel returns the program's label in the selected environment.
func startLabel(program, distro string) string {
	if distro != "" {
		return program + " in " + distro
	}
	return program
}
