// Package pathscope answers one question about paths: does a path stay inside its root.
//
// The answer is read from the text of the paths alone, so a link on the disk is resolved by the
// caller before it asks. A folder or file named like "..x" is not an escape; only the element ".."
// is.
package pathscope
