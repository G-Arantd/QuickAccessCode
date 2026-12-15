package commands

type Command struct {
	Name        string
	Description string
}

var List = []Command{
	{Name: "add", Description: "Add group (folder)"},
	{Name: "remove", Description: "Remove group"},
	{Name: "new", Description: "Create local repository (git init)"},
	{Name: "tag add", Description: "Create tag"},
	{Name: "tag remove", Description: "Delete tag"},
	{Name: "tag set", Description: "Assign/unassign repositories for a tag"},
	{Name: "config", Description: "Open config.json in Codium"},
	{Name: "refresh", Description: "Reload config and rescan directories"},
	{Name: "quit", Description: "Quit QAC"},
}
