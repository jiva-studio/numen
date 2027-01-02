package api

// HelpSearchInput holds a query or an id: help_search rejects a call with both.
type HelpSearchInput struct {
	Query  string `json:"query,omitempty" jsonschema:"words to find, written in English; left out for the list of all topics"`
	ID     string `json:"id,omitempty" jsonschema:"the id of one topic to read, as help_search returns it; not together with query"`
	Offset int    `json:"offset,omitempty" jsonschema:"where the list of all topics continues: the nextOffset of the page before"`
}

// HelpTopic is one topic of the help of an installed plugin.
type HelpTopic struct {
	ID          string `json:"id" jsonschema:"the plugin id and the topic id, which reads the text of the topic"`
	PluginName  string `json:"pluginName" jsonschema:"the plugin the topic comes from"`
	Title       string `json:"title" jsonschema:"the subject of the topic"`
	Description string `json:"description" jsonschema:"what the topic covers"`
	IsEnabled   bool   `json:"isEnabled" jsonschema:"false when the plugin of the topic is disabled"`
}

// HelpSearchOutput is the output of the help_search tool: topics without their texts, or one topic with its text.
type HelpSearchOutput struct {
	Message    string      `json:"message,omitempty" jsonschema:"why the result is the list of all topics"`
	Topics     []HelpTopic `json:"topics,omitempty" jsonschema:"topics without their texts"`
	Total      int         `json:"total,omitempty" jsonschema:"the number of all topics, when the result lists them"`
	NextOffset int         `json:"nextOffset,omitempty" jsonschema:"the offset of the next page of all topics, when there is one"`
	Topic      *HelpTopic  `json:"topic,omitempty" jsonschema:"the topic read by id"`
	Text       string      `json:"text,omitempty" jsonschema:"the Markdown text of the topic read by id"`
}
