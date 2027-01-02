package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/help"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/helpwire"
)

const helpDescription = "Search the help of Numen and of its installed plugins. The help covers the formats of notes, such as " +
	"diagrams, formulas, callouts, tables, images and embedded notes, and how to use the application: its settings, " +
	"subscription, sync and connections. Write query in English, whatever language the user writes in. query returns up " +
	"to 10 matching topics without their texts, and id returns the text of one topic. With no query, and when nothing " +
	"matches, the result is the list of all topics, in pages: offset takes the nextOffset of the page before. A topic " +
	"with isEnabled false is of a disabled plugin. Do not guess a feature or a button that the help does not name. " +
	"It needs no open vault."

// helpSentence sends a caller that writes a note to the help of the format.
const helpSentence = " Before writing or changing a diagram, a formula, a callout, a table, an image or an embedded note, " +
	"read its help with help_search unless the text is still in the conversation."

// The help belongs to the installation, so help_search is registered without bind and works no vault.
func createHelpTools() []registration {
	return []registration{
		func(t *Tools, registry *tools.Registry) error {
			return tools.Add(registry, createReadSpec("help_search", "Search Help", helpDescription),
				func(ctx context.Context, in api.HelpSearchInput) (api.HelpSearchOutput, error) {
					return helpwire.SearchHelp(ctx, help.New(t.help), in)
				})
		},
	}
}
