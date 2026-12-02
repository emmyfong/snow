package skills

// Status is how a project skill compares with the global skill of its name.
type Status string

const (
	// SameAsGlobal means both folders hold the skill with the same files and
	// bytes.
	SameAsGlobal Status = "same as global"
	// DiffersFromGlobal means both folders hold the skill, and a file differs.
	DiffersFromGlobal Status = "differs from global"
	// ProjectOnly means only the project folder holds the skill.
	ProjectOnly Status = "project only"
	// NotCopied means only the global folder holds the skill.
	NotCopied Status = "not copied here"
)
