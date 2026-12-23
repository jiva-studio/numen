package api

type WebSearchInput struct {
	Queries []string `json:"queries" jsonschema:"1 to 5 search queries, each a short phrase; all of them run as one search"`
}

type WebSearchOutput struct {
	Results []WebSearchResult `json:"results" jsonschema:"the results of the search, best first; empty when nothing was found"`
}

type WebSearchResult struct {
	Number  int    `json:"number"         jsonschema:"the place of the result, from 1"`
	Title   string `json:"title"          jsonschema:"the title of the page"`
	URL     string `json:"url"            jsonschema:"the address of the page"`
	Date    string `json:"date,omitempty" jsonschema:"the date of the page or of its last update, where known"`
	Snippet string `json:"snippet"        jsonschema:"a part of the text of the page"`
}

type WebFetchInput struct {
	URL string `json:"url" jsonschema:"the address of the page, http or https"`
}

type WebFetchOutput struct {
	Title string `json:"title" jsonschema:"the title of the page"`
	URL   string `json:"url"   jsonschema:"the address the text came from, after redirects"`
	Text  string `json:"text"  jsonschema:"the text of the page as markdown; a long text is cut and ends with [truncated]"`
}
