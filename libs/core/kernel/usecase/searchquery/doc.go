// Package searchquery runs a query of the search language over the index of one vault: it parses the text,
// plans the reads by the scope of each condition, scores the candidate chunks against every condition and
// returns the flat list of results the language defines. It keeps the searches plugins start in memory and
// limits how many of them run at once.
package searchquery
