package cli

import "github.com/leeovery/tick/internal/task"

// priorityLabels names each priority for people, most urgent first, as the
// pretty stats and the help show them.
var priorityLabels = [task.PriorityMax + 1]string{"critical", "high", "medium", "low", "backlog"}
