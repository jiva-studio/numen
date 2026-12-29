// Package textversion keeps the text versions of vault files, each in one file of
// the vault, and the records the index holds of them.
//
// A version records who made a text, from what and from which source. Its record
// is made from its file, on the device that made it and on one that received it. What
// a file shows and what the index cuts is the live version, and what a file's
// menu offers follows from the enabled plugins and the versions the file has.
package textversion
