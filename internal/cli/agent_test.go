package cli

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestAgent(t *testing.T) {
	t.Run("it prints the agent guide alone in a project", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "agent")

		if exitCode != 0 || stdout != agentGuide || stderr != "" {
			t.Errorf("tick agent = %d, stdout %q, stderr %q; want 0, the guide alone and nothing", exitCode, stdout, stderr)
		}
	})

	t.Run("it spells the status set, the priority range and default, and the type set", func(t *testing.T) {
		want := "- status: open, in_progress, done or cancelled. A new task is open.\n" +
			"- priority: 0 to 4, 0 highest. The default is 2.\n" +
			"- type: bug, feature, task or chore. Optional.\n"
		if !strings.Contains(agentGuide, want) {
			t.Errorf("agent guide lacks the task fields as written:\n%s", want)
		}
	})

	t.Run("it says the project isn't set up, then prints the guide, outside a project", func(t *testing.T) {
		stdout, stderr, exitCode := runTick(t, t.TempDir(), "agent")

		want := "This project isn't set up for Tick: run `tick setup` and follow it.\n\n" + agentGuide
		if exitCode != 0 || stdout != want || stderr != "" {
			t.Errorf("tick agent = %d, stdout %q, stderr %q; want 0, %q and nothing", exitCode, stdout, stderr, want)
		}
	})

	t.Run("it changes nothing in the project", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		before := dirSnapshot(t, dir)

		if _, stderr, exitCode := runTick(t, dir, "agent"); exitCode != 0 {
			t.Fatalf("tick agent exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		if after := dirSnapshot(t, dir); !maps.Equal(before, after) {
			t.Errorf("tick agent changed the project: before %v, after %v", before, after)
		}
	})

	t.Run("it prints the same whatever format flag is given", func(t *testing.T) {
		for _, flag := range []string{"--json", "--toon", "--pretty"} {
			t.Run(flag, func(t *testing.T) {
				dir, _ := setupTickProject(t)

				stdout, stderr, exitCode := runTick(t, dir, "agent", flag)

				if exitCode != 0 || stdout != agentGuide || stderr != "" {
					t.Errorf("tick agent %s = %d, stdout %q, stderr %q; want 0, the guide and nothing", flag, exitCode, stdout, stderr)
				}
			})
		}
	})

	t.Run("it rejects a flag of its own", func(t *testing.T) {
		_, stderr, exitCode := runTick(t, t.TempDir(), "agent", "--all")

		if exitCode != 2 {
			t.Errorf("tick agent --all exit code = %d, want 2", exitCode)
		}
		if want := `Error: unknown flag "--all" for "agent"` + "\n" + `Run tick help agent for usage.` + "\n"; stderr != want {
			t.Errorf("tick agent --all stderr = %q, want %q", stderr, want)
		}
	})
}

func TestAgentGuideNamesEveryCommand(t *testing.T) {
	t.Run("it names every registered command", func(t *testing.T) {
		for _, command := range slices.Sorted(maps.Keys(commandFlags)) {
			if !guideNames(agentGuide, "tick "+command) {
				t.Errorf("agent guide never names %q", "tick "+command)
			}
		}
	})

	t.Run("it names every registered command's flags", func(t *testing.T) {
		for _, command := range slices.Sorted(maps.Keys(commandFlags)) {
			for _, flag := range slices.Sorted(maps.Keys(commandFlags[command])) {
				if !guideNames(agentGuide, flag) {
					t.Errorf("agent guide never names %q, a flag of %q", flag, command)
				}
			}
		}
	})

	t.Run("it names no migrate command", func(t *testing.T) {
		if strings.Contains(agentGuide, "migrate") {
			t.Error("agent guide names migrate, a command Tick no longer has")
		}
	})

	t.Run("it fails for a command the guide leaves out", func(t *testing.T) {
		if guideNames("- tick started: nothing\n", "tick start") {
			t.Error(`guideNames found "tick start" in a guide naming only "tick started"`)
		}
	})

	t.Run("it fails for a flag the guide names only within a longer one", func(t *testing.T) {
		if guideNames("- --blocked-by ID\n", "--blocked") {
			t.Error(`guideNames found "--blocked" in a guide naming only "--blocked-by"`)
		}
	})
}

// guideNames reports whether guide holds term as a whole word: neither a
// letter, digit, underscore nor hyphen adjoins it on either side.
func guideNames(guide, term string) bool {
	return regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(term) + `([^\w-]|$)`).MatchString(guide)
}
