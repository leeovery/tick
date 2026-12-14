package cli

import "context"

// setupGuide is written for Claude, who sets a project up for Tick on the
// person's behalf.
const setupGuide = `Setting up Tick

The person you're working with has asked you to set this project up with Tick. Tick keeps the project's task list: tasks with a status, a priority, a place in a hierarchy and dependencies on each other, in a file committed to git. Do the setting up for them. They don't need to learn Tick's commands.

1. Work in the repository's main checkout, not a linked worktree. Tick keeps one list per repository, in the main checkout, and every worktree reads it.
2. Run tick init. It creates .tick/, holding an empty tasks.jsonl and a .gitignore that ignores the cache, lock and temporary files, and adds a short "Tasks in Tick" section to CLAUDE.md pointing to tick agent. Where .tick/ is already there, it adds only what's missing and leaves the task list alone.
3. Check it worked: run tick list, which builds the cache, then tick doctor, which should report no issues. Run them in that order: straight after init, tick doctor alone reports that the cache isn't built yet.
4. If init or the check fails, it says what's wrong. Put it right with the person, asking before you change their files, then run tick init again.
5. Commit what init created or changed, following the project's commit conventions: .tick/tasks.jsonl, .tick/.gitignore and CLAUDE.md.
6. Tell them it's done, in a sentence or two.
7. Run tick agent. It prints how Tick works. Follow it, then carry on with what you were doing.
`

// RunSetup prints the setup guide. It reads no project and changes nothing.
func RunSetup(ctx context.Context, in Input) error {
	return printText(in.Stdout, setupGuide)
}
